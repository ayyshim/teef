package orchestrator

import (
	"fmt"
	"math"
	"strings"

	"github.com/ayyshim/teef/backend/internal/avatar"
	"github.com/ayyshim/teef/backend/internal/domain"
)

// ApplyAIDecision applies a structured AIDecision returned by the AI Orchestrator brain onto the workspace board.
func ApplyAIDecision(
	board domain.Board,
	rawText string,
	decision AIDecision,
	teams []domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	opts Options,
) Result {
	text := strings.TrimSpace(rawText)
	teams = filterTeamsForBoard(teams, board.ID)
	activeTeam := findTeam(teams, board.ActiveTeamID)

	var activeGoals []domain.CanvasNode
	for _, n := range board.Nodes {
		if n.Type == "goal" {
			activeGoals = append(activeGoals, n)
		}
	}
	var contextGoal *domain.CanvasNode
	if opts.GoalID != "" {
		for i := range activeGoals {
			if activeGoals[i].ID == opts.GoalID {
				contextGoal = &activeGoals[i]
				break
			}
		}
	}
	if contextGoal == nil && len(activeGoals) > 0 {
		contextGoal = &activeGoals[0]
	}

	action := normalizeAIAction(decision.Action)
	intentTag := decision.IntentTag
	if intentTag == "" {
		intentTag = defaultIntentTag(action)
	}

	opCat := "standalone"
	if action == "chat" && opts.ReplyToMessageID != "" {
		opCat = "inquiry"
	} else if contextGoal != nil {
		opCat = "goal"
	}
	opMsg := domain.ChatMessage{
		ID:              uid("chat"),
		Sender:          "operator",
		Text:            text,
		Timestamp:       "Just now",
		Category:        opCat,
		ParentMessageID: opts.ReplyToMessageID,
		AttachmentIDs:   opts.AttachmentIDs,
	}
	if contextGoal != nil {
		opMsg.GoalID = contextGoal.ID
		opMsg.GoalTitle = contextGoal.Title
	}

	if opts.OperatorMessageID != "" {
		opMsg.ID = opts.OperatorMessageID
	}
	appendPair := func(b *domain.Board, reply domain.ChatMessage) {
		if opts.SkipAppendOperatorMsg {
			if reply.GoalID != "" && opts.OperatorMessageID != "" {
				for i := range b.ChatMessages {
					if b.ChatMessages[i].ID == opts.OperatorMessageID {
						b.ChatMessages[i].Category = reply.Category
						b.ChatMessages[i].GoalID = reply.GoalID
						b.ChatMessages[i].GoalTitle = reply.GoalTitle
						break
					}
				}
			}
			b.ChatMessages = append(b.ChatMessages, reply)
			return
		}
		b.ChatMessages = append(b.ChatMessages, opMsg, reply)
	}

	replyMsg := domain.ChatMessage{
		ID:        uid("chat"),
		Sender:    "orchestrator",
		Text:      strings.TrimSpace(decision.Reply),
		Timestamp: "Just now",
		Category:  opCat,
		GoalID:    opMsg.GoalID,
		GoalTitle: opMsg.GoalTitle,
		IntentTag: intentTag,
	}
	if opts.ReplyToMessageID != "" {
		replyMsg.ParentMessageID = opts.ReplyToMessageID
	}

	switch action {
	case "chat":
		appendPair(&board, replyMsg)
		board.UpdatedAt = "Just now"
		return Result{Board: board}

	case "dispatch_goal":
		return applyAIDispatchGoal(board, opMsg, replyMsg, text, decision.Goal, activeTeam, personas, skills, devices, opts)

	case "dispatch_task":
		return applyAIDispatchTask(board, opMsg, replyMsg, text, decision.Task, activeTeam, personas, skills, devices, opts)

	case "steer_pods":
		directive := text
		var targetMembers []string
		if decision.Steer != nil {
			if strings.TrimSpace(decision.Steer.Directive) != "" {
				directive = strings.TrimSpace(decision.Steer.Directive)
			}
			targetMembers = decision.Steer.TargetMembers
		}
		return applyAISteerPods(board, opMsg, replyMsg, directive, targetMembers, devices, opts)

	case "add_member":
		return applyAIAddMember(board, opMsg, replyMsg, decision.AddMember, activeTeam, teams, personas, skills, devices, opts)

	case "switch_team":
		want := strings.ToLower(strings.TrimSpace(decision.TargetID))
		for _, t := range teams {
			if strings.ToLower(t.ID) == want || strings.ToLower(t.Name) == want ||
				(want != "" && strings.Contains(strings.ToLower(t.Name), want)) {
				board.ActiveTeamID = t.ID
				appendPair(&board, replyMsg)
				board.UpdatedAt = "Just now"
				return Result{Board: board, ToastTitle: "Active team switched", ToastDetail: t.Name, ToastTone: "success"}
			}
		}
		appendPair(&board, replyMsg)
		return Result{Board: board}

	case "pin_memory":
		memText := text
		memCat := "Decision"
		if decision.Memory != nil {
			if strings.TrimSpace(decision.Memory.Text) != "" {
				memText = strings.TrimSpace(decision.Memory.Text)
			}
			if strings.TrimSpace(decision.Memory.Category) != "" {
				memCat = strings.TrimSpace(decision.Memory.Category)
			}
		}
		entry := domain.MemoryEntry{
			ID: uid("mem"), Category: memCat, Text: memText,
			Source: "Orchestrator", UpdatedAt: "Just now",
		}
		memID := ""
		for i := range board.Nodes {
			if board.Nodes[i].Type == "memory" {
				memID = board.Nodes[i].ID
				board.Nodes[i].Entries = append([]domain.MemoryEntry{entry}, board.Nodes[i].Entries...)
				break
			}
		}
		if memID == "" {
			memID = uid("memory")
			board.Nodes = append(board.Nodes, domain.CanvasNode{
				ID: memID, Type: "memory", Title: "Shared Team Memory", CreatedBy: "orchestrator",
				X: 96, Y: 410, Width: 356, Height: 250, ZIndex: 10, Entries: []domain.MemoryEntry{entry},
			})
		}
		replyMsg.Actions = []domain.ChatActionRef{{Label: "Shared Team Memory", NodeID: memID}}
		appendPair(&board, replyMsg)
		board.UpdatedAt = "Just now"
		return Result{Board: board, FocusNodeID: memID, ToastTitle: "Pinned to Shared Memory", ToastDetail: memCat, ToastTone: "success"}

	case "clear_memory":
		filter := strings.ToLower(strings.TrimSpace(decision.TargetID))
		removedCount := 0
		keptNodes := make([]domain.CanvasNode, 0, len(board.Nodes))
		removedMemIDs := make(map[string]bool)
		for _, n := range board.Nodes {
			if n.Type != "memory" {
				keptNodes = append(keptNodes, n)
				continue
			}
			if filter == "" || filter == "all" {
				removedCount += len(n.Entries)
				removedMemIDs[n.ID] = true
				continue
			}
			var remEntries []domain.MemoryEntry
			for _, e := range n.Entries {
				if strings.Contains(strings.ToLower(e.Text), filter) || strings.Contains(strings.ToLower(e.Category), filter) {
					removedCount++
				} else {
					remEntries = append(remEntries, e)
				}
			}
			if len(remEntries) == 0 {
				removedMemIDs[n.ID] = true
			} else {
				n.Entries = remEntries
				keptNodes = append(keptNodes, n)
			}
		}
		board.Nodes = keptNodes
		if len(removedMemIDs) > 0 {
			keptEdges := make([]domain.CanvasEdge, 0, len(board.Edges))
			for _, e := range board.Edges {
				if !removedMemIDs[e.SourceID] && !removedMemIDs[e.TargetID] {
					keptEdges = append(keptEdges, e)
				}
			}
			board.Edges = keptEdges
		}
		appendPair(&board, replyMsg)
		board.UpdatedAt = "Just now"
		return Result{
			Board:       board,
			ToastTitle:  "Shared Memory updated",
			ToastDetail: fmt.Sprintf("Removed %d entry(s)", removedCount),
			ToastTone:   "success",
		}

	case "clear_canvas":
		includeMem := strings.Contains(strings.ToLower(decision.TargetID), "memory") || strings.EqualFold(strings.TrimSpace(decision.TargetID), "all")
		teamName := "Active Team"
		if activeTeam != nil {
			teamName = activeTeam.Name
		}
		// Archive completed goals cleanly before wiping canvas nodes
		for _, g := range activeGoals {
			if g.Status == "complete" {
				board, _ = CloseGoal(board, g.ID, teamName)
			}
		}
		var disbanded []domain.CanvasNode
		removedIDs := make(map[string]bool)
		keptNodes := make([]domain.CanvasNode, 0, len(board.Nodes))
		for _, n := range board.Nodes {
			if n.Type == "memory" && !includeMem {
				keptNodes = append(keptNodes, n)
				continue
			}
			removedIDs[n.ID] = true
			if n.Type == "agent" && (n.Status == "running" || n.Status == "revising" || n.Status == "stuck" || n.Status == "queued" || n.Status == "needs_you") {
				disbanded = append(disbanded, n)
			}
		}
		board.Nodes = keptNodes
		keptEdges := make([]domain.CanvasEdge, 0, len(board.Edges))
		for _, e := range board.Edges {
			if !removedIDs[e.SourceID] && !removedIDs[e.TargetID] {
				keptEdges = append(keptEdges, e)
			}
		}
		board.Edges = keptEdges
		keptInbox := make([]domain.InboxItem, 0, len(board.InboxItems))
		for _, item := range board.InboxItems {
			if item.Status == "open" && removedIDs[item.NodeID] {
				continue
			}
			keptInbox = append(keptInbox, item)
		}
		board.InboxItems = keptInbox
		board.Activities = append([]domain.ActivityItem{{
			ID: uid("act"), Actor: "Orchestrator", Action: "cleared workspace canvas",
			Detail: fmt.Sprintf("Removed %d node(s)", len(removedIDs)), Timestamp: "Just now", Kind: "system",
		}}, board.Activities...)
		appendPair(&board, replyMsg)
		board.UpdatedAt = "Just now"
		return Result{
			Board:       board,
			DisbandPods: disbanded,
			ToastTitle:  "Canvas cleared",
			ToastDetail: fmt.Sprintf("Removed %d item(s)", len(removedIDs)),
			ToastTone:   "success",
		}

	case "close_goal":
		goalID := resolveGoalID(activeGoals, decision.TargetID, contextGoal)
		if goalID != "" {
			teamName := "Active Team"
			if activeTeam != nil {
				teamName = activeTeam.Name
			}
			nextBoard, arch := CloseGoal(board, goalID, teamName)
			appendPair(&nextBoard, replyMsg)
			return Result{Board: nextBoard, ArchivedGoal: arch, ToastTitle: "Goal closed & archived", ToastTone: "success"}
		}
		appendPair(&board, replyMsg)
		return Result{Board: board}

	case "disband_goal":
		goalID := resolveGoalID(activeGoals, decision.TargetID, contextGoal)
		if goalID != "" {
			nextBoard, gTitle, disbandedPods, _, _ := DisbandGoal(board, goalID)
			appendPair(&nextBoard, replyMsg)
			return Result{Board: nextBoard, DisbandPods: disbandedPods, ToastTitle: "Goal disbanded", ToastDetail: gTitle, ToastTone: "warning"}
		}
		appendPair(&board, replyMsg)
		return Result{Board: board}

	case "disband_task":
		var wants []string
		for _, id := range decision.TargetIDs {
			if s := strings.ToLower(strings.TrimSpace(id)); s != "" {
				wants = append(wants, s)
			}
		}
		if raw := strings.TrimSpace(decision.TargetID); raw != "" {
			for _, part := range strings.Split(raw, ",") {
				if s := strings.ToLower(strings.TrimSpace(part)); s != "" {
					wants = append(wants, s)
				}
			}
		}
		var targetIDs []string
		seenTarget := make(map[string]bool)
		for _, n := range board.Nodes {
			if n.Type != "agent" {
				continue
			}
			matched := false
			if len(wants) == 0 {
				matched = false
			} else {
				for _, want := range wants {
					if want == "all" ||
						((want == "done" || want == "finished" || want == "completed") && (n.Status == "done" || n.Status == "approved")) ||
						strings.ToLower(n.ID) == want ||
						strings.ToLower(n.Persona) == want ||
						strings.Contains(strings.ToLower(n.Title), want) {
						matched = true
						break
					}
				}
			}
			if matched && !seenTarget[n.ID] {
				seenTarget[n.ID] = true
				targetIDs = append(targetIDs, n.ID)
			}
		}
		if len(targetIDs) > 0 {
			nextBoard := board
			var disbanded []domain.CanvasNode
			for _, aid := range targetIDs {
				var removed *domain.CanvasNode
				nextBoard, removed, _ = DisbandTask(nextBoard, aid)
				if removed != nil {
					disbanded = append(disbanded, *removed)
				}
			}
			appendPair(&nextBoard, replyMsg)
			return Result{
				Board:       nextBoard,
				DisbandPods: disbanded,
				ToastTitle:  fmt.Sprintf("Removed %d task pod(s)", len(disbanded)),
				ToastTone:   "warning",
			}
		}
		appendPair(&board, replyMsg)
		return Result{Board: board}

	case "approve_all":
		for i := range board.Nodes {
			if board.Nodes[i].Type == "diff" && board.Nodes[i].ReviewStatus != "approved" {
				board.Nodes[i].ReviewStatus = "approved"
			} else if board.Nodes[i].Type == "agent" && board.Nodes[i].Status == "needs_you" {
				board.Nodes[i].Status = "running"
				board.Nodes[i].PendingGateID = ""
				board.Nodes[i].WaitingOn = ""
			}
		}
		for i := range board.InboxItems {
			if board.InboxItems[i].Status == "open" {
				board.InboxItems[i].Status = "resolved"
				board.InboxItems[i].Resolution = "Approved via Orchestrator"
			}
		}
		appendPair(&board, replyMsg)
		board.UpdatedAt = "Just now"
		return Result{Board: board, ToastTitle: "Workspace approvals cleared", ToastTone: "success"}

	case "pause_pods", "resume_pods":
		isPause := action == "pause_pods"
		for i := range board.Nodes {
			if board.Nodes[i].Type != "agent" {
				continue
			}
			if isPause && (board.Nodes[i].Status == "running" || board.Nodes[i].Status == "revising") {
				board.Nodes[i].Status = "paused"
				board.Nodes[i].WaitingOn = "Paused by Operator"
			} else if !isPause && (board.Nodes[i].Status == "paused" || board.Nodes[i].Status == "queued") {
				board.Nodes[i].Status = "running"
				board.Nodes[i].WaitingOn = ""
			}
		}
		appendPair(&board, replyMsg)
		board.UpdatedAt = "Just now"
		return Result{Board: board}

	case "tidy_board":
		board = AutoTidy(board)
		appendPair(&board, replyMsg)
		return Result{Board: board, ToastTitle: "Canvas tidied", ToastTone: "success"}

	case "create_frame":
		title := strings.TrimSpace(decision.TargetID)
		if title == "" {
			title = "Workspace Zone"
		}
		maxRight, frameCount := 60.0, 0
		for _, n := range board.Nodes {
			if n.X+n.Width > maxRight {
				maxRight = n.X + n.Width
			}
			if n.Type == "frame" {
				frameCount++
			}
		}
		frameID := uid("frame")
		board.Nodes = append(board.Nodes, domain.CanvasNode{
			ID: frameID, Type: "frame", Title: title, PhaseLabel: fmt.Sprintf("%02d", frameCount+1),
			Tone: "amber", CreatedBy: "orchestrator", X: maxRight + 64, Y: 60, Width: 440, Height: 520, ZIndex: 1,
		})
		replyMsg.Actions = []domain.ChatActionRef{{Label: title, NodeID: frameID}}
		appendPair(&board, replyMsg)
		return Result{Board: board, FocusNodeID: frameID, ToastTitle: "Frame created", ToastDetail: title, ToastTone: "success"}

	case "create_sticky":
		stickyText := strings.TrimSpace(decision.TargetID)
		if stickyText == "" {
			stickyText = text
		}
		stickyID := uid("sticky")
		board.Nodes = append(board.Nodes, domain.CanvasNode{
			ID: stickyID, Type: "sticky", Color: "butter", Text: stickyText, Author: "Orchestrator",
			X: 140, Y: 720, Width: 230, Height: 132, ZIndex: 20,
		})
		replyMsg.Actions = []domain.ChatActionRef{{Label: "Sticky Note", NodeID: stickyID}}
		appendPair(&board, replyMsg)
		return Result{Board: board, FocusNodeID: stickyID}

	default:
		appendPair(&board, replyMsg)
		return Result{Board: board}
	}
}

