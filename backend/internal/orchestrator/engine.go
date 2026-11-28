package orchestrator

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ayyshim/teef/backend/internal/avatar"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/google/uuid"
)

func uid(prefix string) string {
	return prefix + "-" + uuid.NewString()[:8]
}

func clockTime() string {
	return time.Now().Format("15:04:05")
}

func IsNodeInsideFrame(node, frame domain.CanvasNode) bool {
	if node.ID == frame.ID || node.Type == "frame" {
		return false
	}
	cx := node.X + node.Width/2
	cy := node.Y + node.Height/2
	return cx >= frame.X && cx <= frame.X+frame.Width && cy >= frame.Y && cy <= frame.Y+frame.Height
}

type Options struct {
	ReplyToMessageID      string
	GoalID                string
	SimMode               bool
	SkipAppendOperatorMsg bool
	OperatorMessageID     string
	AttachmentIDs         []string
}

// LinkAttachmentsToGoal links attachment metadata and canvas attachment nodes to a goal (and adds context edges).
func LinkAttachmentsToGoal(b *domain.Board, attIDs []string, goalID, messageID string) {
	if goalID == "" || len(attIDs) == 0 {
		return
	}
	want := make(map[string]bool, len(attIDs))
	for _, id := range attIDs {
		if s := strings.TrimSpace(id); s != "" {
			want[s] = true
		}
	}
	if len(want) == 0 {
		return
	}
	linkedAttIDs := make(map[string]bool)
	for i := range b.Attachments {
		if want[b.Attachments[i].ID] || (b.Attachments[i].ShortID != "" && want[b.Attachments[i].ShortID]) {
			if b.Attachments[i].GoalID == "" {
				b.Attachments[i].GoalID = goalID
			}
			if b.Attachments[i].MessageID == "" && messageID != "" {
				b.Attachments[i].MessageID = messageID
			}
			linkedAttIDs[b.Attachments[i].ID] = true
		}
	}
	for i := range b.Nodes {
		if b.Nodes[i].Type == "attachment" && (linkedAttIDs[b.Nodes[i].AttachmentID] || want[b.Nodes[i].ShortID]) {
			if b.Nodes[i].GoalID == "" {
				b.Nodes[i].GoalID = goalID
			}
			hasEdge := false
			for _, e := range b.Edges {
				if e.SourceID == b.Nodes[i].ID && e.TargetID == goalID {
					hasEdge = true
					break
				}
			}
			if !hasEdge {
				b.Edges = append(b.Edges, domain.CanvasEdge{
					ID: uid("edge"), SourceID: b.Nodes[i].ID, TargetID: goalID, Kind: "context", Label: "Attachment",
				})
			}
		}
	}
}

func appendChat(msgs []domain.ChatMessage, opMsg, reply domain.ChatMessage, skipOp bool) []domain.ChatMessage {
	if skipOp {
		return append(msgs, reply)
	}
	return append(msgs, opMsg, reply)
}

type Result struct {
	Board        domain.Board
	UpdatedTeams []domain.AgentTeam
	FocusNodeID  string
	SpawnedPods  []domain.CanvasNode
	SteeredPods  []domain.CanvasNode
	DisbandPods  []domain.CanvasNode
	SteerText    string
	ArchivedGoal *domain.ArchivedGoal
	ToastTitle   string
	ToastDetail  string
	ToastTone    string
}

var (
	reMutationVerb = regexp.MustCompile(`\b(create|new goal|launch goal|start a goal|add a? ?task|add (?:a |an )?(?:new |senior |staff |lead )?(?:team )?(?:member|agent|crew|engineer|developer|dev|designer|qa|tester|architect|reviewer|analyst|researcher|specialist)|hire|pivot|steer|switch team|change team|activate|set .*effort|change .*effort|switch .*to|mount|unmount|approve|pause|stop all|halt|resume|unpause|close( this| the| active)? goal|archive( this| the| active)? goal|disband|cancel( the| this| active)? (goal|task|pod)|abort( the| this| active)? (goal|task|pod)|scrap( the| this)? (goal|task)|kill( the| this)? (goal|task|pod)|terminate|drop( the| this)? (goal|task|pod)|auto-?tidy|tidy|create a? ?frame|add a? ?sticky|pin to memory|draft a new|build a new|implement a new|assign|spin up)\b`)
	reInquiryStart = regexp.MustCompile(`^(what|why|how|who|when|where|which|explain|compare|summarize|tell me|can you explain|is |are |do |does |did |list |show me|standup|status|summary|progress|report|what'?s left)\b`)
	reCloseGoal    = regexp.MustCompile(`\b(close( this| the| active)? goal|archive( this| the| active)? goal|finish and close)\b`)
	reDisband      = regexp.MustCompile(`\b(disband|abort|scrap|terminate|cancel( the| this| active)? (goal|task|pod)|kill( the| this)? (goal|task|pod)|drop( the| this)? (goal|task|pod)|remove( the| this)? (goal|task|pod))\b`)
	reTidy         = regexp.MustCompile(`\b(auto-?tidy|tidy( the)? (board|canvas|workspace|layout)|clean up layout|organize( the)? board)\b`)
	reApproveAll   = regexp.MustCompile(`\b(approve all|approve pending|approve drafts|approve diffs|approve gates|clear inbox)\b`)
	reSwitchTeam   = regexp.MustCompile(`\b(switch team|change team|use( the)? .*team|activate( the)? .*team|switch to( the)? .*squad|switch to( the)? .*crew)\b`)
	reAddMember    = regexp.MustCompile(`\b(add (?:a |an )?(?:new )?(?:team )?(?:member|agent|crew)|add (?:a |an )?[a-z0-9/+\-\s]{0,36}\b(?:engineer|developer|dev|designer|qa|tester|architect|reviewer|analyst|researcher|specialist|director|producer)\b|hire (?:a |an )?)\b`)
	reMount        = regexp.MustCompile(`\b(mount|unmount|connect folder|disconnect folder|attach folder)\b`)
	reFrame        = regexp.MustCompile(`\b(create a? ?frame|add a? ?frame|new frame|create a? ?zone)\b`)
	reSticky       = regexp.MustCompile(`\b(add a? ?sticky|create a? ?sticky|sticky note)\b`)
	rePauseResume  = regexp.MustCompile(`\b(pause|stop all|halt|resume|unpause|start all|continue)\b`)
	reNewGoal      = regexp.MustCompile(`\b(create a goal|new goal|launch goal|start a goal|build a new|draft a new|plan a new|implement a new|dispatch a? ?goal)\b`)
	reAddTask      = regexp.MustCompile(`\b(add a? ?task|assign|have \w+ (write|draft|add|test|audit|check|drill|build|research)|spin up|create a task|dispatch a? ?task)\b`)
	reSteerExplicit = regexp.MustCompile(`\b(steer|pivot|redirect|change course|switch approach|refocus|update the pods|tell (?:the )?(?:agents?|pods?))\b`)
	reNameExtract  = regexp.MustCompile(`(?i)(?:named|called)\s+([a-zA-Z0-9_-]+)`)
	reRoleExtract  = regexp.MustCompile(`(?i)(?:as|for|role)\s+(?:a\s+|an\s+)?([a-zA-Z0-9\s&-]{3,32}?)(?:\s+(?:using|with|at|on)|$)`)
	reFrameTitle   = regexp.MustCompile(`(?i)(?:called|named|titled)\s+["']?([^"'\n]+?)["']?(?:\s+and\s+|$)`)
	reSlugClean    = regexp.MustCompile(`[^a-z0-9]+`)
)

func IsNonMutatingInquiry(lower string) bool {
	if reMutationVerb.MatchString(lower) {
		return false
	}
	return strings.HasSuffix(lower, "?") || reInquiryStart.MatchString(lower)
}

func cliCommandPrefix(cli string) string {
	switch cli {
	case "Claude Code":
		return "claude"
	case "Antigravity CLI":
		return "antigravity run"
	case "Gemini CLI":
		return "gemini"
	case "Codex CLI":
		return "codex"
	case "OpenCode":
		return "opencode"
	default:
		return "teefd-runner"
	}
}

func parseEffort(lower string) string {
	switch {
	case regexp.MustCompile(`\bmax(imum)?(\s+effort)?\b`).MatchString(lower):
		return "max"
	case regexp.MustCompile(`\bhigh(\s+effort)?\b`).MatchString(lower):
		return "high"
	case regexp.MustCompile(`\b(medium|med|balanced)(\s+effort)?\b`).MatchString(lower):
		return "medium"
	case regexp.MustCompile(`\b(low|fast|quick)(\s+effort)?\b`).MatchString(lower):
		return "low"
	default:
		return ""
	}
}

func parseCLI(lower string) string {
	switch {
	case strings.Contains(lower, "claude"):
		return "Claude Code"
	case strings.Contains(lower, "antigravity"):
		return "Antigravity CLI"
	case strings.Contains(lower, "gemini"):
		return "Gemini CLI"
	case strings.Contains(lower, "codex"):
		return "Codex CLI"
	case strings.Contains(lower, "opencode"):
		return "OpenCode"
	case strings.Contains(lower, "qa runner"):
		return "QA Runner"
	default:
		return ""
	}
}

