package orchestrator

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/ayyshim/teef/backend/internal/artifacts"
	"github.com/ayyshim/teef/backend/internal/domain"
)

var (
	reDevicePathMention = regexp.MustCompile(`@([A-Za-z0-9._-]+)>([^\s,;()\[\]{}"']+)`)
	reEntityMention     = regexp.MustCompile(`(?:^|[\s(\[{"',;])@([tnoagiTNOAGI]):([A-Za-z0-9_-]+)`)
)

// EntityMention represents a parsed `@t:ID`, `@n:ID`, `@o:ID`, `@a:ID`, `@g:ID`, or `@i:ID` mention in operator chat.
type EntityMention struct {
	Raw     string
	Prefix  string // t | n | o | a | g | i
	Kind    string // task | note | output | attachment | goal | approval
	QueryID string
	Found   bool
	NodeID  string
	ShortID string
	Title   string
	Content string
}

// DevicePathMention represents a parsed `@<device>>/path/to/file` reference from operator chat.
type DevicePathMention struct {
	Raw          string
	DeviceHandle string
	Device       *domain.ClientDevice
	Path         string
	WorkingDir   string
}

func deviceHandleSlug(name string) string {
	return strings.Trim(reSlugClean.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

func matchDeviceByHandle(handle string, devices []domain.ClientDevice) *domain.ClientDevice {
	h := strings.ToLower(strings.TrimSpace(handle))
	if h == "" {
		return nil
	}
	for i := range devices {
		d := devices[i]
		if strings.ToLower(d.Name) == h ||
			strings.ToLower(d.Hostname) == h ||
			strings.ToLower(d.ID) == h ||
			deviceHandleSlug(d.Name) == h {
			copyDev := d
			return &copyDev
		}
	}
	return nil
}

func trimMentionPathPunctuation(raw string) string {
	p := strings.TrimRight(raw, "?!:")
	for strings.HasSuffix(p, ".") && !strings.HasSuffix(p, "/.") && !strings.HasSuffix(p, "..") {
		p = strings.TrimSuffix(p, ".")
	}
	return p
}

// ExtractDevicePathMentions extracts all `@device>/path` mentions and resolves them against paired devices.
func ExtractDevicePathMentions(text string, devices []domain.ClientDevice) []DevicePathMention {
	matches := reDevicePathMention.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]DevicePathMention, 0, len(matches))
	seen := make(map[string]bool)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		handle := m[1]
		cleanPath := trimMentionPathPunctuation(m[2])
		if cleanPath == "" {
			continue
		}
		key := strings.ToLower(handle) + ">" + cleanPath
		if seen[key] {
			continue
		}
		seen[key] = true

		dev := matchDeviceByHandle(handle, devices)
		workDir := ""
		resolvedPath := cleanPath
		if dev != nil {
			bestLen := -1
			trimmedSlash := strings.TrimRight(cleanPath, "/")
			for _, dir := range dev.Directories {
				dPath := strings.TrimRight(dir.Path, "/")
				if dPath == "" {
					continue
				}
				if trimmedSlash == dPath || strings.HasPrefix(trimmedSlash, dPath+"/") {
					if len(dPath) > bestLen {
						bestLen = len(dPath)
						workDir = dir.Path
					}
					continue
				}
				// Support relative repo prefix like @device>/teef/Makefile or @device>teef/Makefile
				rel := strings.TrimLeft(cleanPath, "/")
				if dir.RepoName != "" && (rel == dir.RepoName || strings.HasPrefix(rel, dir.RepoName+"/")) {
					if len(dPath) > bestLen {
						bestLen = len(dPath)
						workDir = dir.Path
						suffix := strings.TrimPrefix(rel, dir.RepoName)
						resolvedPath = path.Clean(dPath + suffix)
					}
				}
			}
			if workDir == "" && len(dev.Directories) > 0 {
				workDir = dev.Directories[0].Path
			}
		}
		out = append(out, DevicePathMention{
			Raw:          "@" + handle + ">" + cleanPath,
			DeviceHandle: handle,
			Device:       dev,
			Path:         resolvedPath,
			WorkingDir:   workDir,
		})
	}
	return out
}

