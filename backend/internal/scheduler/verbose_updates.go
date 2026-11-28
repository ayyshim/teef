package scheduler

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// classifyCanvasArtifact decides whether a modified file should appear as a visual output card on the canvas.
// Only meaningful deliverables (artifacts, documentation, plans, specs/design docs, reviews/audits/reports) are
// shown on the canvas; regular source code edits stay tracked cleanly on the pod without cluttering the board.
func classifyCanvasArtifact(filePath string) (string, bool) {
	p := strings.ToLower(filepath.ToSlash(strings.TrimSpace(filePath)))
	if p == "" {
		return "", false
	}
	base := path.Base(p)
	ext := path.Ext(base)
	segments := strings.Split(p, "/")

	// Check parent directories first
	for _, seg := range segments[:max(0, len(segments)-1)] {
		switch seg {
		case "plans", "plan", "planning", "roadmaps":
			return "Plan", true
		case "reviews", "review", "audits", "audit", "reports", "report":
			return "Review", true
		case "specs", "spec", "design", "architecture", "adr", "adrs", "rfc", "rfcs":
			return "Design / Spec", true
		case "artifacts", "artifact", "deliverables", "outputs", "output", "briefs":
			return "Artifact", true
		case "docs", "doc", "documentation":
			return classifyDocFilename(base), true
		}
	}

	// Check documentation / diagram / writing extensions anywhere in repo
	switch ext {
	case ".md", ".mdx", ".rst", ".adoc", ".fountain", ".mmd", ".mermaid":
		return classifyDocFilename(base), true
	case ".txt":
		if strings.Contains(base, "plan") || strings.Contains(base, "review") ||
			strings.Contains(base, "report") || strings.Contains(base, "audit") ||
			strings.Contains(base, "summary") || strings.Contains(base, "spec") ||
			strings.Contains(base, "design") || strings.Contains(base, "notes") ||
			strings.Contains(base, "brief") {
			return classifyDocFilename(base), true
		}
	}
	return "", false
}

func classifyDocFilename(lowerBase string) string {
	switch {
	case strings.Contains(lowerBase, "plan") || strings.Contains(lowerBase, "roadmap") ||
		strings.Contains(lowerBase, "proposal") || strings.Contains(lowerBase, "milestone"):
		return "Plan"
	case strings.Contains(lowerBase, "review") || strings.Contains(lowerBase, "audit") ||
		strings.Contains(lowerBase, "report") || strings.Contains(lowerBase, "retro") ||
		strings.Contains(lowerBase, "postmortem") || strings.Contains(lowerBase, "checklist"):
		return "Review"
	case strings.Contains(lowerBase, "design") || strings.Contains(lowerBase, "spec") ||
		strings.Contains(lowerBase, "arch") || strings.Contains(lowerBase, "rfc") ||
		strings.Contains(lowerBase, "adr") || strings.Contains(lowerBase, "system"):
		return "Design / Spec"
	case strings.HasSuffix(lowerBase, ".mmd") || strings.HasSuffix(lowerBase, ".mermaid") ||
		strings.HasSuffix(lowerBase, ".fountain"):
		return "Artifact"
	default:
		return "Documentation"
	}
}