func resolveGoalID(goals []domain.CanvasNode, targetID string, contextGoal *domain.CanvasNode) string {
	want := strings.ToLower(strings.TrimSpace(targetID))
	if want != "" {
		for _, g := range goals {
			if strings.ToLower(g.ID) == want || strings.ToLower(g.Title) == want || strings.Contains(strings.ToLower(g.Title), want) {
				return g.ID
			}
		}
	}
	if contextGoal != nil {
		return contextGoal.ID
	}
	return ""
}

func resolveMemberForTask(memberName string, prompt string, team *domain.AgentTeam, skills []domain.Skill) *domain.TeamMember {
	if team == nil || len(team.Members) == 0 {
		return nil
	}
	want := strings.ToLower(strings.TrimSpace(memberName))
	if want != "" {
		for i := range team.Members {
			if strings.ToLower(team.Members[i].Name) == want || strings.Contains(strings.ToLower(team.Members[i].Name), want) {
				return &team.Members[i]
			}
		}
	}
	return pickMember(prompt, team.Members, skills)
}

func resolveTargetForTask(board domain.Board, member *domain.TeamMember, devices []domain.ClientDevice, task AITaskPlan, rawText string) resolvedTarget {
	// If AI specified explicit deviceHandle + workingDir, validate it against real shared folders on that device.
	if task.DeviceHandle != "" {
		if dev := matchDeviceByHandle(task.DeviceHandle, devices); dev != nil {
			cli := "Claude Code"
			if member != nil && member.CliRuntime != "" {
				cli = member.CliRuntime
			}
			if task.WorkingDir != "" {
				trimmed := strings.TrimRight(task.WorkingDir, "/")
				for _, dir := range dev.Directories {
					dPath := strings.TrimRight(dir.Path, "/")
					if trimmed == dPath || strings.HasPrefix(trimmed, dPath+"/") {
						return resolvedTarget{dev.ID, dev.Name, dir.Path, cli}
					}
				}
			}
			if len(dev.Directories) > 0 {
				return resolvedTarget{dev.ID, dev.Name, dev.Directories[0].Path, cli}
			}
		}
	}
	return resolveDeviceTarget(board, member, devices, task.Prompt+" "+rawText)
}

