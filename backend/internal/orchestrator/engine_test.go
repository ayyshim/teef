package orchestrator

import (
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/store"
)

func TestThreadedInquiryDoesNotMutatePods(t *testing.T) {
	board := store.DefaultBoards()[0]
	teams := store.DefaultTeams()
	personas := store.DefaultPersonas()
	skills := store.DefaultSkills()
	devices := store.DefaultDevices()

	beforeNodes := len(board.Nodes)
	beforeInbox := len(board.InboxItems)

	res := ProcessMessage(board, "What is Clara working on right now?", teams, personas, skills, devices, Options{})
	if len(res.Board.Nodes) != beforeNodes || len(res.Board.InboxItems) != beforeInbox {
		t.Fatalf("inquiry mutated board state: nodes %d->%d, inbox %d->%d", beforeNodes, len(res.Board.Nodes), beforeInbox, len(res.Board.InboxItems))
	}
	if len(res.SpawnedPods) != 0 || len(res.DisbandPods) != 0 || len(res.SteeredPods) != 0 {
		t.Fatalf("inquiry unexpectedly triggered execution mutation")
	}
	last := res.Board.ChatMessages[len(res.Board.ChatMessages)-1]
	if last.IntentTag != "Inquiry" || last.ParentMessageID == "" {
		t.Fatalf("expected threaded Inquiry reply, got tag=%q parent=%q", last.IntentTag, last.ParentMessageID)
	}
}

func TestCloseAndReopenGoalPreservesOperatorFrames(t *testing.T) {
	board := store.DefaultBoards()[0]
	// Add an Operator-owned frame that must survive CloseGoal
	board.Nodes = append(board.Nodes, domain.CanvasNode{
		ID: "op-frame-1", Type: "frame", Title: "My Notes", PhaseLabel: "99",
		CreatedBy: "operator", X: 1600, Y: 60, Width: 300, Height: 300, ZIndex: 1,
	})

	closedBoard, arch := CloseGoal(board, "goal-law-1", "Moot Court Legal Squad")
	if arch == nil {
		t.Fatal("expected archived goal record")
	}
	if len(arch.Frames) != 3 {
		t.Fatalf("expected 3 orchestrator frames archived, got %d", len(arch.Frames))
	}

	foundOpFrame := false
	for _, n := range closedBoard.Nodes {
		if n.ID == "op-frame-1" {
			foundOpFrame = true
		}
		if n.ID == "goal-law-1" || n.ID == "agent-clara" || n.ID == "f-law-1" {
			t.Fatalf("expected %s removed from live canvas", n.ID)
		}
	}
	if !foundOpFrame {
		t.Fatal("operator-created frame was removed during CloseGoal")
	}

	reopened := ReopenArchivedGoal(closedBoard, arch.ID)
	restoredGoal, restoredFrame := false, false
	for _, n := range reopened.Nodes {
		if n.ID == "goal-law-1" {
			restoredGoal = true
		}
		if n.ID == "f-law-1" {
			restoredFrame = true
		}
	}
	if !restoredGoal || !restoredFrame {
		t.Fatalf("expected reopened goal and orchestrator frame restored (goal=%v frame=%v)", restoredGoal, restoredFrame)
	}
}

func TestDisbandTaskMidFlight(t *testing.T) {
	board := store.DefaultBoards()[0]
	teams := store.DefaultTeams()
	personas := store.DefaultPersonas()
	skills := store.DefaultSkills()
	devices := store.DefaultDevices()

	res := ProcessMessage(board, "Disband Clara's task mid-flight", teams, personas, skills, devices, Options{})
	if len(res.DisbandPods) != 1 || res.DisbandPods[0].ID != "agent-clara" {
		t.Fatalf("expected agent-clara in DisbandPods, got %+v", res.DisbandPods)
	}
	for _, n := range res.Board.Nodes {
		if n.ID == "agent-clara" {
			t.Fatal("expected agent-clara removed from board after disband")
		}
	}
}