func formatElapsed(sec int) string {
	if sec <= 0 {
		return "<5s"
	}
	m := sec / 60
	s := sec % 60
	if m > 0 {
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func findParentGoal(b *domain.Board, podID string) *domain.CanvasNode {
	for i := range b.Nodes {
		g := &b.Nodes[i]
		if g.Type != "goal" {
			continue
		}
		for _, tid := range g.SpawnedTaskIDs {
			if tid == podID {
				return g
			}
		}
	}
	for _, e := range b.Edges {
		if e.TargetID == podID {
			for i := range b.Nodes {
				if b.Nodes[i].ID == e.SourceID && b.Nodes[i].Type == "goal" {
					return &b.Nodes[i]
				}
			}
		}
	}
	return nil
}

func appendOrchestratorNotice(
	b *domain.Board,
	pod *domain.CanvasNode,
	goal *domain.CanvasNode,
	intentTag, text string,
	actions []domain.ChatActionRef,
	trace []string,
) {
	if strings.TrimSpace(text) == "" {
		return
	}
	if goal == nil && pod != nil {
		goal = findParentGoal(b, pod.ID)
	}
	cat := "standalone"
	var goalID, goalTitle string
	if goal != nil {
		cat = "goal"
		goalID = goal.ID
		goalTitle = goal.Title
	}
	b.ChatMessages = append(b.ChatMessages, domain.ChatMessage{
		ID:            uid("chat"),
		Sender:        "orchestrator",
		Text:          strings.TrimSpace(text),
		Timestamp:     time.Now().Format("15:04:05"),
		Category:      cat,
		GoalID:        goalID,
		GoalTitle:     goalTitle,
		IntentTag:     intentTag,
		Actions:       actions,
		ThinkingSteps: trace,
	})
	b.UpdatedAt = "Just now"
}

func recentPodTerminalTrace(pod domain.CanvasNode, max int) []string {
	if len(pod.TerminalLines) == 0 {
		return nil
	}
	start := len(pod.TerminalLines) - max
	if start < 0 {
		start = 0
	}
	out := make([]string, 0, len(pod.TerminalLines)-start)
	for _, tl := range pod.TerminalLines[start:] {
		txt := strings.TrimSpace(tl.Text)
		if len(txt) > 160 {
			txt = txt[:160] + "…"
		}
		out = append(out, fmt.Sprintf("%s · %s", tl.Time, txt))
	}
	return out
}

func emitPodArtifactCreatedNotice(b *domain.Board, pod *domain.CanvasNode, diffID, artifactKind, filePath string, lines []domain.DiffLine) {
	if pod == nil || filePath == "" {
		return
	}
	added, removed := 0, 0
	for _, l := range lines {
		switch l.Type {
		case "add":
			added++
		case "remove":
			removed++
		}
	}
	text := fmt.Sprintf("%s (%s) produced **%s** `%s` (+%d / -%d lines) for \"%s\".",
		pod.Persona, pod.RoleLabel, artifactKind, filePath, added, removed, pod.Title)
	actions := []domain.ChatActionRef{
		{Label: artifactKind + ": " + path.Base(filePath), NodeID: diffID},
		{Label: pod.Persona + " Pod", NodeID: pod.ID},
	}
	appendOrchestratorNotice(b, pod, nil, "Task", text, actions, nil)
}

func emitPodCompletedNotices(b *domain.Board, completedPod domain.CanvasNode, unblocked []domain.CanvasNode, newlyCompletedGoals []domain.CanvasNode) {
	goal := findParentGoal(b, completedPod.ID)

	// Collect canvas artifacts produced by this pod and all modified files
	var diffActions []domain.ChatActionRef
	seenFiles := make(map[string]bool)
	var allFiles []string
	for _, f := range completedPod.ModifiedFiles {
		if f != "" && !seenFiles[f] {
			seenFiles[f] = true
			allFiles = append(allFiles, f)
		}
	}
	for _, n := range b.Nodes {
		if n.Type == "diff" && n.SourceAgentID == completedPod.ID && n.FilePath != "" {
			if !seenFiles[n.FilePath] {
				seenFiles[n.FilePath] = true
				allFiles = append(allFiles, n.FilePath)
			}
			if len(diffActions) < 3 {
				diffActions = append(diffActions, domain.ChatActionRef{Label: path.Base(n.FilePath), NodeID: n.ID})
			}
		}
	}

	var sb strings.Builder
	estNote := ""
	if completedPod.EstimatedSeconds > 0 {
		estNote = fmt.Sprintf(" (est %s)", formatElapsed(completedPod.EstimatedSeconds))
	}
	fmt.Fprintf(&sb, "**%s** (%s) completed **\"%s\"** in %s%s.",
		completedPod.Persona, completedPod.RoleLabel, completedPod.Title, formatElapsed(completedPod.ElapsedSeconds), estNote)

	if len(allFiles) > 0 {
		shown := allFiles
		extra := ""
		if len(shown) > 6 {
			extra = fmt.Sprintf(" (+%d more)", len(shown)-6)
			shown = shown[:6]
		}
		fmt.Fprintf(&sb, "\nFiles modified (%d): %s%s", len(allFiles), strings.Join(shown, ", "), extra)
	}

	if sum := strings.TrimSpace(completedPod.ResultSummary); sum != "" {
		if len(sum) > 650 {
			sum = sum[:650] + "…"
		}
		fmt.Fprintf(&sb, "\n\n**Summary:**\n%s", sum)
	}

	// Goal-level live progress rollup if goal still has remaining pods
	if goal != nil && goal.Status != "complete" && len(goal.SpawnedTaskIDs) > 1 {
		doneCnt, runningNames, queuedNames := 0, []string{}, []string{}
		for _, tid := range goal.SpawnedTaskIDs {
			for _, n := range b.Nodes {
				if n.ID != tid || n.Type != "agent" {
					continue
				}
				switch n.Status {
				case "done", "approved":
					doneCnt++
				case "queued":
					if n.WaitingOn != "" {
						queuedNames = append(queuedNames, fmt.Sprintf("%s (%s)", n.Persona, n.WaitingOn))
					} else {
						queuedNames = append(queuedNames, n.Persona)
					}
				default:
					runningNames = append(runningNames, fmt.Sprintf("%s (%s, %s)", n.Persona, n.Status, formatElapsed(n.ElapsedSeconds)))
				}
			}
		}
		fmt.Fprintf(&sb, "\n\n**Goal progress (%d/%d complete):**", doneCnt, len(goal.SpawnedTaskIDs))
		if len(runningNames) > 0 {
			fmt.Fprintf(&sb, " Active: %s.", strings.Join(runningNames, "; "))
		}
		if len(queuedNames) > 0 {
			fmt.Fprintf(&sb, " Queued: %s.", strings.Join(queuedNames, "; "))
		}
	}

	if len(unblocked) > 0 {
		var nextList []string
		for _, u := range unblocked {
			nextList = append(nextList, fmt.Sprintf("%s — \"%s\" on %s", u.Persona, u.Title, u.DeviceName))
		}
		fmt.Fprintf(&sb, "\n\n**Handoff triggered →** Starting %s with upstream summaries.", strings.Join(nextList, "; "))
	}

	actions := []domain.ChatActionRef{{Label: completedPod.Persona + " Pod", NodeID: completedPod.ID}}
	actions = append(actions, diffActions...)
	for _, u := range unblocked {
		actions = append(actions, domain.ChatActionRef{Label: "Started: " + u.Persona, NodeID: u.ID})
	}

	var trace []string
	for i, st := range completedPod.Steps {
		trace = append(trace, fmt.Sprintf("Step %d/%d done: %s", i+1, len(completedPod.Steps), st.Label))
	}
	if completedPod.SessionID != "" {
		sid := completedPod.SessionID
		if len(sid) > 8 {
			sid = sid[:8]
		}
		trace = append(trace, "Session ID: "+sid+" (available for follow-up/revision)")
	}

	appendOrchestratorNotice(b, &completedPod, goal, "Task", sb.String(), actions, trace)

	// Emit a full executive Goal Completed wrap-up if any parent goal just finished all tasks
	for _, g := range newlyCompletedGoals {
		emitGoalCompletedWrapUp(b, g)
	}
}

func emitGoalCompletedWrapUp(b *domain.Board, g domain.CanvasNode) {
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Goal complete — ready for close review: \"%s\"** — all %d task pod(s) finished.\n", g.Title, len(g.SpawnedTaskIDs))

	var totalDiffs int
	var actions []domain.ChatActionRef
	actions = append(actions, domain.ChatActionRef{Label: "Goal Card", NodeID: g.ID})
	if g.CloseReview != nil && g.CloseReview.SummaryDocID != "" {
		actions = append(actions, domain.ChatActionRef{Label: "What Was Done Summary", NodeID: g.CloseReview.SummaryDocID})
	}

	podIDSet := make(map[string]bool, len(g.SpawnedTaskIDs))
	for _, tid := range g.SpawnedTaskIDs {
		podIDSet[tid] = true
		for _, n := range b.Nodes {
			if n.ID == tid && n.Type == "agent" {
				line := fmt.Sprintf("\n- **%s** (%s) — *%s* (%s", n.Persona, n.RoleLabel, n.Title, formatElapsed(n.ElapsedSeconds))
				if n.FilesTouched > 0 {
					line += fmt.Sprintf(", %d file(s)", n.FilesTouched)
				}
				line += ")"
				if sum := strings.TrimSpace(n.ResultSummary); sum != "" {
					first := strings.Split(sum, "\n")[0]
					if len(first) > 140 {
						first = first[:140] + "…"
					}
					line += ": " + first
				}
				sb.WriteString(line)
			}
		}
	}

	for _, n := range b.Nodes {
		if n.Type == "diff" && podIDSet[n.SourceAgentID] {
			totalDiffs++
			if len(actions) < 5 {
				actions = append(actions, domain.ChatActionRef{Label: path.Base(n.FilePath), NodeID: n.ID})
			}
		}
	}
	if g.CloseReview != nil && g.CloseReview.FilePath != "" {
		fmt.Fprintf(&sb, "\n\nGenerated **What Was Done** summary doc (`%s`). Review the summary and approve closing to archive this goal.", g.CloseReview.FilePath)
	} else if totalDiffs > 0 {
		fmt.Fprintf(&sb, "\n\n%d deliverable artifact(s) posted on the canvas. Review and approve closing to archive.", totalDiffs)
	} else {
		sb.WriteString("\n\nReview the summary and approve closing to archive this workstream.")
	}

	appendOrchestratorNotice(b, nil, &g, "Review", sb.String(), actions, nil)
}

func emitPodGateNotice(b *domain.Board, pod *domain.CanvasNode, title, detail, cmdPreview string) {
	if pod == nil {
		return
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**%s** (%s) needs your input on **\"%s\"**: %s", pod.Persona, pod.RoleLabel, pod.Title, title)
	if detail != "" && detail != title {
		fmt.Fprintf(&sb, "\n%s", detail)
	}
	if cmdPreview != "" {
		fmt.Fprintf(&sb, "\nCommand: `%s`", cmdPreview)
	}
	sb.WriteString("\nOpen the **Inbox** tab to approve, deny, or answer.")
	appendOrchestratorNotice(b, pod, nil, "Approval", sb.String(),
		[]domain.ChatActionRef{{Label: pod.Persona + " Pod", NodeID: pod.ID}},
		recentPodTerminalTrace(*pod, 3))
}

func emitPodFailedNotice(b *domain.Board, pod domain.CanvasNode, errText string) {
	text := fmt.Sprintf("**%s** (%s) hit an error on **\"%s\"** after %s (%s):\n%s\n\nInspect the session, tell me how to steer/retry %s, or disband the pod.",
		pod.Persona, pod.RoleLabel, pod.Title, formatElapsed(pod.ElapsedSeconds), pod.DeviceName, errText, pod.Persona)
	appendOrchestratorNotice(b, &pod, nil, "Error", text,
		[]domain.ChatActionRef{{Label: pod.Persona + " Pod", NodeID: pod.ID}},
		recentPodTerminalTrace(pod, 5))
}

func emitPodStuckNotice(b *domain.Board, pod domain.CanvasNode, silentFor time.Duration) {
	lastLine := "no CLI output received yet"
	if len(pod.TerminalLines) > 0 {
		lastLine = pod.TerminalLines[len(pod.TerminalLines)-1].Text
		if len(lastLine) > 140 {
			lastLine = lastLine[:140] + "…"
		}
	}
	text := fmt.Sprintf("**%s** (%s) on **\"%s\"** may be stuck — no output for %s on %s.\nLatest stream line: `%s`\nYou can inspect their terminal, ask me to steer them, or disband.",
		pod.Persona, pod.RoleLabel, pod.Title, formatElapsed(int(silentFor.Seconds())), pod.DeviceName, lastLine)
	appendOrchestratorNotice(b, &pod, nil, "Control", text,
		[]domain.ChatActionRef{{Label: pod.Persona + " Pod", NodeID: pod.ID}},
		recentPodTerminalTrace(pod, 4))
}

func emitPodResumedNotice(b *domain.Board, pod domain.CanvasNode, msg string) {
	text := fmt.Sprintf("Resumed **%s** (%s) on %s for **\"%s\"** (%s).",
		pod.Persona, pod.RoleLabel, pod.DeviceName, pod.Title, msg)
	appendOrchestratorNotice(b, &pod, nil, "Steering", text,
		[]domain.ChatActionRef{{Label: pod.Persona + " Pod", NodeID: pod.ID}}, nil)
}

func emitDeviceStateNotice(b *domain.Board, devName string, online bool, affected []domain.CanvasNode) {
	if len(affected) == 0 {
		return
	}
	var names []string
	var actions []domain.ChatActionRef
	for _, p := range affected {
		names = append(names, fmt.Sprintf("%s (%s)", p.Persona, p.Title))
		if len(actions) < 3 {
			actions = append(actions, domain.ChatActionRef{Label: p.Persona + " Pod", NodeID: p.ID})
		}
	}
	var text string
	if online {
		text = fmt.Sprintf("Device **%s** reconnected — automatically resuming %d pod(s): %s.", devName, len(affected), strings.Join(names, ", "))
	} else {
		text = fmt.Sprintf("Device **%s** went offline — paused %d active pod(s): %s. Reconnect `teefd` to resume automatically.", devName, len(affected), strings.Join(names, ", "))
	}
	appendOrchestratorNotice(b, &affected[0], nil, "Device", text, actions, nil)
}