// FormatPromptWithMentions appends resolved local device paths so CLI agents know the exact files referenced.
func FormatPromptWithMentions(text string, mentions []DevicePathMention) string {
	if len(mentions) == 0 {
		return text
	}
	var lines []string
	for _, m := range mentions {
		devLabel := m.DeviceHandle
		if m.Device != nil {
			devLabel = m.Device.Name
		}
		lines = append(lines, fmt.Sprintf("- %s (device: %s)", m.Path, devLabel))
	}
	return strings.TrimSpace(text) + "\n\nReferenced files/folders:\n" + strings.Join(lines, "\n")
}

func matchEntityID(query, shortID, fullID, prefix string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return false
	}
	if shortID != "" {
		s := strings.ToLower(shortID)
		if q == s || strings.TrimPrefix(q, prefix+"-") == s {
			return true
		}
	}
	return fullID != "" && strings.ToLower(fullID) == q
}

func truncateMentionText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "\n[... truncated ...]"
}

// ExtractEntityMentions parses @t:ID (task), @n:ID (note), @o:ID (output), @a:ID (attachment), and @g:ID (goal)
// mentions from operator chat and resolves each entity's content from the workspace board.
func ExtractEntityMentions(text string, board domain.Board) []EntityMention {
	matches := reEntityMention.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]EntityMention, 0, len(matches))
	seen := make(map[string]bool)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		prefix := strings.ToLower(m[1])
		qid := strings.TrimRight(m[2], ".,?!:;")
		if qid == "" {
			continue
		}
		key := prefix + ":" + strings.ToLower(qid)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, resolveEntityMention(prefix, qid, board))
	}
	return out
}

// attachmentInWorkspace reports whether an attachment belongs to the board's workspace.
// Attachments without a workspace stamp are legacy and treated as owned by the board that holds them.
func attachmentInWorkspace(a domain.Attachment, board domain.Board) bool {
	return a.WorkspaceID == "" || a.WorkspaceID == board.ID
}

func resolveEntityMention(prefix, qid string, board domain.Board) EntityMention {
	raw := "@" + prefix + ":" + qid
	em := EntityMention{Raw: raw, Prefix: prefix, QueryID: qid}

	switch prefix {
	case "t":
		em.Kind = "task"
		for _, n := range board.Nodes {
			if n.Type == "agent" && matchEntityID(qid, n.ShortID, n.ID, "t") {
				return populateTaskMention(em, n)
			}
		}
		for _, ag := range board.ArchivedGoals {
			for _, n := range ag.Tasks {
				if matchEntityID(qid, n.ShortID, n.ID, "t") {
					return populateTaskMention(em, n)
				}
			}
		}

	case "n":
		em.Kind = "note"
		for _, n := range board.Nodes {
			if n.Type == "sticky" && matchEntityID(qid, n.ShortID, n.ID, "n") {
				em.Found = true
				em.NodeID = n.ID
				em.ShortID = n.ShortID
				em.Title = "Sticky Note"
				if n.Author != "" {
					em.Title = "Sticky Note (" + n.Author + ")"
				}
				em.Content = truncateMentionText(n.Text, 4000)
				return em
			}
			if n.Type == "memory" {
				if matchEntityID(qid, n.ShortID, n.ID, "n") {
					em.Found = true
					em.NodeID = n.ID
					em.ShortID = n.ShortID
					em.Title = n.Title
					var lines []string
					for _, e := range n.Entries {
						lines = append(lines, fmt.Sprintf("- [%s] (%s) %s", e.Category, e.Source, e.Text))
					}
					em.Content = truncateMentionText(strings.Join(lines, "\n"), 4000)
					return em
				}
				for _, e := range n.Entries {
					if matchEntityID(qid, e.ShortID, e.ID, "n") {
						em.Found = true
						em.NodeID = n.ID
						em.ShortID = e.ShortID
						em.Title = fmt.Sprintf("Memory Note [%s]", e.Category)
						em.Content = truncateMentionText(fmt.Sprintf("[%s] %s (source: %s)", e.Category, e.Text, e.Source), 4000)
						return em
					}
				}
			}
		}

	case "o":
		em.Kind = "output"
		for _, n := range board.Nodes {
			if n.Type == "diff" && matchEntityID(qid, n.ShortID, n.ID, "o") {
				return populateOutputMention(em, n)
			}
		}
		for _, ag := range board.ArchivedGoals {
			for _, n := range ag.Outputs {
				if matchEntityID(qid, n.ShortID, n.ID, "o") {
					return populateOutputMention(em, n)
				}
			}
		}

	case "a":
		em.Kind = "attachment"
		foreign := make(map[string]bool)
		for _, a := range board.Attachments {
			if !attachmentInWorkspace(a, board) {
				foreign[a.ID] = true
				continue
			}
			if matchEntityID(qid, a.ShortID, a.ID, "a") {
				return populateAttachmentMention(em, a, board.Nodes)
			}
		}
		for _, n := range board.Nodes {
			if n.Type == "attachment" && !foreign[n.AttachmentID] && matchEntityID(qid, n.ShortID, n.ID, "a") {
				em.Found = true
				em.NodeID = n.ID
				em.ShortID = n.ShortID
				em.Title = n.Title
				var parts []string
				if n.FilePath != "" {
					parts = append(parts, "Path: "+n.FilePath)
				}
				if n.MimeType != "" {
					parts = append(parts, "MIME: "+n.MimeType)
				}
				if n.Text != "" {
					parts = append(parts, n.Text)
				}
				em.Content = truncateMentionText(strings.Join(parts, "\n"), 4000)
				return em
			}
		}
		for _, ag := range board.ArchivedGoals {
			for _, a := range ag.Attachments {
				if attachmentInWorkspace(a, board) && matchEntityID(qid, a.ShortID, a.ID, "a") {
					return populateAttachmentMention(em, a, nil)
				}
			}
		}

	case "i":
		em.Kind = "approval"
		for _, it := range board.InboxItems {
			if matchEntityID(qid, it.ShortID, it.ID, "i") {
				em.Found = true
				em.NodeID = it.NodeID
				em.ShortID = it.ShortID
				em.Title = it.Title
				var b strings.Builder
				fmt.Fprintf(&b, "Approval %q from %s | Kind: %s | Status: %s\n", it.Title, it.AgentName, it.Kind, it.Status)
				if it.Detail != "" {
					fmt.Fprintf(&b, "Detail: %s\n", it.Detail)
				}
				if it.CommandPreview != "" {
					fmt.Fprintf(&b, "Command: %s\n", it.CommandPreview)
				}
				if it.Resolution != "" {
					fmt.Fprintf(&b, "Resolution: %s\n", it.Resolution)
				}
				em.Content = truncateMentionText(b.String(), 4000)
				return em
			}
		}

	case "g":
		em.Kind = "goal"
		for _, n := range board.Nodes {
			if n.Type == "goal" && matchEntityID(qid, n.ShortID, n.ID, "g") {
				return populateGoalMention(em, n)
			}
		}
		for _, ag := range board.ArchivedGoals {
			if matchEntityID(qid, ag.Goal.ShortID, ag.Goal.ID, "g") {
				return populateGoalMention(em, ag.Goal)
			}
		}
	}
	return em
}

