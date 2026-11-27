package orchestrator

import (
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
