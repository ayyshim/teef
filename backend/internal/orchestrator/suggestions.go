package orchestrator

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/ayyshim/teef/backend/internal/domain"
)

var (
	reNonAlnum          = regexp.MustCompile(`[^a-z0-9]+`)
	reAuditPersona      = regexp.MustCompile(`(?i)audit|review|verify|critic|fact|cite|qa`)
	reChoiceTrigger     = regexp.MustCompile(`(?i)(\?|choose|prefer|option|which\s+(?:one|approach|way|option)|decide|trade-?off|would you like|should we|shall i|want me to)`)
	reNumberedOption    = regexp.MustCompile(`(?m)^\s*(?:[-*]\s*)?(?:\*\*)?(?:Option\s+)?([1-3A-Ca-c])[\.\):]\s*(?:\*\*)?\s*(.+?)\s*$`)
	reInlineOrChoice    = regexp.MustCompile(`(?i)(?:prefer|choose|use|go with|should we|would you like)\s+([^?.!;\n]{3,42}?)\s+or\s+([^?.!;\n]{3,42}?)\?`)
	reConfirmQuestion   = regexp.MustCompile(`(?i)\b(shall i|should i|want me to|would you like me to|ready to|go ahead|proceed with|dispatch this|start this)\b`)
	reYesNoQuestion     = regexp.MustCompile(`(?i)\b(should we|do you want|would you like|can i|shall i|is it ok|is that okay|confirm)\b`)
	reErrorOrStuck      = regexp.MustCompile(`(?i)\b(error|failed|failure|stuck|offline|crash|timed? out|denied|blocked)\b`)
	reCompletionNotice  = regexp.MustCompile(`(?i)\b(completed|finished|ready|produced|merged|passed|deployed|summary)\b`)
)