func populateTaskMention(em EntityMention, n domain.CanvasNode) EntityMention {
	em.Found = true
	em.NodeID = n.ID
	em.ShortID = n.ShortID
	em.Title = fmt.Sprintf("%s (%s): %s", n.Persona, n.RoleLabel, n.Title)
	var b strings.Builder
	fmt.Fprintf(&b, "Task %s — Owner: %s (%s) | Status: %s | Device: %s (%s)\n", n.Title, n.Persona, n.RoleLabel, n.Status, n.DeviceName, n.WorkingDir)
	if n.Summary != "" {
		fmt.Fprintf(&b, "Instructions: %s\n", strings.TrimSpace(n.Summary))
	}
	if len(n.Steps) > 0 {
		done := 0
		for _, st := range n.Steps {
			if st.Done {
				done++
			}
		}
		fmt.Fprintf(&b, "Steps (%d/%d):\n", done, len(n.Steps))
		for _, st := range n.Steps {
			mark := "[ ]"
			if st.Done {
				mark = "[x]"
			}
			fmt.Fprintf(&b, "  %s %s\n", mark, st.Label)
		}
	}
	if len(n.ModifiedFiles) > 0 {
		fmt.Fprintf(&b, "Modified files: %s\n", strings.Join(n.ModifiedFiles, ", "))
	}
	if n.ResultSummary != "" {
		fmt.Fprintf(&b, "Result summary:\n%s\n", strings.TrimSpace(n.ResultSummary))
	} else if len(n.Logs) > 0 {
		fmt.Fprintf(&b, "Recent logs: %s\n", strings.Join(n.Logs, " | "))
	}
	em.Content = truncateMentionText(b.String(), 4000)
	return em
}

