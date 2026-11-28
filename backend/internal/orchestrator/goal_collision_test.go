package orchestrator

import (
	"errors"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/store"
)

func collisionFixtures() ([]domain.AgentTeam, []domain.ClientDevice) {
	teams := []domain.AgentTeam{{
		ID: "team-1", Name: "Core",
		Members: []domain.TeamMember{{
			ID: "mem-1", Name: "David", Role: "Go Engineer", CliRuntime: "Claude Code", Model: "opus", EffortLevel: "high",
		}},
	}}
	devices := []domain.ClientDevice{{
		ID: "dev-1", Name: "ashimmac.local", Status: "online", InstalledClis: []string{"Claude Code"},
		Directories: []domain.DeviceDirectory{{ID: "dir-1", Path: "/Users/odin/repo", RepoName: "repo"}},
	}}
	return teams, devices
}

func dispatchDecision(title string) AIDecision {
	return AIDecision{
		Action: "dispatch_goal",
		Goal: &AIGoalPlan{
			Title: title,
			Tasks: []AITaskPlan{{MemberName: "David", Title: "Backend", Prompt: "Build the browser manager", WorkingDir: "/Users/odin/repo"}},
		},
	}
}

func goalNodes(b domain.Board) []domain.CanvasNode {
	var out []domain.CanvasNode
	for _, n := range b.Nodes {
		if n.Type == "goal" {
			out = append(out, n)
		}
	}
	return out
}

// A refinement of a plan that is still awaiting approval must revise that goal, not add
// a second goal that would later run against the same branch in parallel.
func TestDispatchGoalRevisesPendingPlanInsteadOfAddingGoal(t *testing.T) {
	teams, devices := collisionFixtures()
	board := store.CreateBlankBoard("Main", "team-1")

	first := ApplyAIDecision(board, "build the native browser", dispatchDecision("Native Browser (operator takeover)"), teams, nil, nil, devices, Options{})
	goals := goalNodes(first.Board)
	if len(goals) != 1 {
		t.Fatalf("expected 1 goal after first dispatch, got %d", len(goals))
	}
	goalID := goals[0].ID

	byTarget := ApplyAIDecision(first.Board, "handoff is not only for auth walls", func() AIDecision {
		d := dispatchDecision("Native Browser (human handoff)")
		d.TargetID = goalID
		return d
	}(), teams, nil, nil, devices, Options{})
	goals = goalNodes(byTarget.Board)
	if len(goals) != 1 || goals[0].ID != goalID {
		t.Fatalf("expected the pending goal to be revised in place, got %+v", goals)
	}
	if goals[0].Title != "Native Browser (human handoff)" || goals[0].Status != "plan" {
		t.Fatalf("revised goal = %q status %q", goals[0].Title, goals[0].Status)
	}
	open := 0
	for _, it := range byTarget.Board.InboxItems {
		if it.NodeID == goalID && it.Kind == "plan_approval" && it.Status == "open" {
			open++
		}
	}
	if open != 1 {
		t.Fatalf("expected exactly 1 open plan approval, got %d", open)
	}

	// Replying inside the pending goal's thread revises it even without a targetId.
	inThread := ApplyAIDecision(byTarget.Board, "also cover captchas", dispatchDecision("Native Browser v3"), teams, nil, nil, devices, Options{GoalID: goalID})
	if goals = goalNodes(inThread.Board); len(goals) != 1 || goals[0].Title != "Native Browser v3" {
		t.Fatalf("expected in-thread refinement to revise the goal, got %+v", goals)
	}

	// An unrelated dispatch with no reference still creates its own goal.
	other := ApplyAIDecision(inThread.Board, "build release tooling", dispatchDecision("Release tooling"), teams, nil, nil, devices, Options{})
	if goals = goalNodes(other.Board); len(goals) != 2 {
		t.Fatalf("expected a separate goal for unrelated work, got %d", len(goals))
	}
}

func TestApproveGoalPlanRefusesSecondGoalOnBusyWorkstream(t *testing.T) {
	teams, devices := collisionFixtures()
	plan := &domain.GoalPlan{Tasks: []domain.PlannedTask{{
		ID: "pt-1", Title: "Backend", Prompt: "build", OwnerName: "David", OwnerMemberID: "mem-1",
		DeviceID: "dev-1", DeviceName: "ashimmac.local", WorkingDir: "/Users/odin/repo", CliRuntime: "Claude Code",
	}}}
	board := store.CreateBlankBoard("Main", "team-1")
	board.Nodes = append(board.Nodes,
		domain.CanvasNode{ID: "goal-a", Type: "goal", Title: "Native browser A", Status: "orchestrating", TargetBranch: "workstream/native-browser", SpawnedTaskIDs: []string{"pod-a"}},
		domain.CanvasNode{ID: "pod-a", Type: "agent", Status: "running"},
		domain.CanvasNode{ID: "goal-b", Type: "goal", Title: "Native browser B", Status: "plan", TargetBranch: "workstream/native-browser", Plan: plan},
	)

	if _, err := ApproveGoalPlan(board, "goal-b", nil, teams, nil, nil, devices, false); !errors.Is(err, ErrWorkstreamBusy) {
		t.Fatalf("expected ErrWorkstreamBusy while goal A has live pods, got %v", err)
	}

	board.Nodes[len(board.Nodes)-2].Status = "done"
	res, err := ApproveGoalPlan(board, "goal-b", nil, teams, nil, nil, devices, false)
	if err != nil {
		t.Fatalf("approve after goal A finished: %v", err)
	}
	for _, n := range res.Board.Nodes {
		if n.ID == "goal-b" && n.Status != "orchestrating" {
			t.Fatalf("goal B status = %q, want orchestrating", n.Status)
		}
	}
}