func clipLabel(s string, maxLen int) string {
	s = strings.TrimSpace(strings.Trim(s, `"'*`+"`"))
	s = strings.ReplaceAll(s, "**", "")
	if idx := strings.IndexAny(s, "\n"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if len(s) <= maxLen {
		return s
	}
	return strings.TrimSpace(s[:maxLen-1]) + "…"
}

func ComputeContextAwareSuggestions(
	board domain.Board,
	activeTeam *domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	simMode bool,
) domain.SuggestionsResponse {
	board.AssignShortIDs()
	if activeTeam != nil && board.ID != "" && !activeTeam.AllowedIn(board.ID) {
		activeTeam = nil
	}

	var goals, agents, diffs []domain.CanvasNode
	nodeByID := make(map[string]domain.CanvasNode, len(board.Nodes))
	for _, n := range board.Nodes {
		nodeByID[n.ID] = n
		switch n.Type {
		case "goal":
			goals = append(goals, n)
		case "agent":
			agents = append(agents, n)
		case "diff":
			diffs = append(diffs, n)
		}
	}

	var openInbox []domain.InboxItem
	for _, item := range board.InboxItems {
		if item.Status == "open" {
			openInbox = append(openInbox, item)
		}
	}

	// Locate latest orchestrator message (and latest operator message for topic context).
	var latestOrch, latestOp *domain.ChatMessage
	for i := len(board.ChatMessages) - 1; i >= 0; i-- {
		m := &board.ChatMessages[i]
		if latestOrch == nil && m.Sender == "orchestrator" {
			cp := *m
			latestOrch = &cp
		}
		if latestOp == nil && m.Sender == "operator" {
			cp := *m
			latestOp = &cp
		}
		if latestOrch != nil && latestOp != nil {
			break
		}
	}

	// --- 1. Agent Suggestions (incorporating latest conversation + canvas context) ---
	var corpusParts []string
	corpusParts = append(corpusParts, board.Name, board.Subtitle)
	if activeTeam != nil {
		corpusParts = append(corpusParts, activeTeam.Name, activeTeam.Domain, activeTeam.Mission)
	}
	if latestOrch != nil {
		corpusParts = append(corpusParts, latestOrch.Text)
	}
	if latestOp != nil {
		corpusParts = append(corpusParts, latestOp.Text)
	}
	for _, g := range goals {
		corpusParts = append(corpusParts, g.Title, g.Prompt)
	}
	for _, a := range agents {
		corpusParts = append(corpusParts, a.Title, a.Summary)
	}
	for _, m := range board.MountedDirectories {
		for _, d := range devices {
			if d.ID != m.DeviceID {
				continue
			}
			for _, dir := range d.Directories {
				if dir.ID == m.DirectoryID {
					corpusParts = append(corpusParts, dir.RepoName, dir.Path, dir.Stack)
				}
			}
		}
	}
	corpus := strings.ToLower(strings.Join(corpusParts, " "))

	existingPersona := make(map[string]bool)
	memberCount := 0
	if activeTeam != nil {
		memberCount = len(activeTeam.Members)
		for _, m := range activeTeam.Members {
			if m.PersonaID != "" {
				existingPersona[m.PersonaID] = true
			}
		}
	}

	onlineCLIs := make(map[string]bool)
	firstOnlineCLI := "Claude Code"
	for _, d := range devices {
		if d.Status == "offline" {
			continue
		}
		for _, c := range d.InstalledClis {
			if !onlineCLIs[c] && firstOnlineCLI == "Claude Code" {
				firstOnlineCLI = c
			}
			onlineCLIs[c] = true
		}
	}

	skillByID := make(map[string]domain.Skill, len(skills))
	for _, s := range skills {
		skillByID[s.ID] = s
	}

	candidateNames := []string{"Nora", "Devon", "Sienna", "Rafael", "Tessa", "Liam", "Amara", "Julian"}
	type scored struct {
		score int
		item  domain.SuggestedAgentProfile
	}
	var list []scored

	if activeTeam == nil {
		personas = nil
	}
	for idx, p := range personas {
		if existingPersona[p.ID] {
			continue
		}
		score := 0
		var reasons []string
		if activeTeam != nil && p.Domain == activeTeam.Domain {
			score += 6
			reasons = append(reasons, fmt.Sprintf("Fits %s team", activeTeam.Domain))
		}
		for _, w := range reNonAlnum.Split(strings.ToLower(p.Name+" "+p.Archetype+" "+p.Instructions), -1) {
			if len(w) > 4 && strings.Contains(corpus, w) {
				score += 4
				reasons = append(reasons, fmt.Sprintf("Matches %q context", w))
				break
			}
		}
		for _, sid := range p.RecommendedSkillIDs {
			if sk, ok := skillByID[sid]; ok {
				for _, tr := range sk.Triggers {
					if strings.Contains(corpus, strings.ToLower(tr)) {
						score += 5
						reasons = append(reasons, "Brings "+sk.Name)
						break
					}
				}
			}
		}
		if len(openInbox) > 0 && reAuditPersona.MatchString(p.Name+" "+p.Archetype) {
			score += 3
			reasons = append(reasons, "Helps clear review bottlenecks")
		}

		name := candidateNames[(memberCount+idx)%len(candidateNames)]
		cli := firstOnlineCLI
		if p.DefaultCliRuntime != "" && cliAvailable(p.DefaultCliRuntime, devices) {
			cli = p.DefaultCliRuntime
		} else if p.DefaultEffort == "max" {
			if onlineCLIs["Claude Code"] {
				cli = "Claude Code"
			} else if onlineCLIs["Gemini CLI"] {
				cli = "Gemini CLI"
			}
		} else if onlineCLIs["Gemini CLI"] {
			cli = "Gemini CLI"
		}
		role := p.Archetype
		if role == "" {
			role = p.Name
		}
		reason := fmt.Sprintf("Library %s specialist", p.Domain)
		if len(reasons) > 0 {
			if len(reasons) > 2 {
				reasons = reasons[:2]
			}
			reason = strings.Join(reasons, " · ")
		}

		list = append(list, scored{
			score: score,
			item: domain.SuggestedAgentProfile{
				ID:          "sug-" + p.ID,
				Name:        name,
				Role:        role,
				PersonaID:   p.ID,
				PersonaName: p.Name,
				SkillIDs:    p.RecommendedSkillIDs,
				CliRuntime:  cli,
				EffortLevel: p.DefaultEffort,
				Reason:      reason,
				ChatCommand: fmt.Sprintf("Add team member named %s as %s using %s at %s effort", name, p.Name, cli, p.DefaultEffort),
			},
		})
	}

	sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
	agentSuggestions := make([]domain.SuggestedAgentProfile, 0, 3)
	for i := 0; i < len(list) && i < 3; i++ {
		agentSuggestions = append(agentSuggestions, list[i].item)
	}

	// --- 2. Context-Aware Action Suggestions (prioritizing approvals, decisions & latest orchestrator message) ---
	var actions []domain.ContextActionSuggestion
	seenID := make(map[string]bool)
	seenLabel := make(map[string]bool)
	addAction := func(a domain.ContextActionSuggestion) {
		if len(actions) >= 4 || a.Label == "" || a.Prompt == "" {
			return
		}
		normLabel := strings.ToLower(strings.TrimSpace(a.Label))
		if seenID[a.ID] || seenLabel[normLabel] {
			return
		}
		seenID[a.ID] = true
		seenLabel[normLabel] = true
		if a.ActionType == "" {
			a.ActionType = "chat"
		}
		actions = append(actions, a)
	}

	// Priority 1: Pending Goal Plan Approvals
	for _, g := range goals {
		if g.Status != "plan" {
			continue
		}
		ref := g.ID
		if g.ShortID != "" {
			ref = "@g:" + g.ShortID
		}
		addAction(domain.ContextActionSuggestion{
			ID:         "act-approve-plan-" + g.ID,
			Label:      "Approve plan: " + clipLabel(g.Title, 24),
			Prompt:     fmt.Sprintf("Approve the plan for %s and start the pods", ref),
			Kind:       "approval",
			ActionType: "approve_plan",
			TargetID:   g.ID,
			Priority:   100,
		})
		addAction(domain.ContextActionSuggestion{
			ID:         "act-revise-plan-" + g.ID,
			Label:      "Adjust plan before starting",
			Prompt:     fmt.Sprintf("Before approving %s, let's adjust the plan: ", ref),
			Kind:       "decision",
			ActionType: "chat",
			TargetID:   g.ID,
			Priority:   95,
		})
		break
	}

	// Priority 2: Pending Close Review Approvals
	for _, g := range goals {
		if g.Status != "close_review" {
			continue
		}
		ref := g.ID
		if g.ShortID != "" {
			ref = "@g:" + g.ShortID
		}
		addAction(domain.ContextActionSuggestion{
			ID:         "act-approve-close-" + g.ID,
			Label:      "Approve & close: " + clipLabel(g.Title, 22),
			Prompt:     fmt.Sprintf("Approve close review for %s and archive the goal", ref),
			Kind:       "approval",
			ActionType: "approve_close",
			TargetID:   g.ID,
			Priority:   98,
		})
		docRef := ref
		docTarget := g.ID
		if g.CloseReview != nil && g.CloseReview.SummaryDocID != "" {
			docTarget = g.CloseReview.SummaryDocID
			if doc, ok := nodeByID[g.CloseReview.SummaryDocID]; ok && doc.ShortID != "" {
				docRef = "@o:" + doc.ShortID
			}
		}
		addAction(domain.ContextActionSuggestion{
			ID:         "act-review-summary-" + g.ID,
			Label:      "Review What Was Done",
			Prompt:     fmt.Sprintf("Walk me through %s and highlight any open risks before I close", docRef),
			Kind:       "followup",
			ActionType: "chat",
			TargetID:   docTarget,
			Priority:   92,
		})
		break
	}

	// Priority 3: Open Inbox Decision / Permission Gates (non-plan / non-close)
	for _, item := range openInbox {
		if item.Kind == "plan_approval" || item.Kind == "close_review" {
			continue
		}
		if len(item.Options) > 0 {
			for oi, opt := range item.Options {
				if oi >= 2 {
					break
				}
				addAction(domain.ContextActionSuggestion{
					ID:         fmt.Sprintf("act-gate-opt-%s-%d", item.ID, oi),
					Label:      clipLabel(opt, 34),
					Prompt:     fmt.Sprintf("For %s (%s): %s", item.AgentName, item.Title, opt),
					Kind:       "decision",
					ActionType: "resolve_gate",
					TargetID:   item.ID,
					Priority:   90 - oi,
				})
			}
		} else {
			addAction(domain.ContextActionSuggestion{
				ID:         "act-gate-approve-" + item.ID,
				Label:      fmt.Sprintf("Approve %s: %s", item.AgentName, clipLabel(item.Title, 20)),
				Prompt:     fmt.Sprintf("Approve %s's pending request (%s)", item.AgentName, item.Title),
				Kind:       "approval",
				ActionType: "resolve_gate",
				TargetID:   item.ID,
				Priority:   90,
			})
			addAction(domain.ContextActionSuggestion{
				ID:         "act-gate-why-" + item.ID,
				Label:      fmt.Sprintf("Explain %s's blocker", item.AgentName),
				Prompt:     fmt.Sprintf("What is %s waiting on and what are the trade-offs of approving vs denying?", item.AgentName),
				Kind:       "followup",
				ActionType: "chat",
				TargetID:   item.NodeID,
				Priority:   86,
			})
		}
		break
	}

	// Priority 4: Latest Orchestrator Message — extract pending decisions & likely Operator follow-ups
	if latestOrch != nil && strings.TrimSpace(latestOrch.Text) != "" {
		deriveSuggestionsFromOrchestratorMessage(*latestOrch, nodeByID, addAction)
	}

	// Priority 5: Lightweight Canvas State Fallbacks (only if fewer than 4 suggestions)
	if len(actions) < 4 {
		runningCount := 0
		for _, a := range agents {
			if a.Status == "running" || a.Status == "revising" {
				runningCount++
			}
		}
		if runningCount > 0 {
			addAction(domain.ContextActionSuggestion{
				ID:       "act-status-eta",
				Label:    "Status & ETA update",
				Prompt:   "Give me a live status and ETA breakdown for all active pods.",
				Kind:     "followup",
				Priority: 40,
			})
		}
	}
	if len(actions) < 4 {
		for _, d := range diffs {
			if d.ReviewStatus != "approved" {
				ref := path.Base(d.FilePath)
				if d.ShortID != "" {
					ref = "@o:" + d.ShortID
				}
				addAction(domain.ContextActionSuggestion{
					ID:       "act-review-diff-" + d.ID,
					Label:    "Review " + clipLabel(path.Base(d.FilePath), 24),
					Prompt:   fmt.Sprintf("Summarize %s and flag any edge cases or issues to check.", ref),
					Kind:     "followup",
					TargetID: d.ID,
					Priority: 35,
				})
				break
			}
		}
	}
	if len(actions) < 4 && len(goals) == 0 && activeTeam != nil {
		addAction(domain.ContextActionSuggestion{
			ID:       "act-new-goal",
			Label:    "Plan a new goal",
			Prompt:   "Help me plan a new goal for " + activeTeam.Name + ": ",
			Kind:     "followup",
			Priority: 20,
		})
	}
	if simMode && len(actions) == 0 {
		addAction(domain.ContextActionSuggestion{
			ID:       "act-status-check",
			Label:    "Summarize workspace",
			Prompt:   "Summarize what is currently on this workspace?",
			Kind:     "inquiry",
			Priority: 10,
		})
	}

	return domain.SuggestionsResponse{
		AgentSuggestions:  agentSuggestions,
		ActionSuggestions: actions,
	}
}

func deriveSuggestionsFromOrchestratorMessage(
	msg domain.ChatMessage,
	nodeByID map[string]domain.CanvasNode,
	addAction func(domain.ContextActionSuggestion),
) {
	text := strings.TrimSpace(msg.Text)
	lower := strings.ToLower(text)

	// A. Explicit choices / options when Orchestrator is asking Operator to decide.
	if reChoiceTrigger.MatchString(text) {
		opts := extractMessageOptions(text)
		for i, opt := range opts {
			if i >= 2 {
				break
			}
			addAction(domain.ContextActionSuggestion{
				ID:       fmt.Sprintf("act-msg-opt-%d", i+1),
				Label:    clipLabel(opt, 34),
				Prompt:   "Let's go with: " + opt,
				Kind:     "decision",
				Priority: 85 - i,
			})
		}
		if len(opts) > 0 {
			addAction(domain.ContextActionSuggestion{
				ID:       "act-msg-compare",
				Label:    "Compare trade-offs",
				Prompt:   "Compare the pros, cons, and risks of those options and recommend one.",
				Kind:     "followup",
				Priority: 78,
			})
		}
	}

	// B. Plan proposal or confirmation ("Shall I proceed?", "Want me to dispatch?", IntentTag == "Plan").
	if msg.IntentTag == "Plan" || reConfirmQuestion.MatchString(lower) {
		addAction(domain.ContextActionSuggestion{
			ID:       "act-msg-proceed",
			Label:    "Yes, go ahead",
			Prompt:   "Yes, go ahead with that plan.",
			Kind:     "decision",
			Priority: 82,
		})
		addAction(domain.ContextActionSuggestion{
			ID:       "act-msg-adjust",
			Label:    "Adjust scope first",
			Prompt:   "Before proceeding, adjust the approach: ",
			Kind:     "followup",
			Priority: 76,
		})
	}

	// C. Error, failure, or stuck pod notification.
	if msg.IntentTag == "Error" || reErrorOrStuck.MatchString(lower) {
		addAction(domain.ContextActionSuggestion{
			ID:       "act-msg-diagnose",
			Label:    "Diagnose root cause",
			Prompt:   "Diagnose the root cause of that failure and propose the simplest fix.",
			Kind:     "followup",
			Priority: 80,
		})
		addAction(domain.ContextActionSuggestion{
			ID:       "act-msg-retry",
			Label:    "Retry with a fix",
			Prompt:   "Retry that task after addressing the error.",
			Kind:     "decision",
			Priority: 75,
		})
	}

	// D. General question from Orchestrator (when no numbered options were extracted).
	if strings.Contains(text, "?") {
		if reYesNoQuestion.MatchString(lower) {
			addAction(domain.ContextActionSuggestion{
				ID:       "act-msg-yes",
				Label:    "Yes, proceed",
				Prompt:   "Yes, go ahead with that.",
				Kind:     "decision",
				Priority: 74,
			})
			addAction(domain.ContextActionSuggestion{
				ID:       "act-msg-no",
				Label:    "No, different approach",
				Prompt:   "No — let's take a different approach: ",
				Kind:     "decision",
				Priority: 72,
			})
		} else {
			addAction(domain.ContextActionSuggestion{
				ID:       "act-msg-recommend",
				Label:    "What do you recommend?",
				Prompt:   "Which option do you recommend and why?",
				Kind:     "followup",
				Priority: 73,
			})
		}
	}

	// E. Referenced output/pod actions in the latest orchestrator message -> tailored follow-ups.
	for _, ref := range msg.Actions {
		n, ok := nodeByID[ref.NodeID]
		if !ok {
			continue
		}
		if n.Type == "diff" {
			tag := path.Base(n.FilePath)
			if n.ShortID != "" {
				tag = "@o:" + n.ShortID
			}
			addAction(domain.ContextActionSuggestion{
				ID:       "act-msg-inspect-" + n.ID,
				Label:    "Summarize " + clipLabel(path.Base(n.FilePath), 22),
				Prompt:   fmt.Sprintf("Summarize key changes and risks in %s.", tag),
				Kind:     "followup",
				TargetID: n.ID,
				Priority: 68,
			})
			break
		}
	}

	// F. Completion / progress / conversational follow-ups.
	if msg.IntentTag == "Task" || reCompletionNotice.MatchString(lower) {
		addAction(domain.ContextActionSuggestion{
			ID:       "act-msg-verify",
			Label:    "Verify tests & edge cases",
			Prompt:   "Check whether tests and edge cases were fully verified for what just finished.",
			Kind:     "followup",
			Priority: 64,
		})
		addAction(domain.ContextActionSuggestion{
			ID:       "act-msg-next",
			Label:    "What's next & ETA?",
			Prompt:   "What remains to finish this goal and what is the updated ETA?",
			Kind:     "followup",
			Priority: 60,
		})
	} else {
		addAction(domain.ContextActionSuggestion{
			ID:       "act-msg-plan-from-chat",
			Label:    "Turn into a goal plan",
			Prompt:   "Turn that into a concrete goal plan with tasks, owners, and ETA.",
			Kind:     "decision",
			Priority: 55,
		})
		addAction(domain.ContextActionSuggestion{
			ID:       "act-msg-risks",
			Label:    "Any risks or edge cases?",
			Prompt:   "What are the main risks or edge cases to watch out for?",
			Kind:     "followup",
			Priority: 50,
		})
	}
}

func extractMessageOptions(text string) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(s string) {
		s = strings.TrimSpace(strings.TrimRight(s, ".;:"))
		s = strings.ReplaceAll(s, "**", "")
		if len(s) < 3 || len(s) > 120 {
			return
		}
		k := strings.ToLower(s)
		if !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}

	// 1. Check numbered/lettered option lines (1., 2., Option A:, Option B:).
	matches := reNumberedOption.FindAllStringSubmatch(text, -1)
	if len(matches) >= 2 {
		for _, m := range matches {
			if len(m) >= 3 {
				add(m[2])
			}
		}
		if len(out) >= 2 {
			return out
		}
	}

	// 2. Check inline "prefer X or Y?" / "should we X or Y?".
	if m := reInlineOrChoice.FindStringSubmatch(text); len(m) >= 3 {
		add(m[1])
		add(m[2])
	}
	return out
}