func populateOutputMention(em EntityMention, n domain.CanvasNode) EntityMention {
	em.Found = true
	em.NodeID = n.ID
	em.ShortID = n.ShortID
	em.Title = n.FilePath
	var b strings.Builder
	fmt.Fprintf(&b, "Output %s by %s | Status: %s\n", n.FilePath, n.AuthorAgent, n.ReviewStatus)
	if n.Summary != "" {
		fmt.Fprintf(&b, "Summary: %s\n", n.Summary)
	}
	if body := strings.TrimSpace(artifacts.RenderClean(n.Lines)); body != "" {
		fmt.Fprintf(&b, "Content:\n%s\n", body)
	}
	var openComments []string
	for _, c := range n.Comments {
		if !c.Resolved {
			openComments = append(openComments, fmt.Sprintf("%s: %s", c.Author, c.Text))
		}
	}
	if len(openComments) > 0 {
		fmt.Fprintf(&b, "Open comments: %s\n", strings.Join(openComments, "; "))
	}
	em.Content = truncateMentionText(b.String(), 4000)
	return em
}

func populateAttachmentMention(em EntityMention, a domain.Attachment, nodes []domain.CanvasNode) EntityMention {
	em.Found = true
	em.ShortID = a.ShortID
	em.Title = a.FileName
	for _, n := range nodes {
		if n.Type == "attachment" && n.AttachmentID == a.ID {
			em.NodeID = n.ID
			break
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Attachment %s (%s, %d bytes)", a.FileName, a.MimeType, a.SizeBytes)
	if a.GoalID != "" {
		fmt.Fprintf(&b, " | goalId=%s", a.GoalID)
	}
	if a.PodID != "" {
		fmt.Fprintf(&b, " | podId=%s", a.PodID)
	}
	b.WriteString("\n")
	if a.StoragePath != "" {
		fmt.Fprintf(&b, "File path: %s\n", a.StoragePath)
	}
	if a.DownloadURL != "" {
		fmt.Fprintf(&b, "Download URL: %s\n", a.DownloadURL)
	}
	if strings.TrimSpace(a.ExtractedText) != "" {
		fmt.Fprintf(&b, "Extracted text:\n%s\n", strings.TrimSpace(a.ExtractedText))
	} else {
		b.WriteString("(Binary or non-text file; inspect via file path.)\n")
	}
	em.Content = truncateMentionText(b.String(), 4000)
	return em
}

func populateGoalMention(em EntityMention, n domain.CanvasNode) EntityMention {
	em.Found = true
	em.NodeID = n.ID
	em.ShortID = n.ShortID
	em.Title = n.Title
	var b strings.Builder
	fmt.Fprintf(&b, "Goal %q | Status: %s | Branch: %s\n", n.Title, n.Status, n.TargetBranch)
	if n.Prompt != "" {
		fmt.Fprintf(&b, "Prompt: %s\n", strings.TrimSpace(n.Prompt))
	}
	if n.Plan != nil && len(n.Plan.Tasks) > 0 {
		fmt.Fprintf(&b, "Plan (ETA %s, %d task(s)):\n", formatSecs(n.Plan.EstimatedSeconds), len(n.Plan.Tasks))
		for i, pt := range n.Plan.Tasks {
			fmt.Fprintf(&b, "  %d. %s — Owner: %s (%s) | ETA %s\n", i+1, pt.Title, pt.OwnerName, pt.OwnerRole, formatSecs(pt.EstimatedSeconds))
		}
	}
	if n.CloseReview != nil {
		fmt.Fprintf(&b, "Close review (%s): %s\n", n.CloseReview.Status, n.CloseReview.FilePath)
		if n.CloseReview.Summary != "" {
			fmt.Fprintf(&b, "%s\n", n.CloseReview.Summary)
		}
	}
	em.Content = truncateMentionText(b.String(), 4000)
	return em
}

// FormatEntityMentionsContext formats resolved @t:ID/@n:ID/@o:ID/@a:ID/@g:ID/@i:ID entities for LLM or agent prompt injection.
func FormatEntityMentionsContext(mentions []EntityMention) string {
	if len(mentions) == 0 {
		return ""
	}
	var b strings.Builder
	for _, m := range mentions {
		if !m.Found {
			fmt.Fprintf(&b, "=== %s (%s) ===\n[Not found on this workspace]\n", m.Raw, m.Kind)
			continue
		}
		fmt.Fprintf(&b, "=== %s (%s: %s) ===\n%s\n", m.Raw, m.Kind, m.Title, m.Content)
	}
	return strings.TrimSpace(b.String())
}