func TestRealModeDoesNotFabricateFakeDiffOrMisrouteAddEngineer(t *testing.T) {
	board := store.CreateBlankBoard("Main Workspace", "team-1")
	board.MountedDirectories = []domain.MountedDirectory{{DeviceID: "dev-1", DirectoryID: "dir-1"}}
	teams := []domain.AgentTeam{{
		ID:     "team-1",
		Name:   "Core",
		Domain: "Engineering",
		Members: []domain.TeamMember{{
			ID: "mem-1", Name: "Ada", Role: "Go Backend Engineer", Monogram: "AD", AccentHex: "#E05A47",
			CliRuntime: "Antigravity CLI", Model: "gemini-2.5-pro", EffortLevel: "high", Autonomy: "ask_risky",
		}},
	}}
	devices := []domain.ClientDevice{{
		ID: "dev-1", Name: "MacBook", Status: "online", InstalledClis: []string{"Antigravity CLI"},
		Directories: []domain.DeviceDirectory{{ID: "dir-1", Path: "/tmp/repo", RepoName: "repo"}},
	}}

	// 1. "Add a senior Go backend engineer" adds a team member instead of creating a fake goal/handler.go diff
	resAdd := ProcessMessage(board, "Add a senior Go backend engineer named Max", teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{SimMode: false})
	if resAdd.UpdatedTeams == nil || len(resAdd.UpdatedTeams[0].Members) != 2 {
		t.Fatalf("expected member added to team, got UpdatedTeams=%+v", resAdd.UpdatedTeams)
	}
	if len(resAdd.Board.Nodes) != 0 {
		t.Fatalf("expected 0 nodes created when adding a member, got %d", len(resAdd.Board.Nodes))
	}

	// 2. Casual greeting on an empty workspace NEVER creates goals or spawns agents
	resHi := ProcessMessage(board, "hi", teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{SimMode: false})
	if len(resHi.SpawnedPods) != 0 || len(resHi.Board.Nodes) != 0 {
		t.Fatalf("expected casual greeting not to spawn pods or nodes, got pods=%d nodes=%d", len(resHi.SpawnedPods), len(resHi.Board.Nodes))
	}

	// 3. Explicit goal dispatch creates a persisted plan in 'plan' state (0 pods started until approved)
	resGoal := ProcessMessage(board, "New goal: Implement health check endpoint", teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{SimMode: false})
	if len(resGoal.SpawnedPods) != 0 {
		t.Fatalf("expected 0 pods started before plan approval, got %d", len(resGoal.SpawnedPods))
	}
	var plannedGoal *domain.CanvasNode
	for i := range resGoal.Board.Nodes {
		if resGoal.Board.Nodes[i].Type == "goal" {
			plannedGoal = &resGoal.Board.Nodes[i]
		}
		if resGoal.Board.Nodes[i].Type == "diff" {
			t.Fatalf("unexpected fabricated diff node %q in non-sim mode", resGoal.Board.Nodes[i].FilePath)
		}
	}
	if plannedGoal == nil || plannedGoal.Status != "plan" || plannedGoal.Plan == nil || len(plannedGoal.Plan.Tasks) != 1 {
		t.Fatalf("expected persisted plan with 1 task in 'plan' state, got %+v", plannedGoal)
	}
	// Approving the plan spawns 1 real pod matching 1 team member with the real prompt
	resApproved, err := ApproveGoalPlan(resGoal.Board, plannedGoal.ID, nil, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, false)
	if err != nil {
		t.Fatalf("ApproveGoalPlan: %v", err)
	}
	if len(resApproved.SpawnedPods) != 1 {
		t.Fatalf("expected 1 real pod after plan approval, got %d", len(resApproved.SpawnedPods))
	}
	if resApproved.SpawnedPods[0].Summary != "New goal: Implement health check endpoint" {
		t.Fatalf("expected real prompt in pod Summary, got %q", resApproved.SpawnedPods[0].Summary)
	}
}

func TestDevicePathMentionRoutingAndPrompt(t *testing.T) {
	board := store.CreateBlankBoard("Main Workspace", "team-1")
	teams := []domain.AgentTeam{{
		ID:     "team-1",
		Name:   "Core",
		Domain: "Engineering",
		Members: []domain.TeamMember{{
			ID: "mem-1", Name: "Ada", Role: "Go Backend Engineer", Monogram: "AD", AccentHex: "#E05A47",
			CliRuntime: "Claude Code", Model: "sonnet", EffortLevel: "high", Autonomy: "ask_risky",
		}},
	}}
	devices := []domain.ClientDevice{
		{
			ID: "dev-other", Name: "linux-box", Status: "online", InstalledClis: []string{"Claude Code"},
			Directories: []domain.DeviceDirectory{{ID: "dir-0", Path: "/srv/other", RepoName: "other"}},
		},
		{
			ID: "dev-mac", Name: "ashimmac.local", Hostname: "ashimmac.local", Status: "online",
			InstalledClis: []string{"Claude Code"},
			Directories:   []domain.DeviceDirectory{{ID: "dir-1", Path: "/Users/odin/Workspace/own/teef", RepoName: "teef"}},
		},
	}

	msg := "New goal: Review @ashimmac.local>/Users/odin/Workspace/own/teef/backend/internal/api/server.go for auth bugs."
	mentions := ExtractDevicePathMentions(msg, devices)
	if len(mentions) != 1 {
		t.Fatalf("expected 1 mention, got %+v", mentions)
	}
	if mentions[0].Device == nil || mentions[0].Device.ID != "dev-mac" {
		t.Fatalf("expected dev-mac, got %+v", mentions[0].Device)
	}
	if mentions[0].Path != "/Users/odin/Workspace/own/teef/backend/internal/api/server.go" {
		t.Fatalf("unexpected cleaned path: %q", mentions[0].Path)
	}
	if mentions[0].WorkingDir != "/Users/odin/Workspace/own/teef" {
		t.Fatalf("unexpected workingDir: %q", mentions[0].WorkingDir)
	}

	res := ProcessMessage(board, msg, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{SimMode: false})
	if len(res.SpawnedPods) != 0 {
		t.Fatalf("expected 0 pods started before plan approval, got %d", len(res.SpawnedPods))
	}
	var goalID string
	for _, n := range res.Board.Nodes {
		if n.Type == "goal" {
			goalID = n.ID
		}
	}
	approved, err := ApproveGoalPlan(res.Board, goalID, nil, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, false)
	if err != nil {
		t.Fatalf("ApproveGoalPlan: %v", err)
	}
	if len(approved.SpawnedPods) != 1 {
		t.Fatalf("expected 1 spawned pod after approval, got %d", len(approved.SpawnedPods))
	}
	pod := approved.SpawnedPods[0]
	if pod.DeviceID != "dev-mac" || pod.WorkingDir != "/Users/odin/Workspace/own/teef" {
		t.Fatalf("expected pod routed to mentioned device/root, got device=%q dir=%q", pod.DeviceID, pod.WorkingDir)
	}
	if !strings.Contains(pod.Summary, "/Users/odin/Workspace/own/teef/backend/internal/api/server.go") {
		t.Fatalf("expected pod prompt to include referenced file path, got %q", pod.Summary)
	}
}