func slugify(s string, maxLen int) string {
	slug := strings.Trim(reSlugClean.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(slug) > maxLen {
		slug = slug[:maxLen]
	}
	if slug == "" {
		return "workstream"
	}
	return slug
}

func filterTeamsForBoard(teams []domain.AgentTeam, boardID string) []domain.AgentTeam {
	if boardID == "" || len(teams) == 0 {
		return teams
	}
	out := make([]domain.AgentTeam, 0, len(teams))
	for _, t := range teams {
		if t.WorkspaceID == "" || t.WorkspaceID == boardID {
			out = append(out, t)
		}
	}
	return out
}

func findTeam(teams []domain.AgentTeam, id string) *domain.AgentTeam {
	for i := range teams {
		if teams[i].ID == id {
			return &teams[i]
		}
	}
	if len(teams) > 0 {
		return &teams[0]
	}
	return nil
}

func findPersonaName(personas []domain.PersonaProfile, id string) string {
	for _, p := range personas {
		if p.ID == id {
			return p.Name
		}
	}
	return ""
}

func matchSkills(text string, skills []domain.Skill, fallbackIDs []string) []domain.Skill {
	lower := strings.ToLower(text)
	var matched []domain.Skill
	for _, s := range skills {
		if !s.Enabled {
			continue
		}
		for _, tr := range s.Triggers {
			if strings.Contains(lower, strings.ToLower(tr)) {
				matched = append(matched, s)
				break
			}
		}
	}
	if len(matched) > 0 {
		if len(matched) > 2 {
			return matched[:2]
		}
		return matched
	}
	fallbackSet := make(map[string]bool, len(fallbackIDs))
	for _, id := range fallbackIDs {
		fallbackSet[id] = true
	}
	for _, s := range skills {
		if s.Enabled && fallbackSet[s.ID] {
			matched = append(matched, s)
		}
	}
	if len(matched) > 2 {
		return matched[:2]
	}
	if len(matched) == 0 && len(skills) > 0 {
		return skills[:1]
	}
	return matched
}

func pickMember(text string, members []domain.TeamMember, skills []domain.Skill) *domain.TeamMember {
	if len(members) == 0 {
		return nil
	}
	lower := strings.ToLower(text)
	for i := range members {
		if strings.Contains(lower, strings.ToLower(members[i].Name)) {
			return &members[i]
		}
	}
	skillMap := make(map[string]domain.Skill, len(skills))
	for _, s := range skills {
		if s.Enabled {
			skillMap[s.ID] = s
		}
	}
	bestIdx, bestScore := 0, -1
	for i, m := range members {
		score := 0
		for _, rw := range strings.Fields(strings.ToLower(m.Role)) {
			if len(rw) > 2 && strings.Contains(lower, rw) {
				score += 3
			}
		}
		for _, sid := range m.SkillIDs {
			if sk, ok := skillMap[sid]; ok {
				for _, tr := range sk.Triggers {
					if strings.Contains(lower, strings.ToLower(tr)) {
						score += 2
					}
				}
			}
		}
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	return &members[bestIdx]
}

type resolvedTarget struct {
	DeviceID   string
	DeviceName string
	WorkingDir string
	CliRuntime string
}

func resolveDeviceTarget(board domain.Board, member *domain.TeamMember, devices []domain.ClientDevice, hint string) resolvedTarget {
	lowerHint := strings.ToLower(hint)
	desiredCLI := "Claude Code"
	if member != nil && member.CliRuntime != "" {
		desiredCLI = member.CliRuntime
	}

	// Explicit `@device>/path` mention takes highest routing precedence.
	for _, m := range ExtractDevicePathMentions(hint, devices) {
		if m.Device != nil && m.WorkingDir != "" {
			return resolvedTarget{m.Device.ID, m.Device.Name, m.WorkingDir, desiredCLI}
		}
	}

	type mountPair struct {
		dev domain.ClientDevice
		dir domain.DeviceDirectory
	}
	var all, online []mountPair
	for _, m := range board.MountedDirectories {
		for _, d := range devices {
			if d.ID != m.DeviceID {
				continue
			}
			for _, dir := range d.Directories {
				if dir.ID == m.DirectoryID {
					pair := mountPair{dev: d, dir: dir}
					all = append(all, pair)
					if d.Status != "offline" {
						online = append(online, pair)
					}
				}
			}
		}
	}
	pool := online
	if len(pool) == 0 {
		pool = all
	}

	for _, p := range pool {
		if strings.Contains(lowerHint, strings.ToLower(p.dev.Name)) ||
			strings.Contains(lowerHint, strings.ToLower(p.dir.RepoName)) {
			return resolvedTarget{p.dev.ID, p.dev.Name, p.dir.Path, desiredCLI}
		}
	}
	if member != nil && member.PreferredDeviceID != "" {
		for _, p := range pool {
			if p.dev.ID == member.PreferredDeviceID {
				return resolvedTarget{p.dev.ID, p.dev.Name, p.dir.Path, desiredCLI}
			}
		}
	}
	for _, p := range pool {
		for _, c := range p.dev.InstalledClis {
			if c == desiredCLI {
				return resolvedTarget{p.dev.ID, p.dev.Name, p.dir.Path, desiredCLI}
			}
		}
	}
	if len(pool) > 0 {
		return resolvedTarget{pool[0].dev.ID, pool[0].dev.Name, pool[0].dir.Path, desiredCLI}
	}
	for _, d := range devices {
		if d.Status != "offline" && len(d.Directories) > 0 {
			return resolvedTarget{d.ID, d.Name, d.Directories[0].Path, desiredCLI}
		}
	}
	return resolvedTarget{"", "Local Hub Runner", "~/workspace", desiredCLI}
}

func collectOrchestratorFramesForRemoval(board domain.Board, related map[string]bool, removingLastGoal bool) []domain.CanvasNode {
	var out []domain.CanvasNode
	for _, node := range board.Nodes {
		if node.Type != "frame" || node.CreatedBy == "operator" {
			continue
		}
		hasRelated := false
		hasOtherWork := false
		for _, c := range board.Nodes {
			if !IsNodeInsideFrame(c, node) {
				continue
			}
			if related[c.ID] {
				hasRelated = true
			} else if c.Type == "goal" || c.Type == "agent" || c.Type == "diff" {
				hasOtherWork = true
			}
		}
		if (hasRelated && !hasOtherWork) || (removingLastGoal && !hasOtherWork) {
			out = append(out, node)
		}
	}
	return out
}

func collectGoalClosure(board domain.Board, goal domain.CanvasNode) map[string]bool {
	related := map[string]bool{goal.ID: true}
	for _, id := range goal.SpawnedTaskIDs {
		related[id] = true
	}
	nodeByID := make(map[string]domain.CanvasNode, len(board.Nodes))
	for _, n := range board.Nodes {
		nodeByID[n.ID] = n
	}
	expanded := true
	for expanded {
		expanded = false
		for _, e := range board.Edges {
			if related[e.SourceID] && !related[e.TargetID] {
				if t, ok := nodeByID[e.TargetID]; ok && (t.Type == "agent" || t.Type == "diff") {
					related[t.ID] = true
					expanded = true
				}
			}
		}
	}
	return related
}

// CloseGoal snapshots a goal, its tasks, outputs, edges, Orchestrator spatial frames, activities, and messages.
func CloseGoal(board domain.Board, goalID, teamName string) (domain.Board, *domain.ArchivedGoal) {
	var goalNode *domain.CanvasNode
	remainingGoals := 0
	for i := range board.Nodes {
		if board.Nodes[i].Type == "goal" {
			if board.Nodes[i].ID == goalID {
				g := board.Nodes[i]
				goalNode = &g
			} else {
				remainingGoals++
			}
		}
	}
	if goalNode == nil {
		return board, nil
	}

	related := collectGoalClosure(board, *goalNode)
	frames := collectOrchestratorFramesForRemoval(board, related, remainingGoals == 0)
	for _, f := range frames {
		related[f.ID] = true
	}

	var tasks, outputs, remainingNodes []domain.CanvasNode
	for _, n := range board.Nodes {
		if !related[n.ID] {
			remainingNodes = append(remainingNodes, n)
			continue
		}
		if n.Type == "agent" {
			tasks = append(tasks, n)
		} else if n.Type == "diff" {
			outputs = append(outputs, n)
		}
	}

	var archivedEdges, remainingEdges []domain.CanvasEdge
	for _, e := range board.Edges {
		if related[e.SourceID] || related[e.TargetID] {
			archivedEdges = append(archivedEdges, e)
		} else {
			remainingEdges = append(remainingEdges, e)
		}
	}

	var remainingInbox []domain.InboxItem
	for _, item := range board.InboxItems {
		if !related[item.NodeID] {
			remainingInbox = append(remainingInbox, item)
		}
	}

	var archivedActs []domain.ActivityItem
	for _, a := range board.Activities {
		if a.NodeID != "" && related[a.NodeID] {
			archivedActs = append(archivedActs, a)
		}
	}
	var archivedMsgs []domain.ChatMessage
	for _, m := range board.ChatMessages {
		if m.GoalID == goalID {
			archivedMsgs = append(archivedMsgs, m)
		}
	}
	var archivedAtts, remainingAtts []domain.Attachment
	archivedAttIDs := make(map[string]bool)
	for _, a := range board.Attachments {
		if a.GoalID == goalID || (a.PodID != "" && related[a.PodID]) {
			archivedAtts = append(archivedAtts, a)
			archivedAttIDs[a.ID] = true
		} else {
			remainingAtts = append(remainingAtts, a)
		}
	}
	if len(archivedAttIDs) > 0 {
		filteredNodes := make([]domain.CanvasNode, 0, len(remainingNodes))
		removedAttNodeIDs := make(map[string]bool)
		for _, n := range remainingNodes {
			if n.Type == "attachment" && archivedAttIDs[n.AttachmentID] {
				removedAttNodeIDs[n.ID] = true
				continue
			}
			filteredNodes = append(filteredNodes, n)
		}
		remainingNodes = filteredNodes
		if len(removedAttNodeIDs) > 0 {
			filteredEdges := make([]domain.CanvasEdge, 0, len(remainingEdges))
			for _, e := range remainingEdges {
				if removedAttNodeIDs[e.SourceID] || removedAttNodeIDs[e.TargetID] {
					archivedEdges = append(archivedEdges, e)
					continue
				}
				filteredEdges = append(filteredEdges, e)
			}
			remainingEdges = filteredEdges
		}
	}

	completedGoal := *goalNode
	completedGoal.Status = "complete"
	if teamName == "" {
		teamName = "Active Team"
	}
	rec := domain.ArchivedGoal{
		ID:          uid("arch"),
		Goal:        completedGoal,
		ClosedAt:    "Just now",
		TeamName:    teamName,
		SummaryNote: fmt.Sprintf("Closed with %d tasks, %d outputs, and %d spatial frames cleared from canvas.", len(tasks), len(outputs), len(frames)),
		Tasks:       tasks,
		Outputs:     outputs,
		Attachments: archivedAtts,
		Edges:       archivedEdges,
		Frames:      frames,
		Activities:  archivedActs,
		Messages:    archivedMsgs,
	}
	if len(frames) > 0 {
		f0 := frames[0]
		rec.Frame = &f0
	}

	board.Nodes = remainingNodes
	board.Edges = remainingEdges
	board.InboxItems = remainingInbox
	board.Attachments = remainingAtts
	board.ArchivedGoals = append([]domain.ArchivedGoal{rec}, board.ArchivedGoals...)
	board.Activities = append([]domain.ActivityItem{{
		ID:        uid("act"),
		Actor:     "Orchestrator",
		Action:    fmt.Sprintf("closed & archived goal %q", goalNode.Title),
		Detail:    rec.SummaryNote,
		Timestamp: "Just now",
		Kind:      "system",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return board, &rec
}

// ReopenArchivedGoal restores an archived goal snapshot (including its frames) back onto the canvas.
func ReopenArchivedGoal(board domain.Board, archiveID string) domain.Board {
	idx := -1
	for i, a := range board.ArchivedGoals {
		if a.ID == archiveID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return board
	}
	arch := board.ArchivedGoals[idx]
	existing := make(map[string]bool, len(board.Nodes))
	for _, n := range board.Nodes {
		existing[n.ID] = true
	}

	frames := arch.Frames
	if len(frames) == 0 && arch.Frame != nil {
		frames = []domain.CanvasNode{*arch.Frame}
	}
	for _, f := range frames {
		if !existing[f.ID] {
			board.Nodes = append(board.Nodes, f)
			existing[f.ID] = true
		}
	}
	if !existing[arch.Goal.ID] {
		g := arch.Goal
		g.Status = "orchestrating"
		board.Nodes = append(board.Nodes, g)
	}
	for _, t := range arch.Tasks {
		if !existing[t.ID] {
			board.Nodes = append(board.Nodes, t)
		}
	}
	for _, o := range arch.Outputs {
		if !existing[o.ID] {
			board.Nodes = append(board.Nodes, o)
		}
	}
	existingAtts := make(map[string]bool, len(board.Attachments))
	for _, a := range board.Attachments {
		existingAtts[a.ID] = true
	}
	for _, a := range arch.Attachments {
		if !existingAtts[a.ID] {
			board.Attachments = append(board.Attachments, a)
		}
	}
	existingEdges := make(map[string]bool, len(board.Edges))
	for _, e := range board.Edges {
		existingEdges[e.ID] = true
	}
	for _, e := range arch.Edges {
		if !existingEdges[e.ID] {
			board.Edges = append(board.Edges, e)
		}
	}

	board.ArchivedGoals = append(board.ArchivedGoals[:idx], board.ArchivedGoals[idx+1:]...)
	board.Activities = append([]domain.ActivityItem{{
		ID:        uid("act"),
		Actor:     "Orchestrator",
		Action:    fmt.Sprintf("reopened goal %q onto canvas", arch.Goal.Title),
		Detail:    fmt.Sprintf("Restored %d tasks, %d outputs, and %d frames", len(arch.Tasks), len(arch.Outputs), len(frames)),
		NodeID:    arch.Goal.ID,
		Timestamp: "Just now",
		Kind:      "system",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return board
}

// DisbandGoal removes an active goal and all downstream pods/outputs/gates/emptied Orchestrator frames mid-flight.
func DisbandGoal(board domain.Board, goalID string) (domain.Board, string, []domain.CanvasNode, int, int) {
	var goalNode *domain.CanvasNode
	remainingGoals := 0
	for i := range board.Nodes {
		if board.Nodes[i].Type == "goal" {
			if board.Nodes[i].ID == goalID {
				g := board.Nodes[i]
				goalNode = &g
			} else {
				remainingGoals++
			}
		}
	}
	if goalNode == nil {
		return board, "", nil, 0, 0
	}

	related := collectGoalClosure(board, *goalNode)
	frames := collectOrchestratorFramesForRemoval(board, related, remainingGoals == 0)
	for _, f := range frames {
		related[f.ID] = true
	}

	var disbandedPods, remainingNodes []domain.CanvasNode
	removedOutputs := 0
	for _, n := range board.Nodes {
		if !related[n.ID] {
			remainingNodes = append(remainingNodes, n)
			continue
		}
		if n.Type == "agent" {
			disbandedPods = append(disbandedPods, n)
		} else if n.Type == "diff" {
			removedOutputs++
		}
	}
	var remainingEdges []domain.CanvasEdge
	for _, e := range board.Edges {
		if !related[e.SourceID] && !related[e.TargetID] {
			remainingEdges = append(remainingEdges, e)
		}
	}
	var remainingInbox []domain.InboxItem
	for _, item := range board.InboxItems {
		if !related[item.NodeID] {
			remainingInbox = append(remainingInbox, item)
		}
	}

	board.Nodes = remainingNodes
	board.Edges = remainingEdges
	board.InboxItems = remainingInbox
	board.Activities = append([]domain.ActivityItem{{
		ID:        uid("act"),
		Actor:     "Orchestrator",
		Action:    fmt.Sprintf("disbanded goal %q mid-flight", goalNode.Title),
		Detail:    fmt.Sprintf("Cancelled %d pods, %d drafts, and %d spatial frames.", len(disbandedPods), removedOutputs, len(frames)),
		Timestamp: "Just now",
		Kind:      "steer",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return board, goalNode.Title, disbandedPods, removedOutputs, len(frames)
}

// DisbandTask cancels a single agent pod mid-flight and cleans up any emptied Orchestrator frames.
func DisbandTask(board domain.Board, agentID string) (domain.Board, *domain.CanvasNode, int) {
	var target *domain.CanvasNode
	for i := range board.Nodes {
		if board.Nodes[i].ID == agentID && board.Nodes[i].Type == "agent" {
			a := board.Nodes[i]
			target = &a
			break
		}
	}
	if target == nil {
		return board, nil, 0
	}

	removeIDs := map[string]bool{agentID: true}
	frames := collectOrchestratorFramesForRemoval(board, removeIDs, false)
	for _, f := range frames {
		removeIDs[f.ID] = true
	}

	var remainingNodes []domain.CanvasNode
	for _, n := range board.Nodes {
		if removeIDs[n.ID] {
			continue
		}
		if n.Type == "goal" {
			filtered := make([]string, 0, len(n.SpawnedTaskIDs))
			for _, id := range n.SpawnedTaskIDs {
				if id != agentID {
					filtered = append(filtered, id)
				}
			}
			n.SpawnedTaskIDs = filtered
		}
		remainingNodes = append(remainingNodes, n)
	}
	var remainingEdges []domain.CanvasEdge
	for _, e := range board.Edges {
		if !removeIDs[e.SourceID] && !removeIDs[e.TargetID] {
			remainingEdges = append(remainingEdges, e)
		}
	}
	var remainingInbox []domain.InboxItem
	for _, item := range board.InboxItems {
		if !removeIDs[item.NodeID] {
			remainingInbox = append(remainingInbox, item)
		}
	}

	board.Nodes = remainingNodes
	board.Edges = remainingEdges
	board.InboxItems = remainingInbox
	board.Activities = append([]domain.ActivityItem{{
		ID:        uid("act"),
		Actor:     "Orchestrator",
		Action:    fmt.Sprintf("disbanded %s's task mid-flight", target.Persona),
		Detail:    fmt.Sprintf("Cancelled %q and unwired dependencies.", target.Title),
		Timestamp: "Just now",
		Kind:      "steer",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return board, target, len(frames)
}

func AutoTidy(board domain.Board) domain.Board {
	var frames []domain.CanvasNode
	for _, n := range board.Nodes {
		if n.Type == "frame" {
			frames = append(frames, n)
		}
	}
	sort.Slice(frames, func(i, j int) bool {
		if frames[i].X != frames[j].X {
			return frames[i].X < frames[j].X
		}
		return frames[i].Y < frames[j].Y
	})

	assigned := make(map[string]bool)
	nextByID := make(map[string]domain.CanvasNode, len(board.Nodes))
	for _, n := range board.Nodes {
		nextByID[n.ID] = n
	}

	cursorX := 60.0
	const topY, frameGap, padX, headerPad, childGap = 60.0, 60.0, 32.0, 68.0, 26.0
	maxFrameBottom := 40.0

	for _, frame := range frames {
		var children []domain.CanvasNode
		for _, n := range board.Nodes {
			if !assigned[n.ID] && IsNodeInsideFrame(n, frame) {
				children = append(children, n)
			}
		}
		sort.Slice(children, func(i, j int) bool {
			if children[i].Y != children[j].Y {
				return children[i].Y < children[j].Y
			}
			return children[i].X < children[j].X
		})

		maxW := 360.0
		for _, c := range children {
			assigned[c.ID] = true
			if c.Width > maxW {
				maxW = c.Width
			}
		}
		frameW := math.Max(410, maxW+padX*2)
		childY := topY + headerPad
		for _, c := range children {
			c.X = cursorX + padX
			c.Y = childY
			nextByID[c.ID] = c
			childY += c.Height + childGap
		}
		frameH := math.Max(460, childY-topY+14)
		frame.X = cursorX
		frame.Y = topY
		frame.Width = frameW
		frame.Height = frameH
		nextByID[frame.ID] = frame
		if frame.Y+frame.Height > maxFrameBottom {
			maxFrameBottom = frame.Y + frame.Height
		}
		cursorX += frameW + frameGap
	}

	var loose []domain.CanvasNode
	for _, n := range board.Nodes {
		if n.Type != "frame" && !assigned[n.ID] {
			loose = append(loose, n)
		}
	}
	sort.Slice(loose, func(i, j int) bool { return loose[i].X < loose[j].X })

	looseX := 60.0
	looseY := 100.0
	if len(frames) > 0 {
		looseY = maxFrameBottom + 44
	}
	for _, n := range loose {
		n.X = looseX
		n.Y = looseY
		nextByID[n.ID] = n
		looseX += n.Width + 28
	}

	for i, n := range board.Nodes {
		board.Nodes[i] = nextByID[n.ID]
	}
	board.UpdatedAt = "Just now"
	return board
}

func buildInquiryReply(board domain.Board, text string, team *domain.AgentTeam, devices []domain.ClientDevice) (string, []domain.ChatActionRef) {
	lower := strings.ToLower(text)
	var agents, diffs, memories, goals []domain.CanvasNode
	for _, n := range board.Nodes {
		switch n.Type {
		case "agent":
			agents = append(agents, n)
		case "diff":
			diffs = append(diffs, n)
		case "memory":
			memories = append(memories, n)
		case "goal":
			goals = append(goals, n)
		}
	}
	var openInbox []domain.InboxItem
	for _, item := range board.InboxItems {
		if item.Status == "open" {
			openInbox = append(openInbox, item)
		}
	}

	var actions []domain.ChatActionRef
	if ems := ExtractEntityMentions(text, board); len(ems) > 0 {
		var blocks []string
		for _, m := range ems {
			if !m.Found {
				blocks = append(blocks, fmt.Sprintf("%s: not found on this workspace.", m.Raw))
				continue
			}
			if m.NodeID != "" {
				actions = append(actions, domain.ChatActionRef{Label: m.Raw + " · " + m.Title, NodeID: m.NodeID})
			}
			blocks = append(blocks, fmt.Sprintf("%s (%s — %s):\n%s", m.Raw, m.Kind, m.Title, m.Content))
		}
		return "Referenced entities:\n\n" + strings.Join(blocks, "\n\n"), actions
	}
	if mentions := ExtractDevicePathMentions(text, devices); len(mentions) > 0 {
		var parts []string
		for _, m := range mentions {
			if m.Device == nil {
				parts = append(parts, fmt.Sprintf("%s (device %q is not paired)", m.Raw, m.DeviceHandle))
				continue
			}
			state := "online"
			if m.Device.Status == "offline" {
				state = "offline"
			}
			if m.WorkingDir != "" {
				parts = append(parts, fmt.Sprintf("%s on %s (%s, shared root %s)", m.Path, m.Device.Name, state, m.WorkingDir))
			} else {
				parts = append(parts, fmt.Sprintf("%s on %s (%s, no shared folders yet — run `teefd share <path>`)", m.Path, m.Device.Name, state))
			}
		}
		return "Resolved referenced path(s) (no active pods modified): " + strings.Join(parts, "; ") + ". Send an action command mentioning this path to dispatch an agent pod directly against it.", actions
	}
	for _, a := range agents {
		if strings.Contains(lower, strings.ToLower(a.Persona)) {
			doneSteps := 0
			for _, st := range a.Steps {
				if st.Done {
					doneSteps++
				}
			}
			lastLog := a.Summary
			if len(a.Logs) > 0 {
				lastLog = a.Logs[len(a.Logs)-1]
			}
			actions = append(actions, domain.ChatActionRef{Label: a.Persona + " Pod", NodeID: a.ID})
			return fmt.Sprintf(
				"%s (%s) is currently %s on %q (%d/%d steps complete). Runtime: %s at %s effort on %s (%s). Latest log: %q.",
				a.Persona, a.RoleLabel, strings.ReplaceAll(a.Status, "_", " "), a.Title,
				doneSteps, len(a.Steps), a.CliRuntime, strings.ToUpper(a.EffortLevel), a.DeviceName, a.WorkingDir, lastLog,
			), actions
		}
	}

	if regexp.MustCompile(`\b(memory|rule|limit|constraint|budget|curfew|guardrail|bluebook|word|policy|decision)\b`).MatchString(lower) {
		var entries []domain.MemoryEntry
		for _, m := range memories {
			entries = append(entries, m.Entries...)
		}
		if len(memories) > 0 {
			actions = append(actions, domain.ChatActionRef{Label: memories[0].Title, NodeID: memories[0].ID})
		}
		if len(entries) == 0 {
			return "No rules are pinned in Shared Memory yet. Ask me to pin any rule or constraint whenever you are ready.", actions
		}
		var lines []string
		for i, e := range entries {
			if i >= 4 {
				break
			}
			lines = append(lines, fmt.Sprintf("• [%s] %s", e.Category, e.Text))
		}
		return "Here are the active rules pinned in Shared Memory (no active work was changed):\n" + strings.Join(lines, "\n"), actions
	}

	if regexp.MustCompile(`\b(device|machine|computer|laptop|folder|mounted|cli|claude|gemini|antigravity|codex)\b`).MatchString(lower) {
		var mounted []string
		for _, m := range board.MountedDirectories {
			for _, d := range devices {
				if d.ID != m.DeviceID {
					continue
				}
				for _, dir := range d.Directories {
					if dir.ID == m.DirectoryID {
						mounted = append(mounted, fmt.Sprintf("%s (%s)", d.Name, dir.Path))
					}
				}
			}
		}
		var roster []string
		if team != nil {
			for _, m := range team.Members {
				roster = append(roster, fmt.Sprintf("%s: %s @ %s", m.Name, m.CliRuntime, strings.ToUpper(m.EffortLevel)))
			}
		}
		return fmt.Sprintf("Connected workspace folders: %s. Team CLI & effort assignments: %s.", strings.Join(mounted, ", "), strings.Join(roster, " · ")), actions
	}

	if regexp.MustCompile(`\b(output|artifact|draft|diff|brief|script|file|redline)\b`).MatchString(lower) {
		if len(diffs) > 0 {
			parts := strings.Split(diffs[0].FilePath, "/")
			actions = append(actions, domain.ChatActionRef{Label: parts[len(parts)-1], NodeID: diffs[0].ID})
		}
		var items []string
		for _, d := range diffs {
			items = append(items, fmt.Sprintf("%s (%s, by %s)", d.FilePath, d.ReviewStatus, d.AuthorAgent))
		}
		archOutputs := 0
		for _, a := range board.ArchivedGoals {
			archOutputs += len(a.Outputs)
		}
		if len(items) == 0 {
			return "There are no active output files on the canvas right now.", actions
		}
		return fmt.Sprintf("Active outputs on the board: %s. You also have %d archived output(s) preserved in Workspace History.", strings.Join(items, "; "), archOutputs), actions
	}

	if len(openInbox) > 0 {
		actions = append(actions, domain.ChatActionRef{Label: "Blocker: " + openInbox[0].AgentName, NodeID: openInbox[0].NodeID})
	}
	if len(goals) > 0 {
		actions = append(actions, domain.ChatActionRef{Label: "Active Goal", NodeID: goals[0].ID})
	}
	running, done := 0, 0
	for _, a := range agents {
		if a.Status == "running" || a.Status == "revising" {
			running++
		} else if a.Status == "done" {
			done++
		}
	}
	teamName := "Active Team"
	if team != nil {
		teamName = team.Name
	}
	nextBlocker := ""
	if len(openInbox) > 0 {
		nextBlocker = fmt.Sprintf(" Next decision needed: %q.", openInbox[0].Title)
	}
	return fmt.Sprintf("Info summary (no tasks modified): %d active goals & %d closed goals under %s. Currently %d/%d pods done, %d active, %d outputs, and %d open items in Needs You.%s",
		len(goals), len(board.ArchivedGoals), teamName, done, len(agents), running, len(diffs), len(openInbox), nextBlocker), actions
}

func buildDomainArtifact(domainName, slug, title string) (string, string, []domain.DiffLine) {
	switch domainName {
	case "Legal":
		return "briefs/" + slug + ".md", "markdown", []domain.DiffLine{
			{ID: uid("dl"), Type: "context", LineNumber: 12, Content: "## Argument: " + title},
			{ID: uid("dl"), Type: "add", LineNumber: 13, Content: "The record establishes that the challenged action exceeds statutory bounds."},
			{ID: uid("dl"), Type: "add", LineNumber: 14, Content: "Binding precedent requires heightened scrutiny under the controlling test."},
			{ID: uid("dl"), Type: "context", LineNumber: 15, Content: "Accordingly, the lower ruling should be affirmed on independent grounds."},
		}
	case "Film & Media":
		return "production/" + slug + ".fountain", "fountain", []domain.DiffLine{
			{ID: uid("dl"), Type: "context", LineNumber: 18, Content: "INT./EXT. " + strings.ToUpper(strings.ReplaceAll(slug, "-", " ")) + " - NIGHT"},
			{ID: uid("dl"), Type: "add", LineNumber: 19, Content: "CAMERA pushes slowly on 35mm anamorphic as practical light sweeps the frame."},
			{ID: uid("dl"), Type: "add", LineNumber: 20, Content: "Beat. No dialogue—only rain against glass and distant street hum."},
			{ID: uid("dl"), Type: "context", LineNumber: 21, Content: "CUT TO BLACK."},
		}
	case "Research", "Product", "General":
		return "drafts/" + slug + "-synthesis.md", "markdown", []domain.DiffLine{
			{ID: uid("dl"), Type: "context", LineNumber: 8, Content: "# Synthesis: " + title},
			{ID: uid("dl"), Type: "add", LineNumber: 9, Content: "- Primary findings cross-checked across mounted source folders."},
			{ID: uid("dl"), Type: "add", LineNumber: 10, Content: "- Open assumptions flagged for Operator sign-off before publication."},
		}
	default:
		return "internal/" + slug + "/handler.go", "go", []domain.DiffLine{
			{ID: uid("dl"), Type: "context", LineNumber: 12, Content: "func HandleRequest(ctx context.Context, req Request) (Response, error) {"},
			{ID: uid("dl"), Type: "add", LineNumber: 13, Content: "  if err := req.Validate(); err != nil { return Response{}, err }"},
			{ID: uid("dl"), Type: "add", LineNumber: 14, Content: "  res, err := repo.CommitAtomic(ctx, req)"},
			{ID: uid("dl"), Type: "context", LineNumber: 15, Content: "  return res, err"},
			{ID: uid("dl"), Type: "context", LineNumber: 16, Content: "}"},
		}
	}
}

// ProcessMessage executes the full omnipotent Orchestrator intent router.
func ProcessMessage(
	board domain.Board,
	rawText string,
	teams []domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	opts Options,
) Result {
	res := processMessageInternal(board, rawText, teams, personas, skills, devices, opts)
	if opts.SkipAppendOperatorMsg && len(res.Board.ChatMessages) >= 2 {
		// Remove the extra operator message appended right before the orchestrator reply
		n := len(res.Board.ChatMessages)
		if res.Board.ChatMessages[n-2].Sender == "operator" {
			res.Board.ChatMessages = append(res.Board.ChatMessages[:n-2], res.Board.ChatMessages[n-1])
		}
	}
	return res
}

func processMessageInternal(
	board domain.Board,
	rawText string,
	teams []domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	opts Options,
) Result {
	text := strings.TrimSpace(rawText)
	if text == "" {
		return Result{Board: board}
	}
	lower := strings.ToLower(text)
	teams = filterTeamsForBoard(teams, board.ID)
	activeTeam := findTeam(teams, board.ActiveTeamID)
	var members []domain.TeamMember
	if activeTeam != nil {
		members = activeTeam.Members
	}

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

	isThreadedInquiry := opts.ReplyToMessageID != "" || IsNonMutatingInquiry(lower)
	opCat := "standalone"
	if isThreadedInquiry {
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
		LinkAttachmentsToGoal(&board, opts.AttachmentIDs, contextGoal.ID, opMsg.ID)
	}

	// 0. THREADED NON-MUTATING INQUIRY
	if isThreadedInquiry {
		replyText, actions := buildInquiryReply(board, text, activeTeam, devices)
		parentID := opts.ReplyToMessageID
		if parentID == "" {
			parentID = opMsg.ID
		}
		reply := domain.ChatMessage{
			ID:              uid("chat"),
			Sender:          "orchestrator",
			Category:        "inquiry",
			GoalID:          opMsg.GoalID,
			GoalTitle:       opMsg.GoalTitle,
			ParentMessageID: parentID,
			IntentTag:       "Inquiry",
			Timestamp:       "Just now",
			Text:            replyText,
			Actions:         actions,
		}
		board.ChatMessages = append(board.ChatMessages, opMsg, reply)
		return Result{Board: board}
	}

	// 1. CLOSE & ARCHIVE GOAL
	if reCloseGoal.MatchString(lower) && contextGoal != nil {
		teamName := "Active Team"
		if activeTeam != nil {
			teamName = activeTeam.Name
		}
		nextBoard, arch := CloseGoal(board, contextGoal.ID, teamName)
		reply := domain.ChatMessage{
			ID:        uid("chat"),
			Sender:    "orchestrator",
			Category:  "goal",
			GoalID:    contextGoal.ID,
			GoalTitle: contextGoal.Title,
			IntentTag: "Archive",
			Timestamp: "Just now",
			Text:      fmt.Sprintf("Closed and archived %q. Cleared its pods, outputs, and Orchestrator spatial frames from the live canvas so your board stays clean—everything remains browsable in Workspace History.", contextGoal.Title),
		}
		nextBoard.ChatMessages = append(nextBoard.ChatMessages, opMsg, reply)
		return Result{Board: nextBoard, ArchivedGoal: arch, ToastTitle: "Goal closed & archived", ToastDetail: contextGoal.Title, ToastTone: "success"}
	}

	// 2. DISBAND GOAL OR TASK MID-FLIGHT
	if reDisband.MatchString(lower) {
		explicitGoal := regexp.MustCompile(`\bgoal\b`).MatchString(lower)
		var matchedPod *domain.CanvasNode
		var activePods []domain.CanvasNode
		for i := range board.Nodes {
			n := board.Nodes[i]
			if n.Type != "agent" {
				continue
			}
			activePods = append(activePods, n)
			if strings.Contains(lower, strings.ToLower(n.Persona)) || (n.RoleLabel != "" && strings.Contains(lower, strings.ToLower(n.RoleLabel))) {
				p := n
				matchedPod = &p
			}
		}
		if !explicitGoal && (matchedPod != nil || regexp.MustCompile(`\b(task|pod|agent)\b`).MatchString(lower)) {
			target := matchedPod
			if target == nil && len(activePods) > 0 {
				for i := range activePods {
					if activePods[i].Status == "running" || activePods[i].Status == "revising" || activePods[i].Status == "needs_you" {
						p := activePods[i]
						target = &p
						break
					}
				}
				if target == nil {
					p := activePods[0]
					target = &p
				}
			}
			if target != nil {
				nextBoard, removed, removedFrames := DisbandTask(board, target.ID)
				extra := ""
				if removedFrames > 0 {
					extra = fmt.Sprintf(" along with %d empty Orchestrator frame(s)", removedFrames)
				}
				reply := domain.ChatMessage{
					ID:        uid("chat"),
					Sender:    "orchestrator",
					Category:  "workspace",
					GoalID:    opMsg.GoalID,
					GoalTitle: opMsg.GoalTitle,
					IntentTag: "Disband",
					Timestamp: "Just now",
					Text:      fmt.Sprintf("Disbanded %s's task (%q) mid-flight. Terminated the active pod, cleared its pending gates, and unwired its dependencies%s.", target.Persona, target.Title, extra),
				}
				nextBoard.ChatMessages = append(nextBoard.ChatMessages, opMsg, reply)
				return Result{
					Board:       nextBoard,
					DisbandPods: []domain.CanvasNode{*removed},
					ToastTitle:  fmt.Sprintf("Disbanded %s's task", target.Persona),
					ToastDetail: target.Title,
					ToastTone:   "warning",
				}
			}
		}
		if contextGoal != nil {
			nextBoard, gTitle, disbandedPods, remOutputs, remFrames := DisbandGoal(board, contextGoal.ID)
			reply := domain.ChatMessage{
				ID:        uid("chat"),
				Sender:    "orchestrator",
				Category:  "goal",
				GoalID:    contextGoal.ID,
				GoalTitle: gTitle,
				IntentTag: "Disband",
				Timestamp: "Just now",
				Text:      fmt.Sprintf("Disbanded goal %q mid-flight. Cancelled %d pods, %d drafts, and removed %d Orchestrator spatial frames from the canvas.", gTitle, len(disbandedPods), remOutputs, remFrames),
			}
			nextBoard.ChatMessages = append(nextBoard.ChatMessages, opMsg, reply)
			return Result{
				Board:       nextBoard,
				DisbandPods: disbandedPods,
				ToastTitle:  "Goal disbanded mid-flight",
				ToastDetail: gTitle,
				ToastTone:   "warning",
			}
		}
	}

	wantsTidy := reTidy.MatchString(lower)

	// 3. APPROVE ALL PENDING
	if reApproveAll.MatchString(lower) {
		approvedDiffs, resolvedGates := 0, 0
		for i := range board.Nodes {
			if board.Nodes[i].Type == "diff" && board.Nodes[i].ReviewStatus != "approved" {
				board.Nodes[i].ReviewStatus = "approved"
				approvedDiffs++
			} else if board.Nodes[i].Type == "agent" && board.Nodes[i].Status == "needs_you" {
				board.Nodes[i].Status = "running"
				board.Nodes[i].PendingGateID = ""
				board.Nodes[i].Logs = append(board.Nodes[i].Logs, "Approved via Orchestrator chat command")
				resolvedGates++
			}
		}
		for i := range board.InboxItems {
			if board.InboxItems[i].Status == "open" {
				board.InboxItems[i].Status = "resolved"
				board.InboxItems[i].Resolution = "Approved via Orchestrator chat"
			}
		}
		if wantsTidy {
			board = AutoTidy(board)
		}
		board.Activities = append([]domain.ActivityItem{{
			ID:        uid("act"),
			Actor:     "Orchestrator",
			Action:    fmt.Sprintf("approved %d drafts & cleared %d gates", approvedDiffs, resolvedGates),
			Detail:    "Downstream queued agents unblocked.",
			Timestamp: "Just now",
			Kind:      "gate",
		}}, board.Activities...)
		reply := domain.ChatMessage{
			ID:        uid("chat"),
			Sender:    "orchestrator",
			Category:  "workspace",
			IntentTag: "Approval",
			Timestamp: "Just now",
			Text:      fmt.Sprintf("Done—approved %d pending artifacts and cleared %d open gates so downstream pods can proceed.", approvedDiffs, resolvedGates),
		}
		board.ChatMessages = append(board.ChatMessages, opMsg, reply)
		board.UpdatedAt = "Just now"
		return Result{Board: board, ToastTitle: "Workspace approvals cleared", ToastTone: "success"}
	}

	// 4. SWITCH TEAM
	if reSwitchTeam.MatchString(lower) {
		for _, t := range teams {
			if strings.Contains(lower, strings.ToLower(t.Name)) ||
				strings.Contains(lower, strings.ToLower(t.Domain)) ||
				(strings.Contains(lower, "film") && t.Domain == "Film & Media") ||
				((strings.Contains(lower, "law") || strings.Contains(lower, "legal")) && t.Domain == "Legal") ||
				((strings.Contains(lower, "eng") || strings.Contains(lower, "code")) && t.Domain == "Engineering") {
				board.ActiveTeamID = t.ID
				reply := domain.ChatMessage{
					ID:        uid("chat"),
					Sender:    "orchestrator",
					Category:  "workspace",
					IntentTag: "Team",
					Timestamp: "Just now",
					Text:      fmt.Sprintf("Switched the active workspace squad to %q (%s) with %d members ready.", t.Name, t.Domain, len(t.Members)),
				}
				board.ChatMessages = append(board.ChatMessages, opMsg, reply)
				board.UpdatedAt = "Just now"
				return Result{Board: board, ToastTitle: "Active team switched", ToastDetail: t.Name, ToastTone: "success"}
			}
		}
	}

	// 5. ADD NEW TEAM MEMBER
	if reAddMember.MatchString(lower) {
		if activeTeam == nil {
			reply := domain.ChatMessage{
				ID:        uid("chat"),
				Sender:    "orchestrator",
				Category:  "workspace",
				IntentTag: "Team",
				Timestamp: "Just now",
				Text:      "No team is active on this workspace yet. Open Studio → Teams to create a team first, then you can add members here or in Studio.",
			}
			board.ChatMessages = append(board.ChatMessages, opMsg, reply)
			return Result{Board: board, ToastTitle: "Create a team first", ToastDetail: "Open Studio → Teams", ToastTone: "warning"}
		}
		newName := "Taylor"
		if m := reNameExtract.FindStringSubmatch(text); len(m) > 1 {
			newName = strings.ToUpper(m[1][:1]) + m[1][1:]
		}
		newRole := ""
		if m := reRoleExtract.FindStringSubmatch(text); len(m) > 1 {
			newRole = strings.TrimSpace(m[1])
		}
		cli := parseCLI(lower)
		if cli == "" {
			for _, d := range devices {
				if d.Status != "offline" && len(d.InstalledClis) > 0 {
					cli = d.InstalledClis[0]
					break
				}
			}
			if cli == "" {
				cli = "Claude Code"
			}
		}
		effort := parseEffort(lower)
		if effort == "" {
			effort = "high"
		}
		var matchedPersona *domain.PersonaProfile
		bestScore := 0
		for i := range personas {
			pName := strings.ToLower(personas[i].Name)
			pArch := strings.ToLower(personas[i].Archetype)
			if strings.Contains(lower, pName) || strings.Contains(lower, pArch) {
				matchedPersona = &personas[i]
				bestScore = 100
				break
			}
			score := 0
			for _, tok := range reSlugClean.Split(pName+" "+pArch, -1) {
				if len(tok) >= 2 && strings.Contains(lower, tok) {
					score++
				}
			}
			if score > bestScore {
				bestScore = score
				matchedPersona = &personas[i]
			}
		}
		if matchedPersona == nil {
			for i := range personas {
				if personas[i].Domain == activeTeam.Domain {
					matchedPersona = &personas[i]
					break
				}
			}
		}
		if newRole == "" {
			if matchedPersona != nil {
				newRole = matchedPersona.Name
			} else {
				newRole = "Specialist Contributor"
			}
		}
		var fallbackSkills []string
		var personaID, personaName string
		if matchedPersona != nil {
			fallbackSkills = matchedPersona.RecommendedSkillIDs
			personaID = matchedPersona.ID
			personaName = matchedPersona.Name
		}
		matchedSk := matchSkills(newRole+" "+text, skills, fallbackSkills)
		skIDs := make([]string, 0, len(matchedSk))
		for _, sk := range matchedSk {
			skIDs = append(skIDs, sk.ID)
		}
		palette := []string{"#E05A47", "#2563EB", "#0D9488", "#7C3AED", "#16A34A", "#D97706"}
		monogram := strings.ToUpper(newName)
		if len(monogram) > 2 {
			monogram = monogram[:2]
		}
		newMember := domain.TeamMember{
			ID:          uid("mem"),
			Name:        newName,
			Role:        newRole,
			Monogram:    monogram,
			AccentHex:   palette[(len(members)+1)%len(palette)],
			AvatarURL:   avatar.RingsDataURI(newName),
			PersonaID:   personaID,
			SkillIDs:    skIDs,
			CliRuntime:  cli,
			EffortLevel: effort,
			Autonomy:    "ask_risky",
		}
		updatedTeams := make([]domain.AgentTeam, len(teams))
		copy(updatedTeams, teams)
		for i := range updatedTeams {
			if updatedTeams[i].ID == activeTeam.ID {
				updatedTeams[i].Members = append(updatedTeams[i].Members, newMember)
			}
		}
		reply := domain.ChatMessage{
			ID:        uid("chat"),
			Sender:    "orchestrator",
			Category:  "workspace",
			IntentTag: "Team",
			Timestamp: "Just now",
			Text:      fmt.Sprintf("Added %s (%s) to %q using %s at %s effort, equipped with the %q persona.", newMember.Name, newMember.Role, activeTeam.Name, cli, effort, personaName),
		}
		board.ChatMessages = append(board.ChatMessages, opMsg, reply)
		board.Activities = append([]domain.ActivityItem{{
			ID:        uid("act"),
			Actor:     "Orchestrator",
			Action:    fmt.Sprintf("added %s (%s) to team", newMember.Name, newMember.Role),
			Detail:    fmt.Sprintf("%s · %s effort", cli, effort),
			Timestamp: "Just now",
			Kind:      "system",
		}}, board.Activities...)
		board.UpdatedAt = "Just now"
		return Result{Board: board, UpdatedTeams: updatedTeams, ToastTitle: newMember.Name + " joined " + activeTeam.Name, ToastDetail: cli + " · " + effort + " effort", ToastTone: "success"}
	}

	// 6. CHANGE MEMBER CLI / EFFORT LEVEL
	var mentionedMember *domain.TeamMember
	for i := range members {
		if strings.Contains(lower, strings.ToLower(members[i].Name)) {
			mentionedMember = &members[i]
			break
		}
	}
	reqEffort := parseEffort(lower)
	reqCLI := parseCLI(lower)
	if mentionedMember != nil && (reqEffort != "" || reqCLI != "") && regexp.MustCompile(`\b(set|switch|change|use|upgrade|bump|effort|cli|model)\b`).MatchString(lower) {
		nextEffort := mentionedMember.EffortLevel
		if reqEffort != "" {
			nextEffort = reqEffort
		}
		nextCLI := mentionedMember.CliRuntime
		if reqCLI != "" {
			nextCLI = reqCLI
		}
		updatedTeams := make([]domain.AgentTeam, len(teams))
		copy(updatedTeams, teams)
		for i := range updatedTeams {
			if updatedTeams[i].ID == activeTeam.ID {
				mCopy := make([]domain.TeamMember, len(updatedTeams[i].Members))
				copy(mCopy, updatedTeams[i].Members)
				for j := range mCopy {
					if mCopy[j].ID == mentionedMember.ID {
						mCopy[j].EffortLevel = nextEffort
						mCopy[j].CliRuntime = nextCLI
					}
				}
				updatedTeams[i].Members = mCopy
			}
		}
		focusID := ""
		for i := range board.Nodes {
			if board.Nodes[i].Type == "agent" && (board.Nodes[i].MemberID == mentionedMember.ID || board.Nodes[i].Persona == mentionedMember.Name) {
				focusID = board.Nodes[i].ID
				board.Nodes[i].CliRuntime = nextCLI
				board.Nodes[i].EffortLevel = nextEffort
				board.Nodes[i].Logs = append(board.Nodes[i].Logs, fmt.Sprintf("Updated to %s (--effort %s)", nextCLI, nextEffort))
				board.Nodes[i].TerminalLines = append(board.Nodes[i].TerminalLines, domain.TerminalLine{
					ID: uid("tl"), Time: clockTime(), Kind: "ok",
					Text: fmt.Sprintf("Orchestrator reconfigured runtime: %s (--effort %s)", nextCLI, nextEffort),
				})
			}
		}
		reply := domain.ChatMessage{
			ID:        uid("chat"),
			Sender:    "orchestrator",
			Category:  "workspace",
			IntentTag: "Control",
			Timestamp: "Just now",
			Text:      fmt.Sprintf("Updated %s (%s) to %s at %s effort across both the team definition and live canvas pod.", mentionedMember.Name, mentionedMember.Role, nextCLI, nextEffort),
		}
		if focusID != "" {
			reply.Actions = []domain.ChatActionRef{{Label: mentionedMember.Name + " Pod", NodeID: focusID}}
		}
		board.ChatMessages = append(board.ChatMessages, opMsg, reply)
		board.UpdatedAt = "Just now"
		return Result{Board: board, UpdatedTeams: updatedTeams, FocusNodeID: focusID, ToastTitle: mentionedMember.Name + " updated", ToastDetail: nextCLI + " · " + nextEffort + " effort", ToastTone: "success"}
	}

	// 7. MOUNT / UNMOUNT FOLDER
	if reMount.MatchString(lower) {
		isUnmount := regexp.MustCompile(`\b(unmount|disconnect|remove folder)\b`).MatchString(lower)
		for _, dev := range devices {
			for _, dir := range dev.Directories {
				if strings.Contains(lower, strings.ToLower(dir.RepoName)) || strings.Contains(lower, strings.ToLower(dir.Path)) {
					var next []domain.MountedDirectory
					exists := false
					for _, m := range board.MountedDirectories {
						if m.DeviceID == dev.ID && m.DirectoryID == dir.ID {
							exists = true
							if !isUnmount {
								next = append(next, m)
							}
						} else {
							next = append(next, m)
						}
					}
					if !isUnmount && !exists {
						next = append(next, domain.MountedDirectory{DeviceID: dev.ID, DirectoryID: dir.ID})
					}
					board.MountedDirectories = next
					msg := fmt.Sprintf("Mounted %s from %s into this workspace.", dir.Path, dev.Name)
					if isUnmount {
						msg = fmt.Sprintf("Unmounted %s (%s) from this workspace.", dir.Path, dev.Name)
					}
					reply := domain.ChatMessage{ID: uid("chat"), Sender: "orchestrator", Category: "workspace", IntentTag: "Device", Timestamp: "Just now", Text: msg}
					board.ChatMessages = append(board.ChatMessages, opMsg, reply)
					board.UpdatedAt = "Just now"
					return Result{Board: board, ToastTitle: "Workspace mounts updated", ToastDetail: dev.Name + " · " + dir.RepoName, ToastTone: "success"}
				}
			}
		}
	}

	// 8. CREATE FRAME / STICKY / AUTO-TIDY
	if reFrame.MatchString(lower) {
		frameTitle := "New Workspace Zone"
		if m := reFrameTitle.FindStringSubmatch(text); len(m) > 1 {
			frameTitle = strings.TrimSpace(m[1])
		}
		maxRight := 60.0
		frameCount := 0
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
			ID: frameID, Type: "frame", Title: frameTitle, PhaseLabel: fmt.Sprintf("%02d", frameCount+1),
			Tone: "amber", CreatedBy: "orchestrator", X: maxRight + 64, Y: 60, Width: 440, Height: 520, ZIndex: 1,
		})
		if wantsTidy {
			board = AutoTidy(board)
		}
		reply := domain.ChatMessage{
			ID: uid("chat"), Sender: "orchestrator", Category: "workspace", IntentTag: "Workspace", Timestamp: "Just now",
			Text:    fmt.Sprintf("Created spatial frame %q on the canvas.", frameTitle),
			Actions: []domain.ChatActionRef{{Label: frameTitle, NodeID: frameID}},
		}
		board.ChatMessages = append(board.ChatMessages, opMsg, reply)
		board.UpdatedAt = "Just now"
		return Result{Board: board, FocusNodeID: frameID, ToastTitle: "Frame created", ToastDetail: frameTitle, ToastTone: "success"}
	}

	if reSticky.MatchString(lower) {
		stickyID := uid("sticky")
		board.Nodes = append(board.Nodes, domain.CanvasNode{
			ID: stickyID, Type: "sticky", Color: "butter", Text: text, Author: "Orchestrator",
			X: 140, Y: 720, Width: 230, Height: 132, ZIndex: 20,
		})
		reply := domain.ChatMessage{
			ID: uid("chat"), Sender: "orchestrator", Category: "standalone", IntentTag: "Workspace", Timestamp: "Just now",
			Text: fmt.Sprintf("Placed a sticky note on the canvas: %q.", text), Actions: []domain.ChatActionRef{{Label: "Sticky Note", NodeID: stickyID}},
		}
		board.ChatMessages = append(board.ChatMessages, opMsg, reply)
		return Result{Board: board, FocusNodeID: stickyID}
	}

	if wantsTidy {
		board = AutoTidy(board)
		reply := domain.ChatMessage{
			ID: uid("chat"), Sender: "orchestrator", Category: "workspace", IntentTag: "Workspace", Timestamp: "Just now",
			Text: "Auto-tidied the entire canvas—all frames, agent pods, and output cards are cleanly aligned.",
		}
		board.ChatMessages = append(board.ChatMessages, opMsg, reply)
		return Result{Board: board, ToastTitle: "Canvas tidied", ToastTone: "success"}
	}

	// 9. PAUSE / RESUME
	if rePauseResume.MatchString(lower) {
		isPause := regexp.MustCompile(`\b(pause|stop all|halt)\b`).MatchString(lower)
		for i := range board.Nodes {
			if board.Nodes[i].Type != "agent" {
				continue
			}
			if isPause && (board.Nodes[i].Status == "running" || board.Nodes[i].Status == "revising") {
				board.Nodes[i].Status = "paused"
			} else if !isPause && (board.Nodes[i].Status == "paused" || board.Nodes[i].Status == "queued") {
				board.Nodes[i].Status = "running"
			}
		}
		board.SimulationRunning = !isPause
		msg := "Resumed all active pods and re-engaged the live workspace pipeline."
		if isPause {
			msg = "Paused all active pods. No further edits or runs will execute until you tell me to resume."
		}
		reply := domain.ChatMessage{ID: uid("chat"), Sender: "orchestrator", Category: "workspace", IntentTag: "Control", Timestamp: "Just now", Text: msg}
		board.ChatMessages = append(board.ChatMessages, opMsg, reply)
		return Result{Board: board}
	}

	// 10. CREATE NEW GOAL & DECOMPOSE (only on explicit goal intent — never auto-spawn on casual chat!)
	if reNewGoal.MatchString(lower) {
		return createAndDecomposeGoal(board, opMsg, text, activeTeam, personas, skills, devices, opts.SimMode)
	}

	// 11. ADD SINGLE TASK
	if reAddTask.MatchString(lower) {
		return addSingleTask(board, opMsg, text, activeTeam, personas, skills, devices, opts.SimMode)
	}

	// 12. EXPLICIT MID-FLIGHT STEERING (only when active pods exist and user explicitly steers)
	activePodCount := 0
	for _, n := range board.Nodes {
		if n.Type == "agent" && (n.Status == "running" || n.Status == "revising" || n.Status == "needs_you") {
			activePodCount++
		}
	}
	if activePodCount > 0 && reSteerExplicit.MatchString(lower) {
		return steerMidFlight(board, opMsg, text, activeTeam, skills, devices)
	}

	// 13. SAFE CONVERSATIONAL FALLBACK (never mutates canvas or spawns agents on casual messages)
	reply := domain.ChatMessage{
		ID:        uid("chat"),
		Sender:    "orchestrator",
		Category:  "standalone",
		IntentTag: "Chat",
		Timestamp: "Just now",
		Text:      "Standing by (offline fallback — no AI backend connected). Connect a paired `teefd` device with Claude Code / Antigravity CLI or configure an AI API key in Hub Settings → Orchestrator AI for full AI reasoning, or use an explicit command like `new goal: ...` or `add a task to ...`.",
	}
	board.ChatMessages = append(board.ChatMessages, opMsg, reply)
	board.UpdatedAt = "Just now"
	return Result{Board: board}
}

func createAndDecomposeGoal(
	board domain.Board,
	opMsg domain.ChatMessage,
	text string,
	team *domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	simMode bool,
) Result {
	title := strings.TrimSpace(regexp.MustCompile(`(?i)^(please\s+)?(create a goal to|new goal:?|launch goal:?|start a goal to|draft a new|plan a new|build|implement)\s+`).ReplaceAllString(text, ""))
	if title == "" {
		title = "New Orchestrated Goal"
	}
	if len(title) > 58 {
		title = title[:56] + "…"
	}
	title = strings.ToUpper(title[:1]) + title[1:]
	slug := slugify(title, 26)

	if !simMode {
		if team == nil || len(team.Members) == 0 {
			reply := domain.ChatMessage{
				ID:        uid("chat"),
				Sender:    "orchestrator",
				Category:  "workspace",
				IntentTag: "Team",
				Timestamp: "Just now",
				Text:      "No active team with members is configured on this workspace yet. Create a team and add at least one member in Studio → Teams before dispatching work.",
			}
			board.ChatMessages = append(board.ChatMessages, opMsg, reply)
			return Result{Board: board, ToastTitle: "No team configured", ToastDetail: "Open Studio → Teams to add members", ToastTone: "warning"}
		}
		firstTarget := resolveDeviceTarget(board, &team.Members[0], devices, text)
		if firstTarget.DeviceID == "" {
			reply := domain.ChatMessage{
				ID:        uid("chat"),
				Sender:    "orchestrator",
				Category:  "workspace",
				IntentTag: "Workspace",
				Timestamp: "Just now",
				Text:      "No online device with a shared folder is available. Run `teefd share <path>` and `teefd start` on your machine, then mount the folder in Studio → Devices.",
			}
			board.ChatMessages = append(board.ChatMessages, opMsg, reply)
			return Result{Board: board, ToastTitle: "No mounted device folder", ToastDetail: "Share a folder with teefd and mount it in Studio", ToastTone: "warning"}
		}

		maxBottom := 60.0
		frameCount := 0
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

		count := len(team.Members)
		if count > 3 {
			count = 3
		}
		mentions := ExtractDevicePathMentions(text, devices)
		promptWithMentions := FormatPromptWithMentions(text, mentions)
		spawned := make([]domain.CanvasNode, 0, count)
		spawnedIDs := make([]string, 0, count)
		for idx := 0; idx < count; idx++ {
			m := team.Members[idx]
			tgt := resolveDeviceTarget(board, &m, devices, text)
			if tgt.DeviceID == "" {
				tgt = firstTarget
			}
			eff := m.EffortLevel
			if eff == "" {
				eff = "high"
			}
			podID := uid("agent")
			spawnedIDs = append(spawnedIDs, podID)
			pod := domain.CanvasNode{
				ID: podID, Type: "agent", MemberID: m.ID, PersonaID: m.PersonaID, PersonaName: findPersonaName(personas, m.PersonaID),
				Persona: m.Name, RoleLabel: m.Role, Monogram: m.Monogram, AccentHex: m.AccentHex, AvatarURL: m.AvatarURL,
				CliRuntime: tgt.CliRuntime, Model: m.Model, EffortLevel: eff,
				DeviceID: tgt.DeviceID, DeviceName: tgt.DeviceName, WorkingDir: tgt.WorkingDir, EquippedSkillIDs: append([]string{}, m.SkillIDs...),
				Title: title, Summary: promptWithMentions,
				Status: "running", ElapsedSeconds: 0, FilesTouched: 0,
				Steps: []domain.AgentStep{
					{ID: uid("st"), Label: "Dispatch to " + tgt.DeviceName, Done: false},
					{ID: uid("st"), Label: "Execute task via " + tgt.CliRuntime, Done: false},
					{ID: uid("st"), Label: "Verify & complete output", Done: false},
				},
				Logs: []string{fmt.Sprintf("Dispatched to %s (%s) via %s", tgt.DeviceName, tgt.WorkingDir, tgt.CliRuntime)},
				TerminalLines: []domain.TerminalLine{{
					ID: uid("tl"), Time: clockTime(), Kind: "info",
					Text: fmt.Sprintf("Dispatching to %s (%s) via %s…", tgt.DeviceName, tgt.WorkingDir, tgt.CliRuntime),
				}},
				X: baseX + 34 + float64(idx%2)*388, Y: baseY + 68 + float64(idx/2)*276, Width: 364, Height: 248, ZIndex: 12,
			}
			spawned = append(spawned, pod)
		}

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
		goalNode := domain.CanvasNode{
			ID: goalID, Type: "goal", Title: title, Prompt: text, Status: "orchestrating",
			SpawnedTaskIDs: spawnedIDs, TargetBranch: "workstream/" + slug,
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
		for _, n := range board.Nodes {
			if n.Type == "memory" && len(spawned) > 0 {
				board.Edges = append(board.Edges, domain.CanvasEdge{ID: uid("edge"), SourceID: n.ID, TargetID: spawned[0].ID, Kind: "context"})
				break
			}
		}

		opMsg.Category = "goal"
		opMsg.GoalID = goalID
		opMsg.GoalTitle = title
		LinkAttachmentsToGoal(&board, opMsg.AttachmentIDs, goalID, opMsg.ID)
		actions := []domain.ChatActionRef{{Label: "Goal Card", NodeID: goalID}}
		for _, pod := range spawned {
			actions = append(actions, domain.ChatActionRef{Label: pod.Persona + " Pod", NodeID: pod.ID})
		}
		reply := domain.ChatMessage{
			ID: uid("chat"), Sender: "orchestrator", Category: "goal", GoalID: goalID, GoalTitle: title, IntentTag: "Goal", Timestamp: "Just now",
			Text:    fmt.Sprintf("Dispatched %q to %d %s member(s) on %s (%s). Live output and diffs will appear as your local agent runs.", title, len(spawned), team.Name, firstTarget.DeviceName, firstTarget.WorkingDir),
			Actions: actions,
		}
		board.ChatMessages = append(board.ChatMessages, opMsg, reply)
		board.Activities = append([]domain.ActivityItem{{
			ID: uid("act"), Actor: "Orchestrator", Action: fmt.Sprintf("dispatched %q", title),
			Detail: fmt.Sprintf("%d pod(s) on %s", len(spawned), firstTarget.DeviceName), NodeID: goalID, Timestamp: "Just now", Kind: "handoff",
		}}, board.Activities...)
		board.UpdatedAt = "Just now"
		return Result{
			Board:       board,
			FocusNodeID: goalID,
			SpawnedPods: spawned,
			ToastTitle:  "Goal dispatched",
			ToastDetail: fmt.Sprintf("%d pod(s) queued on %s", len(spawned), firstTarget.DeviceName),
			ToastTone:   "success",
		}
	}

	maxBottom := 60.0
	frameCount := 0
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
	a1ID, a2ID, a3ID := uid("agent"), uid("agent"), uid("agent")
	diffID, inboxID := uid("diff"), uid("inbox")

	var members []domain.TeamMember
	domainName := "Engineering"
	needsApproval := true
	teamName := "Active Team"
	if team != nil {
		members = team.Members
		domainName = team.Domain
		needsApproval = team.AutonomyPolicy != "autonomous_diff"
		teamName = team.Name
	}
	var m1, m2, m3 *domain.TeamMember
	if len(members) > 0 {
		m1 = &members[0]
		m2 = &members[0]
		m3 = &members[len(members)-1]
	}
	if len(members) > 1 {
		m2 = &members[1]
	}
	if len(members) > 2 {
		m3 = &members[2]
	}

	t1 := resolveDeviceTarget(board, m1, devices, title)
	t2 := resolveDeviceTarget(board, m2, devices, title)
	t3 := resolveDeviceTarget(board, m3, devices, title)
	filePath, lang, lines := buildDomainArtifact(domainName, slug, title)

	baseX, baseY := 96.0+356.0+90.0, math.Max(60, goalY-68)
	goalNode := domain.CanvasNode{
		ID: goalID, Type: "goal", Title: title, Prompt: text, Status: "orchestrating",
		SpawnedTaskIDs: []string{a1ID, a2ID, a3ID}, TargetBranch: "workstream/" + slug,
		X: 96, Y: goalY, Width: 356, Height: 245, ZIndex: 12,
	}
	frameTitle := "Workstream: " + title
	if len(frameTitle) > 38 {
		frameTitle = frameTitle[:38]
	}
	frameNode := domain.CanvasNode{
		ID: frameID, Type: "frame", Title: frameTitle, PhaseLabel: fmt.Sprintf("%02d", frameCount+1),
		Tone: "blue", CreatedBy: "orchestrator", X: baseX, Y: baseY, Width: 840, Height: 635, ZIndex: 1,
	}

	makeAgent := func(id string, m *domain.TeamMember, tgt resolvedTarget, roleFallback, titleStr, status string, x, y, w, h float64, gateID string, steps []domain.AgentStep) domain.CanvasNode {
		name, role, mono, hex, avURL, model, eff, pid := "Lead Member", roleFallback, "LM", "#E05A47", "", "", "high", ""
		var skIDs []string
		if m != nil {
			name, role, mono, hex, avURL, model, eff, pid, skIDs = m.Name, m.Role, m.Monogram, m.AccentHex, m.AvatarURL, m.Model, m.EffortLevel, m.PersonaID, m.SkillIDs
		}
		return domain.CanvasNode{
			ID: id, Type: "agent", MemberID: func() string {
				if m != nil {
					return m.ID
				}
				return ""
			}(), PersonaID: pid, PersonaName: findPersonaName(personas, pid), Persona: name, RoleLabel: role,
			Monogram: mono, AccentHex: hex, AvatarURL: avURL, CliRuntime: tgt.CliRuntime, Model: model, EffortLevel: eff,
			DeviceID: tgt.DeviceID, DeviceName: tgt.DeviceName, WorkingDir: tgt.WorkingDir, EquippedSkillIDs: skIDs,
			Title: titleStr, Summary: fmt.Sprintf("%s (--effort %s) on %s in %s.", tgt.CliRuntime, eff, tgt.DeviceName, tgt.WorkingDir),
			Status: status, ElapsedSeconds: 2, FilesTouched: 1, PendingGateID: gateID, Steps: steps,
			Logs: []string{fmt.Sprintf("Routed to %s · %s", tgt.DeviceName, tgt.WorkingDir), fmt.Sprintf("%s (--effort %s)", tgt.CliRuntime, eff)},
			TerminalLines: []domain.TerminalLine{{
				ID: uid("tl"), Time: clockTime(), Kind: "cmd",
				Text: fmt.Sprintf("[%s] $ %s --effort %s --dir %s", tgt.DeviceName, cliCommandPrefix(tgt.CliRuntime), eff, tgt.WorkingDir),
			}},
			X: x, Y: y, Width: w, Height: h, ZIndex: 12,
		}
	}

	a1 := makeAgent(a1ID, m1, t1, "Lead Specialist", "Lead Execution · Primary Track", "running", baseX+34, baseY+68, 356, 248, "", []domain.AgentStep{
		{ID: uid("st"), Label: "Analyze mounted workspace files & Shared Memory", Done: true},
		{ID: uid("st"), Label: "Draft primary deliverable for " + title, Done: false},
		{ID: uid("st"), Label: "Stage revision artifact for review", Done: false},
	})
	a2Status, a2Gate := "running", ""
	if needsApproval {
		a2Status, a2Gate = "needs_you", inboxID
	}
	a2 := makeAgent(a2ID, m2, t2, "Supporting Specialist", "Structure & Decision Gate", a2Status, baseX+34, baseY+344, 356, 248, a2Gate, []domain.AgentStep{
		{ID: uid("st"), Label: "Review Shared Team Memory & guardrails", Done: true},
		{ID: uid("st"), Label: "Confirm scope & approach with Operator", Done: !needsApproval},
		{ID: uid("st"), Label: "Deliver supporting output", Done: false},
	})
	a3 := makeAgent(a3ID, m3, t3, "Quality Reviewer", "Audit & Final Verification", "queued", baseX+422, baseY+394, 384, 196, "", []domain.AgentStep{
		{ID: uid("st"), Label: "Verify accuracy, constraints & formatting", Done: false},
		{ID: uid("st"), Label: "Publish final readiness sign-off", Done: false},
	})
	diffNode := domain.CanvasNode{
		ID: diffID, Type: "diff", FilePath: filePath, Language: lang, Summary: "Initial draft revision for " + title,
		AuthorAgent: a1.Persona, DeviceName: t1.DeviceName, WorkingDir: t1.WorkingDir, SourceAgentID: a1ID, ReviewStatus: "pending",
		X: baseX + 422, Y: baseY + 68, Width: 384, Height: 300, ZIndex: 12, Lines: lines, Comments: []domain.DiffComment{},
	}

	board.Nodes = append(board.Nodes, goalNode, frameNode, a1, a2, diffNode, a3)
	board.Edges = append(board.Edges,
		domain.CanvasEdge{ID: uid("edge"), SourceID: goalID, TargetID: a1ID, Kind: "dependency", Label: "Lead"},
		domain.CanvasEdge{ID: uid("edge"), SourceID: goalID, TargetID: a2ID, Kind: "dependency", Label: "Parallel"},
		domain.CanvasEdge{ID: uid("edge"), SourceID: a1ID, TargetID: diffID, Kind: "produces", Label: "Draft"},
		domain.CanvasEdge{ID: uid("edge"), SourceID: a2ID, TargetID: a3ID, Kind: "dependency"},
		domain.CanvasEdge{ID: uid("edge"), SourceID: diffID, TargetID: a3ID, Kind: "dependency", Label: "Gate"},
	)
	for _, n := range board.Nodes {
		if n.Type == "memory" {
			board.Edges = append(board.Edges, domain.CanvasEdge{ID: uid("edge"), SourceID: n.ID, TargetID: a1ID, Kind: "context"})
			break
		}
	}
	if needsApproval {
		board.InboxItems = append([]domain.InboxItem{{
			ID: inboxID, NodeID: a2ID, AgentName: a2.Persona, Kind: "question",
			Title:  fmt.Sprintf("Confirm direction for %q", title),
			Detail: "Before locking this workstream, choose the priority emphasis. Your decision will be pinned into Shared Team Memory.",
			Options: []string{
				"Prioritize exhaustive depth & conservative verification",
				"Balanced pace with tracked redlines for quick review",
				"Fast exploratory draft first, refine in second pass",
			},
			Status: "open", CreatedAt: "Just now",
		}}, board.InboxItems...)
	}

	opMsg.Category = "goal"
	opMsg.GoalID = goalID
	opMsg.GoalTitle = title
	LinkAttachmentsToGoal(&board, opMsg.AttachmentIDs, goalID, opMsg.ID)
	reply := domain.ChatMessage{
		ID: uid("chat"), Sender: "orchestrator", Category: "goal", GoalID: goalID, GoalTitle: title, IntentTag: "Goal", Timestamp: "Just now",
		Text: fmt.Sprintf("Created goal %q and dispatched 3 wired pods from %s across your mounted folders with an initial draft artifact.", title, teamName),
		Actions: []domain.ChatActionRef{
			{Label: "Goal Card", NodeID: goalID},
			{Label: "Lead Pod", NodeID: a1ID},
			{Label: "Initial Draft", NodeID: diffID},
		},
	}
	board.ChatMessages = append(board.ChatMessages, opMsg, reply)
	board.Activities = append([]domain.ActivityItem{{
		ID: uid("act"), Actor: "Orchestrator", Action: fmt.Sprintf("decomposed %q", title),
		Detail: fmt.Sprintf("Dispatched %s, %s, and %s.", a1.Persona, a2.Persona, a3.Persona), NodeID: goalID, Timestamp: "Just now", Kind: "handoff",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return Result{Board: board, FocusNodeID: goalID, SpawnedPods: []domain.CanvasNode{a1, a2}}
}

func addSingleTask(
	board domain.Board,
	opMsg domain.ChatMessage,
	text string,
	team *domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
	simMode bool,
) Result {
	var members []domain.TeamMember
	if team != nil {
		members = team.Members
	}
	chosen := pickMember(text, members, skills)
	tgt := resolveDeviceTarget(board, chosen, devices, text)
	if !simMode {
		if chosen == nil {
			reply := domain.ChatMessage{
				ID: uid("chat"), Sender: "orchestrator", Category: "workspace", IntentTag: "Team", Timestamp: "Just now",
				Text: "No team members configured yet. Create a team and add a member in Studio → Teams first.",
			}
			board.ChatMessages = append(board.ChatMessages, opMsg, reply)
			return Result{Board: board, ToastTitle: "No team members", ToastDetail: "Add a member in Studio → Teams", ToastTone: "warning"}
		}
		if tgt.DeviceID == "" {
			reply := domain.ChatMessage{
				ID: uid("chat"), Sender: "orchestrator", Category: "workspace", IntentTag: "Workspace", Timestamp: "Just now",
				Text: "No online device with a shared folder is mounted. Run `teefd share <path>` and `teefd start`, then mount it in Studio → Devices.",
			}
			board.ChatMessages = append(board.ChatMessages, opMsg, reply)
			return Result{Board: board, ToastTitle: "No mounted device folder", ToastDetail: "Mount a shared folder in Studio → Devices", ToastTone: "warning"}
		}
	}
	effort := parseEffort(strings.ToLower(text))
	if effort == "" && chosen != nil {
		effort = chosen.EffortLevel
	}
	if effort == "" {
		effort = "high"
	}
	cli := parseCLI(strings.ToLower(text))
	if cli == "" {
		cli = tgt.CliRuntime
	}

	title := strings.TrimSpace(regexp.MustCompile(`(?i)^(please\s+)?(add a? ?task( to| for)?|create a task( to| for)?|spin up a? ?pod( to| for)?)\s*`).ReplaceAllString(text, ""))
	if title == "" {
		title = "Mid-Flight Task"
	}
	if len(title) > 52 {
		title = title[:50] + "…"
	}
	title = strings.ToUpper(title[:1]) + title[1:]

	x, y := 564.0, 140.0
	for i := range board.Nodes {
		if board.Nodes[i].Type == "frame" && board.Nodes[i].PhaseLabel == "02" {
			f := &board.Nodes[i]
			lowest := f.Y + 68
			for _, c := range board.Nodes {
				if IsNodeInsideFrame(c, *f) && c.Y+c.Height > lowest {
					lowest = c.Y + c.Height
				}
			}
			x, y = f.X+34, lowest+24
			if y+248-f.Y+28 > f.Height {
				f.Height = y + 248 - f.Y + 28
			}
			break
		}
	}

	agentID := uid("agent")
	name, role, mono, hex, avURL, model, pid, mid := "Team Agent", "Specialist", "AG", "#E05A47", "", "", "", ""
	var skIDs []string
	if chosen != nil {
		name, role, mono, hex, avURL, model, pid, mid, skIDs = chosen.Name, chosen.Role, chosen.Monogram, chosen.AccentHex, chosen.AvatarURL, chosen.Model, chosen.PersonaID, chosen.ID, chosen.SkillIDs
	}
	summary := FormatPromptWithMentions(text, ExtractDevicePathMentions(text, devices))
	elapsed := 0
	filesTouched := 0
	steps := []domain.AgentStep{
		{ID: uid("st"), Label: "Dispatch to " + tgt.DeviceName, Done: false},
		{ID: uid("st"), Label: "Execute: " + title, Done: false},
		{ID: uid("st"), Label: "Verify & complete output", Done: false},
	}
	termText := fmt.Sprintf("Dispatching to %s (%s) via %s…", tgt.DeviceName, tgt.WorkingDir, cli)
	termKind := "info"
	if simMode {
		summary = fmt.Sprintf("Dispatched to %s (%s) via %s (--effort %s).", tgt.DeviceName, tgt.WorkingDir, cli, effort)
		elapsed = 2
		filesTouched = 1
		steps[0].Done = true
		termText = fmt.Sprintf("[%s] $ %s --effort %s --dir %s", tgt.DeviceName, cliCommandPrefix(cli), effort, tgt.WorkingDir)
		termKind = "cmd"
	}
	pod := domain.CanvasNode{
		ID: agentID, Type: "agent", MemberID: mid, PersonaID: pid, PersonaName: findPersonaName(personas, pid),
		Persona: name, RoleLabel: role, Monogram: mono, AccentHex: hex, AvatarURL: avURL, CliRuntime: cli, Model: model, EffortLevel: effort,
		DeviceID: tgt.DeviceID, DeviceName: tgt.DeviceName, WorkingDir: tgt.WorkingDir, EquippedSkillIDs: skIDs,
		Title: title, Summary: summary,
		Status: "running", ElapsedSeconds: elapsed, FilesTouched: filesTouched,
		Steps: steps,
		Logs:  []string{fmt.Sprintf("Dispatched to %s · %s (%s)", tgt.DeviceName, cli, effort), "Working dir: " + tgt.WorkingDir},
		TerminalLines: []domain.TerminalLine{{
			ID: uid("tl"), Time: clockTime(), Kind: termKind,
			Text: termText,
		}},
		X: x, Y: y, Width: 372, Height: 248, ZIndex: 14,
	}
	board.Nodes = append(board.Nodes, pod)
	for _, n := range board.Nodes {
		if n.Type == "goal" {
			board.Edges = append(board.Edges, domain.CanvasEdge{ID: uid("edge"), SourceID: n.ID, TargetID: agentID, Kind: "dependency", Label: "Added"})
			break
		}
	}
	reply := domain.ChatMessage{
		ID: uid("chat"), Sender: "orchestrator", Category: opMsg.Category, GoalID: opMsg.GoalID, GoalTitle: opMsg.GoalTitle, IntentTag: "Task", Timestamp: "Just now",
		Text:    fmt.Sprintf("Assigned %q to %s (%s) running %s at %s effort on %s (%s). Dependencies wired automatically.", title, pod.Persona, pod.RoleLabel, cli, effort, tgt.DeviceName, tgt.WorkingDir),
		Actions: []domain.ChatActionRef{{Label: pod.Persona + " Pod", NodeID: agentID}},
	}
	board.ChatMessages = append(board.ChatMessages, opMsg, reply)
	board.Activities = append([]domain.ActivityItem{{
		ID: uid("act"), Actor: "Orchestrator", Action: "assigned task to " + pod.Persona,
		Detail: fmt.Sprintf("%s · %s (%s)", title, cli, effort), NodeID: agentID, Timestamp: "Just now", Kind: "steer",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return Result{Board: board, FocusNodeID: agentID, SpawnedPods: []domain.CanvasNode{pod}}
}

func steerMidFlight(board domain.Board, opMsg domain.ChatMessage, text string, team *domain.AgentTeam, skills []domain.Skill, devices []domain.ClientDevice) Result {
	lower := strings.ToLower(text)
	steerDirective := FormatPromptWithMentions(text, ExtractDevicePathMentions(text, devices))
	var members []domain.TeamMember
	if team != nil {
		members = team.Members
	}
	targetMember := pickMember(text, members, skills)

	entry := domain.MemoryEntry{
		ID: uid("mem"), Category: "Decision", Text: "Mid-flight steering: " + text,
		Source: "Orchestrator (Operator)", UpdatedAt: "Just now",
	}
	shortDir := text
	if len(shortDir) > 48 {
		shortDir = shortDir[:46] + "…"
	}

	memoryID := ""
	var steered []domain.CanvasNode
	for i := range board.Nodes {
		if board.Nodes[i].Type == "memory" {
			memoryID = board.Nodes[i].ID
			board.Nodes[i].Entries = append([]domain.MemoryEntry{entry}, board.Nodes[i].Entries...)
		} else if board.Nodes[i].Type == "agent" {
			if strings.Contains(lower, strings.ToLower(board.Nodes[i].Persona)) ||
				(targetMember != nil && board.Nodes[i].Persona == targetMember.Name) ||
				board.Nodes[i].Status == "running" {
				if board.Nodes[i].Status != "needs_you" {
					board.Nodes[i].Status = "revising"
				}
				board.Nodes[i].Steps = append(board.Nodes[i].Steps, domain.AgentStep{ID: uid("st"), Label: "Apply steering: " + shortDir, Done: false})
				board.Nodes[i].Logs = append(board.Nodes[i].Logs, "Orchestrator steered: "+shortDir)
				board.Nodes[i].TerminalLines = append(board.Nodes[i].TerminalLines, domain.TerminalLine{
					ID: uid("tl"), Time: clockTime(), Kind: "warn", Text: fmt.Sprintf("Mid-flight directive: %q", shortDir),
				})
				steered = append(steered, board.Nodes[i])
			}
		}
	}
	if memoryID == "" {
		memoryID = uid("memory")
		board.Nodes = append(board.Nodes, domain.CanvasNode{
			ID: memoryID, Type: "memory", Title: "Shared Team Memory",
			X: 96, Y: 410, Width: 356, Height: 250, ZIndex: 10, Entries: []domain.MemoryEntry{entry},
		})
	}

	var names []string
	actions := []domain.ChatActionRef{{Label: "Updated Memory", NodeID: memoryID}}
	for i, a := range steered {
		names = append(names, a.Persona)
		if i < 2 {
			actions = append(actions, domain.ChatActionRef{Label: "Steered: " + a.Persona, NodeID: a.ID})
		}
	}
	steeredDesc := "your active team"
	if len(names) > 0 {
		steeredDesc = strings.Join(names, " and ")
	}
	reply := domain.ChatMessage{
		ID: uid("chat"), Sender: "orchestrator", Category: opMsg.Category, GoalID: opMsg.GoalID, GoalTitle: opMsg.GoalTitle, IntentTag: "Steering", Timestamp: "Just now",
		Text:    fmt.Sprintf("Picked up your direction. I pinned this into Shared Team Memory and steered %s into revising mode with updated checklists.", steeredDesc),
		Actions: actions,
	}
	board.ChatMessages = append(board.ChatMessages, opMsg, reply)
	focusID := memoryID
	if len(steered) > 0 {
		focusID = steered[0].ID
	}
	board.Activities = append([]domain.ActivityItem{{
		ID: uid("act"), Actor: "Orchestrator", Action: "steered " + steeredDesc + " mid-flight",
		Detail: text, NodeID: focusID, Timestamp: "Just now", Kind: "steer",
	}}, board.Activities...)
	board.UpdatedAt = "Just now"
	return Result{Board: board, FocusNodeID: focusID, SteeredPods: steered, SteerText: steerDirective}
}