func appendAIMessages(b *domain.Board, opMsg, replyMsg domain.ChatMessage, opts Options) {
	if opts.SkipAppendOperatorMsg {
		if replyMsg.GoalID != "" && opts.OperatorMessageID != "" {
			for i := range b.ChatMessages {
				if b.ChatMessages[i].ID == opts.OperatorMessageID {
					b.ChatMessages[i].Category = replyMsg.Category
					b.ChatMessages[i].GoalID = replyMsg.GoalID
					b.ChatMessages[i].GoalTitle = replyMsg.GoalTitle
					break
				}
			}
		}
		b.ChatMessages = append(b.ChatMessages, replyMsg)
		return
	}
	b.ChatMessages = append(b.ChatMessages, opMsg, replyMsg)
}

func defaultEstimatedSeconds(effort string) int {
	switch strings.ToLower(strings.TrimSpace(effort)) {
	case "low":
		return 90
	case "medium":
		return 150
	case "max", "xhigh":
		return 300
	default:
		return 210
	}
}

func applyAIDispatchGoal(
	board domain.Board,
	opMsg, replyMsg domain.ChatMessage,
	rawText string,
	plan *AIGoalPlan,
	team *domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	opts Options,
) Result {
	if team == nil || len(team.Members) == 0 {
		replyMsg.Text = "No active team with members is configured on this workspace yet. Create a team and add at least one member in Studio → Teams before dispatching work."
		replyMsg.IntentTag = "Team"
		appendAIMessages(&board, opMsg, replyMsg, opts)
		return Result{Board: board, ToastTitle: "No team configured", ToastDetail: "Open Studio → Teams to add members", ToastTone: "warning"}
	}

	title := "Orchestrated Goal"
	var taskPlans []AITaskPlan
	if plan != nil {
		if strings.TrimSpace(plan.Title) != "" {
			title = strings.TrimSpace(plan.Title)
		}
		taskPlans = plan.Tasks
	}
	if len(taskPlans) == 0 {
		taskPlans = []AITaskPlan{{
			MemberName: team.Members[0].Name,
			Title:      title,
			Prompt:     rawText,
		}}
	}
	if len(taskPlans) > 4 {
		taskPlans = taskPlans[:4]
	}

	firstMember := resolveMemberForTask(taskPlans[0].MemberName, taskPlans[0].Prompt, team, skills)
	firstTarget := resolveTargetForTask(board, firstMember, devices, taskPlans[0], rawText)
	if firstTarget.DeviceID == "" {
		replyMsg.Text = "No online device with a shared folder is available. Run `teefd share <path>` on your machine to authorize a folder, then try dispatching again."
		replyMsg.IntentTag = "Workspace"
		appendAIMessages(&board, opMsg, replyMsg, opts)
		return Result{Board: board, ToastTitle: "No shared device folder", ToastDetail: "Run teefd share <path> on your machine", ToastTone: "warning"}
	}

	maxBottom, frameCount := 60.0, 0
	for _, n := range board.Nodes {
		if n.Y+n.Height > maxBottom {
			maxBottom = n.Y + n.Height
		}
		if n.Type == "frame" {
			frameCount++
		}
	}
	goalY := 120.0
	if len(board.Nodes) > 2 {
		goalY = maxBottom + 76
	}
	goalID := uid("goal")
	frameID := uid("frame")
	baseX, baseY := 96.0+356.0+90.0, math.Max(60, goalY-68)

	mentions := ExtractDevicePathMentions(rawText, devices)
	spawned := make([]domain.CanvasNode, 0, len(taskPlans))
	spawnedIDs := make([]string, 0, len(taskPlans))

	for idx, tp := range taskPlans {
		m := resolveMemberForTask(tp.MemberName, tp.Prompt, team, skills)
		if m == nil {
			m = &team.Members[idx%len(team.Members)]
		}
		tgt := resolveTargetForTask(board, m, devices, tp, rawText)
		if tgt.DeviceID == "" {
			tgt = firstTarget
		}
		eff := m.EffortLevel
		if eff == "" {
			eff = "high"
		}
		taskTitle := strings.TrimSpace(tp.Title)
		if taskTitle == "" {
			taskTitle = title
		}
		taskPrompt := strings.TrimSpace(tp.Prompt)
		if taskPrompt == "" {
			taskPrompt = rawText
		}
		taskPrompt = FormatPromptWithMentions(taskPrompt, mentions)

		var steps []domain.AgentStep
		for _, st := range tp.Steps {
			if s := strings.TrimSpace(st); s != "" {
				steps = append(steps, domain.AgentStep{ID: uid("st"), Label: s, Done: false})
			}
		}
		if len(steps) == 0 {
			steps = []domain.AgentStep{
				{ID: uid("st"), Label: "Dispatch to " + tgt.DeviceName, Done: false},
				{ID: uid("st"), Label: "Execute: " + taskTitle, Done: false},
				{ID: uid("st"), Label: "Verify & complete output", Done: false},
			}
		}

		podEst := tp.EstimatedSeconds
		if podEst <= 0 {
			podEst = defaultEstimatedSeconds(eff)
		}
		var ownedPaths []string
		for _, op := range tp.OwnedPaths {
			if p := strings.TrimSpace(op); p != "" {
				ownedPaths = append(ownedPaths, p)
			}
		}
		podID := uid("agent")
		spawnedIDs = append(spawnedIDs, podID)
		pod := domain.CanvasNode{
			ID: podID, Type: "agent", MemberID: m.ID, PersonaID: m.PersonaID, PersonaName: findPersonaName(personas, m.PersonaID),
			Persona: m.Name, RoleLabel: m.Role, Monogram: m.Monogram, AccentHex: m.AccentHex, AvatarURL: m.AvatarURL,
			CliRuntime: tgt.CliRuntime, Model: m.Model, EffortLevel: eff,
			DeviceID: tgt.DeviceID, DeviceName: tgt.DeviceName, WorkingDir: tgt.WorkingDir, EquippedSkillIDs: append([]string{}, m.SkillIDs...),
			Title: taskTitle, Summary: taskPrompt, OwnedPaths: ownedPaths,
			Status: "running", ElapsedSeconds: 0, EstimatedSeconds: podEst, FilesTouched: 0, Steps: steps,
			Logs: []string{fmt.Sprintf("Dispatched to %s (%s) via %s", tgt.DeviceName, tgt.WorkingDir, tgt.CliRuntime)},
			TerminalLines: []domain.TerminalLine{{
				ID: uid("tl"), Time: clockTime(), Kind: "info",
				Text: fmt.Sprintf("Dispatching to %s (%s) via %s…", tgt.DeviceName, tgt.WorkingDir, tgt.CliRuntime),
			}},
			X: baseX + 34 + float64(idx%2)*388, Y: baseY + 68 + float64(idx/2)*276, Width: 364, Height: 248, ZIndex: 12,
		}
		spawned = append(spawned, pod)
	}

	// Resolve inter-task DAG dependencies (dependsOn) so downstream tasks wait queued until upstream siblings complete.
	var siblingDepEdges []domain.CanvasEdge
	hasEdge := make(map[string]bool)
	for i, tp := range taskPlans {
		if len(tp.DependsOn) == 0 {
			continue
		}
		var depNames []string
		for _, rawDep := range tp.DependsOn {
			want := strings.ToLower(strings.TrimSpace(rawDep))
			if want == "" {
				continue
			}
			for j := range spawned {
				if j == i {
					continue
				}
				if strings.ToLower(spawned[j].Persona) == want ||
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

	// Guard against all-queued cycle: ensure at least one pod is runnable immediately.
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

	count := len(spawned)
	frameW := 436.0
	if count > 1 {
		frameW = 824.0
	}
	frameH := 356.0
	if count > 2 {
		frameH = 632.0
	}
	frameTitle := "Workstream: " + title
	if len(frameTitle) > 38 {
		frameTitle = frameTitle[:38]
	}
	goalEst := 0
	if plan != nil && plan.EstimatedSeconds > 0 {
		goalEst = plan.EstimatedSeconds
	} else {
		var maxRunning, maxQueued int
		for _, p := range spawned {
			if p.Status == "queued" {
				if p.EstimatedSeconds > maxQueued {
					maxQueued = p.EstimatedSeconds
				}
			} else if p.EstimatedSeconds > maxRunning {
				maxRunning = p.EstimatedSeconds
			}
		}
		goalEst = maxRunning + maxQueued
	}
	goalNode := domain.CanvasNode{
		ID: goalID, Type: "goal", Title: title, Prompt: rawText, Status: "orchestrating",
		EstimatedSeconds: goalEst,
		SpawnedTaskIDs: spawnedIDs, TargetBranch: "workstream/" + slugify(title, 26),
		X: 96, Y: goalY, Width: 356, Height: 245, ZIndex: 12,
	}
	frameNode := domain.CanvasNode{
		ID: frameID, Type: "frame", Title: frameTitle, PhaseLabel: fmt.Sprintf("%02d", frameCount+1),
		Tone: "blue", CreatedBy: "orchestrator", X: baseX, Y: baseY, Width: frameW, Height: frameH, ZIndex: 1,
	}
	board.Nodes = append(board.Nodes, goalNode, frameNode)
	board.Nodes = append(board.Nodes, spawned...)
	for _, pod := range spawned {
		board.Edges = append(board.Edges, domain.CanvasEdge{ID: uid("edge"), SourceID: goalID, TargetID: pod.ID, Kind: "dependency", Label: pod.RoleLabel})
	}
	board.Edges = append(board.Edges, siblingDepEdges...)
	for _, n := range board.Nodes {
		if n.Type == "memory" && len(spawned) > 0 {
			board.Edges = append(board.Edges, domain.CanvasEdge{ID: uid("edge"), SourceID: n.ID, TargetID: spawned[0].ID, Kind: "context"})
			break
		}
	}

	opMsg.Category = "goal"
	opMsg.GoalID = goalID
	opMsg.GoalTitle = title
	LinkAttachmentsToGoal(&board, opts.AttachmentIDs, goalID, opMsg.ID)
	replyMsg.Category = "goal"
	replyMsg.GoalID = goalID
	replyMsg.GoalTitle = title
	actions := []domain.ChatActionRef{{Label: "Goal Card", NodeID: goalID}}
	var dispatchTrace []string
	for _, pod := range spawned {
		actions = append(actions, domain.ChatActionRef{Label: pod.Persona + " Pod", NodeID: pod.ID})
		state := pod.Status
		if pod.WaitingOn != "" {
			state = pod.WaitingOn
		}
		line := fmt.Sprintf("Pod %s (%s) · %s · %s/%s · %s · est ~%dm",
			pod.Persona, pod.RoleLabel, pod.Title, pod.CliRuntime, pod.EffortLevel, state, max(1, (pod.EstimatedSeconds+30)/60))
		if len(pod.OwnedPaths) > 0 {
			line += " · owns: " + strings.Join(pod.OwnedPaths, ", ")
		}
		dispatchTrace = append(dispatchTrace, line)
	}
	replyMsg.Actions = actions
	replyMsg.ThinkingSteps = dispatchTrace
	appendAIMessages(&board, opMsg, replyMsg, opts)
	board.Activities = append([]domain.ActivityItem{{
		ID: uid("act"), Actor: "Orchestrator", Action: fmt.Sprintf("dispatched %q", title),
		Detail: fmt.Sprintf("%d pod(s) (%d running, %d queued) on %s", len(spawned), len(readyPods), len(spawned)-len(readyPods), firstTarget.DeviceName), NodeID: goalID, Timestamp: "Just now", Kind: "handoff",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return Result{
		Board:       board,
		FocusNodeID: goalID,
		SpawnedPods: readyPods,
		ToastTitle:  "Goal dispatched",
		ToastDetail: fmt.Sprintf("%d pod(s) running on %s", len(readyPods), firstTarget.DeviceName),
		ToastTone:   "success",
	}
}

func applyAIDispatchTask(
	board domain.Board,
	opMsg, replyMsg domain.ChatMessage,
	rawText string,
	plan *AITaskPlan,
	team *domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	opts Options,
) Result {
	tp := AITaskPlan{Title: "Focused Task", Prompt: rawText}
	if plan != nil {
		tp = *plan
	}
	if team == nil || len(team.Members) == 0 {
		replyMsg.Text = "No team members configured yet. Create a team and add a member in Studio → Teams first."
		replyMsg.IntentTag = "Team"
		appendAIMessages(&board, opMsg, replyMsg, opts)
		return Result{Board: board, ToastTitle: "No team members", ToastDetail: "Add a member in Studio → Teams", ToastTone: "warning"}
	}
	chosen := resolveMemberForTask(tp.MemberName, tp.Prompt, team, skills)
	tgt := resolveTargetForTask(board, chosen, devices, tp, rawText)
	if tgt.DeviceID == "" {
		replyMsg.Text = "No online device with a shared folder is available. Run `teefd share <path>` on your machine first."
		replyMsg.IntentTag = "Workspace"
		appendAIMessages(&board, opMsg, replyMsg, opts)
		return Result{Board: board, ToastTitle: "No shared device folder", ToastDetail: "Run teefd share <path>", ToastTone: "warning"}
	}

	taskTitle := strings.TrimSpace(tp.Title)
	if taskTitle == "" {
		taskTitle = "Focused Task"
	}
	taskPrompt := strings.TrimSpace(tp.Prompt)
	if taskPrompt == "" {
		taskPrompt = rawText
	}
	taskPrompt = FormatPromptWithMentions(taskPrompt, ExtractDevicePathMentions(rawText, devices))

	var steps []domain.AgentStep
	for _, st := range tp.Steps {
		if s := strings.TrimSpace(st); s != "" {
			steps = append(steps, domain.AgentStep{ID: uid("st"), Label: s, Done: false})
		}
	}
	if len(steps) == 0 {
		steps = []domain.AgentStep{
			{ID: uid("st"), Label: "Dispatch to " + tgt.DeviceName, Done: false},
			{ID: uid("st"), Label: "Execute: " + taskTitle, Done: false},
			{ID: uid("st"), Label: "Verify & complete output", Done: false},
		}
	}

	eff := chosen.EffortLevel
	if eff == "" {
		eff = "high"
	}
	podEst := tp.EstimatedSeconds
	if podEst <= 0 {
		podEst = defaultEstimatedSeconds(eff)
	}
	var ownedPaths []string
	for _, op := range tp.OwnedPaths {
		if p := strings.TrimSpace(op); p != "" {
			ownedPaths = append(ownedPaths, p)
		}
	}
	agentID := uid("agent")
	pod := domain.CanvasNode{
		ID: agentID, Type: "agent", MemberID: chosen.ID, PersonaID: chosen.PersonaID, PersonaName: findPersonaName(personas, chosen.PersonaID),
		Persona: chosen.Name, RoleLabel: chosen.Role, Monogram: chosen.Monogram, AccentHex: chosen.AccentHex, AvatarURL: chosen.AvatarURL,
		CliRuntime: tgt.CliRuntime, Model: chosen.Model, EffortLevel: eff,
		DeviceID: tgt.DeviceID, DeviceName: tgt.DeviceName, WorkingDir: tgt.WorkingDir, EquippedSkillIDs: append([]string{}, chosen.SkillIDs...),
		Title: taskTitle, Summary: taskPrompt, OwnedPaths: ownedPaths, Status: "running", EstimatedSeconds: podEst, Steps: steps,
		Logs: []string{fmt.Sprintf("Dispatched to %s · %s (%s)", tgt.DeviceName, tgt.CliRuntime, eff), "Working dir: " + tgt.WorkingDir},
		TerminalLines: []domain.TerminalLine{{
			ID: uid("tl"), Time: clockTime(), Kind: "info",
			Text: fmt.Sprintf("Dispatching to %s (%s) via %s…", tgt.DeviceName, tgt.WorkingDir, tgt.CliRuntime),
		}},
		X: 564, Y: 140, Width: 372, Height: 248, ZIndex: 14,
	}
	board.Nodes = append(board.Nodes, pod)
	for _, n := range board.Nodes {
		if n.Type == "goal" {
			board.Edges = append(board.Edges, domain.CanvasEdge{ID: uid("edge"), SourceID: n.ID, TargetID: agentID, Kind: "dependency", Label: "Added"})
			break
		}
	}
	replyMsg.Actions = []domain.ChatActionRef{{Label: pod.Persona + " Pod", NodeID: agentID}}
	taskTrace := fmt.Sprintf("Pod %s (%s) · %s · %s/%s on %s (%s) · est ~%dm",
		pod.Persona, pod.RoleLabel, pod.Title, pod.CliRuntime, pod.EffortLevel, tgt.DeviceName, tgt.WorkingDir, max(1, (pod.EstimatedSeconds+30)/60))
	if len(pod.OwnedPaths) > 0 {
		taskTrace += " · owns: " + strings.Join(pod.OwnedPaths, ", ")
	}
	replyMsg.ThinkingSteps = []string{taskTrace}
	appendAIMessages(&board, opMsg, replyMsg, opts)
	board.Activities = append([]domain.ActivityItem{{
		ID: uid("act"), Actor: "Orchestrator", Action: "assigned task to " + pod.Persona,
		Detail: fmt.Sprintf("%s · %s", taskTitle, tgt.CliRuntime), NodeID: agentID, Timestamp: "Just now", Kind: "steer",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return Result{Board: board, FocusNodeID: agentID, SpawnedPods: []domain.CanvasNode{pod}, ToastTitle: "Task dispatched", ToastDetail: pod.Persona + " · " + taskTitle, ToastTone: "success"}
}

func applyAISteerPods(
	board domain.Board,
	opMsg, replyMsg domain.ChatMessage,
	directive string,
	targetMembers []string,
	devices []domain.ClientDevice,
	opts Options,
) Result {
	fullDirective := FormatPromptWithMentions(directive, ExtractDevicePathMentions(directive, devices))
	targetSet := make(map[string]bool, len(targetMembers))
	for _, t := range targetMembers {
		targetSet[strings.ToLower(strings.TrimSpace(t))] = true
	}

	shortDir := directive
	if len(shortDir) > 48 {
		shortDir = shortDir[:46] + "…"
	}
	var steered []domain.CanvasNode
	for i := range board.Nodes {
		if board.Nodes[i].Type != "agent" {
			continue
		}
		match := false
		if len(targetSet) > 0 {
			match = targetSet[strings.ToLower(board.Nodes[i].Persona)]
		} else {
			match = board.Nodes[i].Status == "running" || board.Nodes[i].Status == "revising" || board.Nodes[i].Status == "stuck"
		}
		if match {
			if board.Nodes[i].Status != "needs_you" {
				board.Nodes[i].Status = "revising"
			}
			board.Nodes[i].WaitingOn = ""
			board.Nodes[i].ErrorMessage = ""
			board.Nodes[i].Steps = append(board.Nodes[i].Steps, domain.AgentStep{ID: uid("st"), Label: "Apply steering: " + shortDir, Done: false})
			board.Nodes[i].Logs = append(board.Nodes[i].Logs, "Orchestrator steered: "+shortDir)
			board.Nodes[i].TerminalLines = append(board.Nodes[i].TerminalLines, domain.TerminalLine{
				ID: uid("tl"), Time: clockTime(), Kind: "warn", Text: fmt.Sprintf("Mid-flight directive: %q", shortDir),
			})
			steered = append(steered, board.Nodes[i])
		}
	}

	entry := domain.MemoryEntry{
		ID: uid("mem"), Category: "Decision", Text: "Mid-flight steering: " + directive,
		Source: "Orchestrator", UpdatedAt: "Just now",
	}
	memID := ""
	for i := range board.Nodes {
		if board.Nodes[i].Type == "memory" {
			memID = board.Nodes[i].ID
			board.Nodes[i].Entries = append([]domain.MemoryEntry{entry}, board.Nodes[i].Entries...)
			break
		}
	}
	if memID == "" && len(steered) > 0 {
		memID = uid("memory")
		board.Nodes = append(board.Nodes, domain.CanvasNode{
			ID: memID, Type: "memory", Title: "Shared Team Memory",
			X: 96, Y: 410, Width: 356, Height: 250, ZIndex: 10, Entries: []domain.MemoryEntry{entry},
		})
	}
	for i, a := range steered {
		if i < 2 {
			replyMsg.Actions = append(replyMsg.Actions, domain.ChatActionRef{Label: "Steered: " + a.Persona, NodeID: a.ID})
		}
	}
	appendAIMessages(&board, opMsg, replyMsg, opts)
	board.UpdatedAt = "Just now"
	focusID := memID
	if len(steered) > 0 {
		focusID = steered[0].ID
	}
	return Result{Board: board, FocusNodeID: focusID, SteeredPods: steered, SteerText: fullDirective}
}

func applyAIAddMember(
	board domain.Board,
	opMsg, replyMsg domain.ChatMessage,
	plan *AIAddMemberPlan,
	activeTeam *domain.AgentTeam,
	teams []domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	opts Options,
) Result {
	if activeTeam == nil {
		replyMsg.Text = "No team is active on this workspace yet. Create a team in Studio → Teams first, then I can add members to it."
		replyMsg.IntentTag = "Team"
		appendAIMessages(&board, opMsg, replyMsg, opts)
		return Result{Board: board, ToastTitle: "Create a team first", ToastDetail: "Open Studio → Teams", ToastTone: "warning"}
	}
	p := AIAddMemberPlan{Name: "Taylor", Role: "Specialist Engineer", EffortLevel: "high"}
	if plan != nil {
		if strings.TrimSpace(plan.Name) != "" {
			p.Name = strings.TrimSpace(plan.Name)
		}
		if strings.TrimSpace(plan.Role) != "" {
			p.Role = strings.TrimSpace(plan.Role)
		}
		p.PersonaName = strings.TrimSpace(plan.PersonaName)
		p.CliRuntime = strings.TrimSpace(plan.CliRuntime)
		p.Model = strings.TrimSpace(plan.Model)
		if strings.TrimSpace(plan.EffortLevel) != "" {
			p.EffortLevel = strings.TrimSpace(plan.EffortLevel)
		}
	}
	if p.CliRuntime == "" {
		for _, d := range devices {
			if d.Status != "offline" && len(d.InstalledClis) > 0 {
				p.CliRuntime = d.InstalledClis[0]
				break
			}
		}
		if p.CliRuntime == "" {
			p.CliRuntime = "Claude Code"
		}
	}

	var matchedPersona *domain.PersonaProfile
	wantP := strings.ToLower(p.PersonaName)
	wantRole := strings.ToLower(p.Role)
	for i := range personas {
		pn := strings.ToLower(personas[i].Name)
		if (wantP != "" && (pn == wantP || strings.Contains(pn, wantP))) || strings.Contains(wantRole, pn) {
			matchedPersona = &personas[i]
			break
		}
	}
	var fallbackSkills []string
	personaID := ""
	if matchedPersona != nil {
		personaID = matchedPersona.ID
		fallbackSkills = matchedPersona.RecommendedSkillIDs
	}
	matchedSk := matchSkills(p.Role+" "+p.PersonaName, skills, fallbackSkills)
	skIDs := make([]string, 0, len(matchedSk))
	for _, sk := range matchedSk {
		skIDs = append(skIDs, sk.ID)
	}

	palette := []string{"#E05A47", "#2563EB", "#0D9488", "#7C3AED", "#16A34A", "#D97706"}
	monogram := strings.ToUpper(p.Name)
	if len(monogram) > 2 {
		monogram = monogram[:2]
	}
	newMember := domain.TeamMember{
		ID:          uid("mem"),
		Name:        p.Name,
		Role:        p.Role,
		Monogram:    monogram,
		AccentHex:   palette[(len(activeTeam.Members)+1)%len(palette)],
		AvatarURL:   avatar.RingsDataURI(p.Name),
		PersonaID:   personaID,
		SkillIDs:    skIDs,
		CliRuntime:  p.CliRuntime,
		Model:       p.Model,
		EffortLevel: p.EffortLevel,
		Autonomy:    "ask_risky",
	}
	updatedTeams := make([]domain.AgentTeam, len(teams))
	copy(updatedTeams, teams)
	for i := range updatedTeams {
		if updatedTeams[i].ID == activeTeam.ID {
			updatedTeams[i].Members = append(updatedTeams[i].Members, newMember)
		}
	}
	appendAIMessages(&board, opMsg, replyMsg, opts)
	board.Activities = append([]domain.ActivityItem{{
		ID: uid("act"), Actor: "Orchestrator", Action: fmt.Sprintf("added %s (%s) to team", newMember.Name, newMember.Role),
		Detail: fmt.Sprintf("%s · %s effort", newMember.CliRuntime, newMember.EffortLevel), Timestamp: "Just now", Kind: "system",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return Result{
		Board: board, UpdatedTeams: updatedTeams,
		ToastTitle: newMember.Name + " joined " + activeTeam.Name, ToastDetail: newMember.CliRuntime + " · " + newMember.EffortLevel + " effort", ToastTone: "success",
	}
}
