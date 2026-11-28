package orchestrator

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
)

var (
	ErrGoalNotFound      = errors.New("goal not found")
	ErrGoalNotInPlan     = errors.New("goal is not awaiting plan approval")
	ErrCloseNotApproved  = errors.New("close review requires operator approval")
	ErrWorkstreamBusy    = errors.New("another goal is still running on this workstream")
)

// ActivePods returns the agent nodes that may still have a live job on a device.
func ActivePods(nodes []domain.CanvasNode) []domain.CanvasNode {
	var out []domain.CanvasNode
	for _, n := range nodes {
		if n.Type == "agent" && isActivePod(n) {
			out = append(out, n)
		}
	}
	return out
}

func isActivePod(n domain.CanvasNode) bool {
	switch n.Status {
	case "done", "approved", "error":
		return false
	}
	return true
}

// busyWorkstreamGoal returns another goal on the same workstream that still has
// live pods. Two such goals would edit the same branch and worktree in parallel.
func busyWorkstreamGoal(b *domain.Board, goal domain.CanvasNode) *domain.CanvasNode {
	if goal.TargetBranch == "" {
		return nil
	}
	pods := make(map[string]domain.CanvasNode)
	for _, n := range b.Nodes {
		if n.Type == "agent" {
			pods[n.ID] = n
		}
	}
	for i := range b.Nodes {
		g := b.Nodes[i]
		if g.Type != "goal" || g.ID == goal.ID || g.TargetBranch != goal.TargetBranch {
			continue
		}
		for _, id := range g.SpawnedTaskIDs {
			if p, ok := pods[id]; ok && isActivePod(p) {
				return &b.Nodes[i]
			}
		}
	}
	return nil
}

func findGoalIndex(b *domain.Board, goalID string) int {
	q := strings.ToLower(strings.TrimSpace(goalID))
	for i := range b.Nodes {
		if b.Nodes[i].Type != "goal" {
			continue
		}
		if strings.ToLower(b.Nodes[i].ID) == q || (b.Nodes[i].ShortID != "" && strings.ToLower(b.Nodes[i].ShortID) == q) {
			return i
		}
	}
	return -1
}

// ApproveGoalPlan approves a goal in 'plan' state, materializing and starting its planned pods (respecting DAG dependencies).
func ApproveGoalPlan(
	board domain.Board,
	goalID string,
	overrideTasks []domain.PlannedTask,
	teams []domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	simMode bool,
) (Result, error) {
	teams = filterTeamsForBoard(teams, board.ID)
	idx := findGoalIndex(&board, goalID)
	if idx == -1 {
		return Result{Board: board}, ErrGoalNotFound
	}
	goal := board.Nodes[idx]
	if goal.Status != "plan" {
		return Result{Board: board}, ErrGoalNotInPlan
	}
	if other := busyWorkstreamGoal(&board, goal); other != nil {
		return Result{Board: board}, fmt.Errorf("%w: %q (%s) still has live pods; close or disband it first", ErrWorkstreamBusy, other.Title, goal.TargetBranch)
	}

	var tasks []domain.PlannedTask
	if len(overrideTasks) > 0 {
		tasks = overrideTasks
	} else if goal.Plan != nil {
		tasks = goal.Plan.Tasks
	}
	if len(tasks) == 0 {
		return Result{Board: board}, errors.New("goal plan has no tasks to execute")
	}

	activeTeam := findTeam(teams, board.ActiveTeamID)
	frameCount := 0
	for _, n := range board.Nodes {
		if n.Type == "frame" {
			frameCount++
		}
	}

	baseX := goal.X + goal.Width + 90.0
	baseY := math.Max(60, goal.Y-68)
	frameID := uid("frame")

	spawned := make([]domain.CanvasNode, 0, len(tasks))
	spawnedIDs := make([]string, 0, len(tasks))

	for i, pt := range tasks {
		var m *domain.TeamMember
		if activeTeam != nil {
			for mi := range activeTeam.Members {
				if (pt.OwnerMemberID != "" && activeTeam.Members[mi].ID == pt.OwnerMemberID) ||
					(pt.OwnerName != "" && strings.EqualFold(activeTeam.Members[mi].Name, pt.OwnerName)) {
					m = &activeTeam.Members[mi]
					break
				}
			}
			if m == nil && len(activeTeam.Members) > 0 {
				m = &activeTeam.Members[i%len(activeTeam.Members)]
			}
		}

		tgt := resolvedTarget{
			DeviceID:   pt.DeviceID,
			DeviceName: pt.DeviceName,
			WorkingDir: pt.WorkingDir,
			CliRuntime: pt.CliRuntime,
		}
		if tgt.DeviceID == "" || tgt.WorkingDir == "" {
			res := resolveDeviceTarget(board, m, devices, pt.Prompt+" "+goal.Prompt)
			if tgt.DeviceID == "" {
				tgt.DeviceID = res.DeviceID
			}
			if tgt.DeviceName == "" {
				tgt.DeviceName = res.DeviceName
			}
			if tgt.WorkingDir == "" {
				tgt.WorkingDir = res.WorkingDir
			}
			if tgt.CliRuntime == "" {
				tgt.CliRuntime = res.CliRuntime
			}
		}

		name, role, mono, hex, avURL, model, eff, pid, mid := pt.OwnerName, pt.OwnerRole, "AG", "#E05A47", "", pt.Model, pt.EffortLevel, "", pt.OwnerMemberID
		var skIDs []string
		if m != nil {
			if name == "" {
				name = m.Name
			}
			if role == "" {
				role = m.Role
			}
			mono, hex, avURL, pid, mid = m.Monogram, m.AccentHex, m.AvatarURL, m.PersonaID, m.ID
			if model == "" {
				model = m.Model
			}
			if eff == "" {
				eff = m.EffortLevel
			}
			skIDs = append([]string{}, m.SkillIDs...)
		}
		if name == "" {
			name = "Team Agent"
		}
		if role == "" {
			role = "Specialist"
		}
		if eff == "" {
			eff = "high"
		}
		if tgt.CliRuntime == "" {
			tgt.CliRuntime = "Claude Code"
		}
		if mono == "AG" && len(name) >= 2 {
			mono = strings.ToUpper(name[:2])
		}

		var steps []domain.AgentStep
		for _, s := range pt.Steps {
			if st := strings.TrimSpace(s); st != "" {
				steps = append(steps, domain.AgentStep{ID: uid("st"), Label: st, Done: false})
			}
		}
		if len(steps) == 0 {
			steps = []domain.AgentStep{
				{ID: uid("st"), Label: "Dispatch to " + tgt.DeviceName, Done: false},
				{ID: uid("st"), Label: "Execute: " + pt.Title, Done: false},
				{ID: uid("st"), Label: "Verify & complete output", Done: false},
			}
		}

		est := pt.EstimatedSeconds
		if est <= 0 {
			est = defaultEstimatedSeconds(eff)
		}

		podID := uid("agent")
		spawnedIDs = append(spawnedIDs, podID)
		termKind := "info"
		termText := fmt.Sprintf("Dispatching to %s (%s) via %s…", tgt.DeviceName, tgt.WorkingDir, tgt.CliRuntime)
		if simMode {
			termKind = "cmd"
			termText = fmt.Sprintf("[%s] $ %s --effort %s --dir %s", tgt.DeviceName, cliCommandPrefix(tgt.CliRuntime), eff, tgt.WorkingDir)
		}
		pod := domain.CanvasNode{
			ID: podID, Type: "agent", MemberID: mid, PersonaID: pid, PersonaName: findPersonaName(personas, pid),
			Persona: name, RoleLabel: role, Monogram: mono, AccentHex: hex, AvatarURL: avURL,
			CliRuntime: tgt.CliRuntime, Model: model, EffortLevel: eff,
			DeviceID: tgt.DeviceID, DeviceName: tgt.DeviceName, WorkingDir: tgt.WorkingDir, EquippedSkillIDs: skIDs,
			Title: pt.Title, Summary: pt.Prompt, OwnedPaths: append([]string{}, pt.OwnedPaths...),
			Status: "running", ElapsedSeconds: 0, EstimatedSeconds: est, FilesTouched: 0, Steps: steps,
			Logs: []string{fmt.Sprintf("Plan approved — dispatched to %s (%s) via %s", tgt.DeviceName, tgt.WorkingDir, tgt.CliRuntime)},
			TerminalLines: []domain.TerminalLine{{
				ID: uid("tl"), Time: clockTime(), Kind: termKind, Text: termText,
			}},
			X: baseX + 34 + float64(i%2)*388, Y: baseY + 68 + float64(i/2)*276, Width: 364, Height: 248, ZIndex: 12,
		}
		spawned = append(spawned, pod)
	}

	// Resolve inter-task DAG dependencies from planned tasks.
	var siblingDepEdges []domain.CanvasEdge
	hasEdge := make(map[string]bool)
	for i, pt := range tasks {
		if len(pt.DependsOn) == 0 {
			continue
		}
		var depNames []string
		for _, rawDep := range pt.DependsOn {
			want := strings.ToLower(strings.TrimSpace(rawDep))
			if want == "" {
				continue
			}
			for j := range spawned {
				if j == i {
					continue
				}
				if strings.ToLower(tasks[j].ID) == want ||
					strings.ToLower(spawned[j].Persona) == want ||
					strings.ToLower(spawned[j].Title) == want ||
					strings.Contains(strings.ToLower(spawned[j].Title), want) {
					revKey := spawned[i].ID + "->" + spawned[j].ID
					fwdKey := spawned[j].ID + "->" + spawned[i].ID
					if hasEdge[fwdKey] || hasEdge[revKey] {
						break
					}
					hasEdge[fwdKey] = true
					siblingDepEdges = append(siblingDepEdges, domain.CanvasEdge{
						ID: uid("edge"), SourceID: spawned[j].ID, TargetID: spawned[i].ID, Kind: "dependency", Label: "Handoff",
					})
					depNames = append(depNames, spawned[j].Persona)
					break
				}
			}
		}
		if len(depNames) > 0 {
			waitText := "Waiting on " + strings.Join(depNames, ", ")
			spawned[i].Status = "queued"
			spawned[i].WaitingOn = waitText
			spawned[i].Logs = []string{"Queued — " + waitText}
			spawned[i].TerminalLines = []domain.TerminalLine{{
				ID: uid("tl"), Time: clockTime(), Kind: "info",
				Text: fmt.Sprintf("Queued on %s — %s", spawned[i].DeviceName, waitText),
			}}
		}
	}

	var readyPods []domain.CanvasNode
	for i := range spawned {
		if spawned[i].Status == "running" {
			readyPods = append(readyPods, spawned[i])
		}
	}
	if len(readyPods) == 0 && len(spawned) > 0 {
		spawned[0].Status = "running"
		spawned[0].WaitingOn = ""
		readyPods = append(readyPods, spawned[0])
	}

	frameW := 436.0
	if len(spawned) > 1 {
		frameW = 824.0
	}
	frameH := 356.0
	if len(spawned) > 2 {
		frameH = 632.0
	}
	frameTitle := "Workstream: " + goal.Title
	if len(frameTitle) > 38 {
		frameTitle = frameTitle[:38]
	}
	frameNode := domain.CanvasNode{
		ID: frameID, Type: "frame", Title: frameTitle, PhaseLabel: fmt.Sprintf("%02d", frameCount+1),
		Tone: "blue", CreatedBy: "orchestrator", X: baseX, Y: baseY, Width: frameW, Height: frameH, ZIndex: 1,
	}

	// Update goal node in place.
	if board.Nodes[idx].Plan == nil {
		board.Nodes[idx].Plan = &domain.GoalPlan{}
	}
	board.Nodes[idx].Plan.Tasks = tasks
	board.Nodes[idx].Plan.ApprovedAt = time.Now().UTC().Format(time.RFC3339)
	board.Nodes[idx].Plan.ApprovedBy = "Operator"
	board.Nodes[idx].Plan.RejectedAt = ""
	board.Nodes[idx].Plan.RejectionNote = ""
	board.Nodes[idx].Status = "orchestrating"
	board.Nodes[idx].SpawnedTaskIDs = spawnedIDs

	board.Nodes = append(board.Nodes, frameNode)
	board.Nodes = append(board.Nodes, spawned...)
	for _, pod := range spawned {
		board.Edges = append(board.Edges, domain.CanvasEdge{
			ID: uid("edge"), SourceID: goal.ID, TargetID: pod.ID, Kind: "dependency", Label: pod.RoleLabel,
		})
	}
	board.Edges = append(board.Edges, siblingDepEdges...)
	for _, n := range board.Nodes {
		if n.Type == "memory" && len(spawned) > 0 {
			board.Edges = append(board.Edges, domain.CanvasEdge{ID: uid("edge"), SourceID: n.ID, TargetID: spawned[0].ID, Kind: "context"})
			break
		}
	}

	// Resolve any open plan_approval inbox item for this goal.
	for i := range board.InboxItems {
		if board.InboxItems[i].NodeID == goal.ID && board.InboxItems[i].Kind == "plan_approval" && board.InboxItems[i].Status == "open" {
			board.InboxItems[i].Status = "resolved"
			board.InboxItems[i].Resolution = "Plan approved by Operator"
		}
	}

	board.AssignShortIDs()

	actions := []domain.ChatActionRef{{Label: "Goal Card", NodeID: goal.ID}}
	for _, pod := range spawned {
		actions = append(actions, domain.ChatActionRef{Label: pod.Persona + " Pod", NodeID: pod.ID})
	}
	board.ChatMessages = append(board.ChatMessages, domain.ChatMessage{
		ID:        uid("chat"),
		Sender:    "orchestrator",
		Category:  "goal",
		GoalID:    goal.ID,
		GoalTitle: goal.Title,
		IntentTag: "Goal",
		Timestamp: "Just now",
		Text:      fmt.Sprintf("Plan approved for **%q**. Started %d pod(s) (%d running, %d queued).", goal.Title, len(spawned), len(readyPods), len(spawned)-len(readyPods)),
		Actions:   actions,
	})
	board.Activities = append([]domain.ActivityItem{{
		ID:        uid("act"),
		Actor:     "Operator",
		Action:    fmt.Sprintf("approved plan for %q", goal.Title),
		Detail:    fmt.Sprintf("Started %d pod(s) (%d running, %d queued)", len(spawned), len(readyPods), len(spawned)-len(readyPods)),
		NodeID:    goal.ID,
		Timestamp: "Just now",
		Kind:      "handoff",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"

	// Refresh readyPods with their assigned ShortIDs.
	readyIDs := make(map[string]bool, len(readyPods))
	for _, p := range readyPods {
		readyIDs[p.ID] = true
	}
	var refreshedReady []domain.CanvasNode
	for _, n := range board.Nodes {
		if readyIDs[n.ID] {
			refreshedReady = append(refreshedReady, n)
		}
	}

	return Result{
		Board:       board,
		FocusNodeID: goal.ID,
		SpawnedPods: refreshedReady,
		ToastTitle:  "Plan approved",
		ToastDetail: fmt.Sprintf("Started %d pod(s) for %s", len(refreshedReady), goal.Title),
		ToastTone:   "success",
	}, nil
}

// RejectGoalPlan records a rejection note on a planned goal (or discards it completely if discard=true).
func RejectGoalPlan(board domain.Board, goalID, note string, discard bool) (domain.Board, error) {
	idx := findGoalIndex(&board, goalID)
	if idx == -1 {
		return board, ErrGoalNotFound
	}
	goal := board.Nodes[idx]
	if goal.Status != "plan" {
		return board, ErrGoalNotInPlan
	}
	note = strings.TrimSpace(note)
	if discard {
		nextBoard, _, _, _, _ := DisbandGoal(board, goal.ID)
		nextBoard.ChatMessages = append(nextBoard.ChatMessages, domain.ChatMessage{
			ID:        uid("chat"),
			Sender:    "orchestrator",
			Category:  "workspace",
			IntentTag: "Disband",
			Timestamp: "Just now",
			Text:      fmt.Sprintf("Discarded plan for %q before starting any pods.", goal.Title),
		})
		return nextBoard, nil
	}

	if board.Nodes[idx].Plan == nil {
		board.Nodes[idx].Plan = &domain.GoalPlan{}
	}
	board.Nodes[idx].Plan.RejectedAt = time.Now().UTC().Format(time.RFC3339)
	board.Nodes[idx].Plan.RejectionNote = note
	for i := range board.InboxItems {
		if board.InboxItems[i].NodeID == goal.ID && board.InboxItems[i].Kind == "plan_approval" && board.InboxItems[i].Status == "open" {
			board.InboxItems[i].Status = "resolved"
			board.InboxItems[i].Resolution = "Plan rejected: " + note
		}
	}
	msg := fmt.Sprintf("Held plan for %q (no pods started).", goal.Title)
	if note != "" {
		msg += " Feedback: " + note
	}
	board.ChatMessages = append(board.ChatMessages, domain.ChatMessage{
		ID:        uid("chat"),
		Sender:    "orchestrator",
		Category:  "goal",
		GoalID:    goal.ID,
		GoalTitle: goal.Title,
		IntentTag: "Plan",
		Timestamp: "Just now",
		Text:      msg + " Tell me how to adjust the plan, or approve when ready.",
		Actions:   []domain.ChatActionRef{{Label: "Goal Plan", NodeID: goal.ID}},
	})
	board.UpdatedAt = "Just now"
	return board, nil
}

// compactCount renders a count as 950, 12.3k or 4.1M.
func compactCount(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprintf("%d", n)
}

// BuildCloseReview generates a 'What Was Done' summary markdown document and moves the goal into 'close_review' state.
func BuildCloseReview(board *domain.Board, goalID string) (*domain.CloseReview, *domain.CanvasNode) {
	idx := findGoalIndex(board, goalID)
	if idx == -1 {
		return nil, nil
	}
	board.AssignShortIDs()
	g := &board.Nodes[idx]

	var pods []domain.CanvasNode
	podSet := make(map[string]bool, len(g.SpawnedTaskIDs))
	for _, tid := range g.SpawnedTaskIDs {
		podSet[tid] = true
		for _, n := range board.Nodes {
			if n.ID == tid && n.Type == "agent" {
				pods = append(pods, n)
			}
		}
	}

	var outputs []domain.CanvasNode
	for _, n := range board.Nodes {
		if n.Type == "diff" && podSet[n.SourceAgentID] {
			outputs = append(outputs, n)
		}
	}

	var linkedAtts []domain.Attachment
	for _, a := range board.Attachments {
		if a.GoalID == g.ID || (a.PodID != "" && podSet[a.PodID]) {
			linkedAtts = append(linkedAtts, a)
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "# What Was Done: %s\n\n", g.Title)
	if g.ShortID != "" {
		fmt.Fprintf(&sb, "- **Goal:** @g:%s (`%s`)\n", g.ShortID, g.ID)
	}
	if g.TargetBranch != "" {
		fmt.Fprintf(&sb, "- **Workstream:** `%s`\n", g.TargetBranch)
	}
	totalElapsed := 0
	for _, p := range pods {
		totalElapsed += p.ElapsedSeconds
	}
	fmt.Fprintf(&sb, "- **Pods completed:** %d (total pod runtime: %s)\n", len(pods), formatSecs(totalElapsed))
	var spend domain.PodUsage
	for _, p := range pods {
		if p.Usage != nil {
			spend.AddRun(*p.Usage)
		}
	}
	if spend.Runs > 0 {
		tokens := spend.InputTokens + spend.OutputTokens + spend.CacheReadTokens + spend.CacheWriteTokens
		fmt.Fprintf(&sb, "- **Agent usage:** $%.2f at API rates · %d turns · %s tokens over %d run(s)\n", spend.CostUSD, spend.Turns, compactCount(tokens), spend.Runs)
	}
	if strings.TrimSpace(g.Prompt) != "" {
		fmt.Fprintf(&sb, "\n## Objective\n%s\n", strings.TrimSpace(g.Prompt))
	}

	sb.WriteString("\n## Completed Work\n")
	if len(pods) == 0 {
		sb.WriteString("- No task pods were executed.\n")
	}
	for _, p := range pods {
		ref := p.ID
		if p.ShortID != "" {
			ref = "@t:" + p.ShortID
		}
		fmt.Fprintf(&sb, "\n### %s — %s (%s) [%s]\n", p.Title, p.Persona, p.RoleLabel, ref)
		fmt.Fprintf(&sb, "- **Status:** %s · **Elapsed:** %s\n", p.Status, formatSecs(p.ElapsedSeconds))
		if len(p.ModifiedFiles) > 0 {
			fmt.Fprintf(&sb, "- **Files modified:** %s\n", strings.Join(p.ModifiedFiles, ", "))
		}
		if sum := strings.TrimSpace(p.ResultSummary); sum != "" {
			fmt.Fprintf(&sb, "\n%s\n", sum)
		} else if len(p.Steps) > 0 {
			for _, st := range p.Steps {
				mark := "[ ]"
				if st.Done {
					mark = "[x]"
				}
				fmt.Fprintf(&sb, "- %s %s\n", mark, st.Label)
			}
		}
	}

	if len(outputs) > 0 {
		sb.WriteString("\n## Deliverable Outputs\n")
		for _, o := range outputs {
			ref := o.ID
			if o.ShortID != "" {
				ref = "@o:" + o.ShortID
			}
			fmt.Fprintf(&sb, "- **%s** [%s] by %s — %s\n", o.FilePath, ref, o.AuthorAgent, o.Summary)
		}
	}

	if len(linkedAtts) > 0 {
		sb.WriteString("\n## Linked Attachments\n")
		for _, a := range linkedAtts {
			ref := a.ID
			if a.ShortID != "" {
				ref = "@a:" + a.ShortID
			}
			fmt.Fprintf(&sb, "- **%s** [%s] (%s, %d bytes)\n", a.FileName, ref, a.MimeType, a.SizeBytes)
		}
	}

	markdown := strings.TrimSpace(sb.String())
	rawLines := strings.Split(markdown, "\n")
	diffLines := make([]domain.DiffLine, 0, len(rawLines))
	for i, line := range rawLines {
		diffLines = append(diffLines, domain.DiffLine{
			ID:         uid("dl"),
			Type:       "add",
			LineNumber: i + 1,
			Content:    line,
		})
	}

	docPath := fmt.Sprintf("summary/%s-what-was-done.md", slugify(g.Title, 28))
	docID := ""
	if g.CloseReview != nil && g.CloseReview.SummaryDocID != "" {
		for i := range board.Nodes {
			if board.Nodes[i].ID == g.CloseReview.SummaryDocID {
				docID = board.Nodes[i].ID
				board.Nodes[i].Lines = diffLines
				board.Nodes[i].ReviewStatus = "pending"
				board.Nodes[i].Summary = "What Was Done — Close Review for " + g.Title
				break
			}
		}
	}

	var docNode domain.CanvasNode
	if docID == "" {
		docID = uid("diff")
		docNode = domain.CanvasNode{
			ID:           docID,
			Type:         "diff",
			FilePath:     docPath,
			Language:     "markdown",
			AuthorAgent:  "Orchestrator",
			Summary:      "What Was Done — Close Review for " + g.Title,
			ReviewStatus: "pending",
			GoalID:       g.ID,
			Lines:        diffLines,
			Comments:     []domain.DiffComment{},
			X:            g.X + g.Width + 520,
			Y:            g.Y,
			Width:        420,
			Height:       340,
			ZIndex:       14,
		}
		board.Nodes = append(board.Nodes, docNode)
		board.Edges = append(board.Edges, domain.CanvasEdge{
			ID: uid("edge"), SourceID: g.ID, TargetID: docID, Kind: "produces", Label: "Close Summary",
		})
	}

	// Re-fetch g pointer in case append reallocated board.Nodes.
	idx = findGoalIndex(board, goalID)
	g = &board.Nodes[idx]
	now := time.Now().UTC().Format(time.RFC3339)
	review := &domain.CloseReview{
		Status:       "pending_approval",
		SummaryDocID: docID,
		FilePath:     docPath,
		Summary:      markdown,
		GeneratedAt:  now,
	}
	g.Status = "close_review"
	g.CloseReview = review

	hasOpenReview := false
	for _, item := range board.InboxItems {
		if item.NodeID == g.ID && item.Kind == "close_review" && item.Status == "open" {
			hasOpenReview = true
			break
		}
	}
	if !hasOpenReview {
		board.InboxItems = append([]domain.InboxItem{{
			ID:        uid("inbox"),
			NodeID:    g.ID,
			AgentName: "Orchestrator",
			Kind:      "close_review",
			Title:     "Review & approve close: " + g.Title,
			Detail:    fmt.Sprintf("All %d pod(s) finished. Review the 'What Was Done' summary (%s) and approve to close & archive this goal.", len(pods), docPath),
			Options:   []string{"Approve & close goal", "Request follow-up"},
			Status:    "open",
			CreatedAt: "Just now",
		}}, board.InboxItems...)
	}

	board.AssignShortIDs()
	for i := range board.Nodes {
		if board.Nodes[i].ID == docID {
			docNode = board.Nodes[i]
			break
		}
	}
	board.UpdatedAt = "Just now"
	return review, &docNode
}

// ApproveCloseReview approves a goal's close-review summary document and closes & archives the goal.
func ApproveCloseReview(board domain.Board, goalID, teamName string) (domain.Board, *domain.ArchivedGoal, error) {
	idx := findGoalIndex(&board, goalID)
	if idx == -1 {
		return board, nil, ErrGoalNotFound
	}
	realGoalID := board.Nodes[idx].ID
	if board.Nodes[idx].CloseReview == nil {
		BuildCloseReview(&board, realGoalID)
		idx = findGoalIndex(&board, realGoalID)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	board.Nodes[idx].CloseReview.Status = "approved"
	board.Nodes[idx].CloseReview.ApprovedAt = now
	summaryText := board.Nodes[idx].CloseReview.Summary
	summaryDocID := board.Nodes[idx].CloseReview.SummaryDocID

	for i := range board.Nodes {
		if summaryDocID != "" && board.Nodes[i].ID == summaryDocID {
			board.Nodes[i].ReviewStatus = "approved"
		}
	}
	for i := range board.InboxItems {
		if board.InboxItems[i].NodeID == realGoalID && board.InboxItems[i].Kind == "close_review" && board.InboxItems[i].Status == "open" {
			board.InboxItems[i].Status = "resolved"
			board.InboxItems[i].Resolution = "Close review approved by Operator"
		}
	}

	closedBoard, arch := CloseGoal(board, realGoalID, teamName)
	if arch != nil && summaryText != "" {
		arch.SummaryNote = summaryText
		if len(closedBoard.ArchivedGoals) > 0 && closedBoard.ArchivedGoals[0].ID == arch.ID {
			closedBoard.ArchivedGoals[0].SummaryNote = summaryText
		}
	}
	return closedBoard, arch, nil
}

// RequestCloseChanges rejects closing a goal and moves it back to orchestrating with feedback for follow-up.
func RequestCloseChanges(board domain.Board, goalID, note string) (domain.Board, error) {
	idx := findGoalIndex(&board, goalID)
	if idx == -1 {
		return board, ErrGoalNotFound
	}
	g := &board.Nodes[idx]
	note = strings.TrimSpace(note)
	if note == "" {
		note = "Follow-up changes requested before closing."
	}
	if g.CloseReview == nil {
		BuildCloseReview(&board, g.ID)
		idx = findGoalIndex(&board, goalID)
		g = &board.Nodes[idx]
	}
	g.CloseReview.Status = "changes_requested"
	g.CloseReview.RejectionNote = note
	g.Status = "orchestrating"

	if g.CloseReview.SummaryDocID != "" {
		for i := range board.Nodes {
			if board.Nodes[i].ID == g.CloseReview.SummaryDocID {
				board.Nodes[i].ReviewStatus = "changes_requested"
			}
		}
	}
	for i := range board.InboxItems {
		if board.InboxItems[i].NodeID == g.ID && board.InboxItems[i].Kind == "close_review" && board.InboxItems[i].Status == "open" {
			board.InboxItems[i].Status = "resolved"
			board.InboxItems[i].Resolution = "Changes requested: " + note
		}
	}

	board.ChatMessages = append(board.ChatMessages, domain.ChatMessage{
		ID:        uid("chat"),
		Sender:    "orchestrator",
		Category:  "goal",
		GoalID:    g.ID,
		GoalTitle: g.Title,
		IntentTag: "Review",
		Timestamp: "Just now",
		Text:      fmt.Sprintf("Kept **%q** open for follow-up. Operator feedback: %s", g.Title, note),
		Actions:   []domain.ChatActionRef{{Label: "Goal Card", NodeID: g.ID}},
	})
	board.Activities = append([]domain.ActivityItem{{
		ID:        uid("act"),
		Actor:     "Operator",
		Action:    fmt.Sprintf("requested changes before closing %q", g.Title),
		Detail:    note,
		NodeID:    g.ID,
		Timestamp: "Just now",
		Kind:      "steer",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return board, nil
}
