package orchestrator

import (
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/store"
)

func twoGoalBoard() domain.Board {
	b := store.CreateBlankBoard("Main", "team-1")
	b.Nodes = append(b.Nodes,
		domain.CanvasNode{ID: "goal-teams", ShortID: "tm01", Type: "goal", Title: "Teams scoping", Status: "orchestrating", SpawnedTaskIDs: []string{"pod-t"}},
		domain.CanvasNode{ID: "pod-t", Type: "agent", Status: "running", Persona: "David", Title: "Backend"},
		domain.CanvasNode{ID: "goal-browser", ShortID: "br01", Type: "goal", Title: "Native browser", Status: "orchestrating"},
	)
	return b
}

func lastText(b domain.Board) string {
	if len(b.ChatMessages) == 0 {
		return ""
	}
	return b.ChatMessages[len(b.ChatMessages)-1].Text
}

// A message sent outside any goal thread used to be filed under the first goal on the
// board, so replies to it (and plans proposed in it) landed in an unrelated goal.
func TestMessageWithoutGoalIsNotFiledUnderFirstGoal(t *testing.T) {
	res := ApplyAIDecision(twoGoalBoard(), "how should we approach the Chromium work?",
		AIDecision{Action: "chat", IntentTag: "Plan", Reply: "Here is a plan."}, nil, nil, nil, nil, Options{})
	for _, m := range res.Board.ChatMessages {
		if m.GoalID != "" {
			t.Fatalf("message %q filed under goal %s", m.Text, m.GoalID)
		}
	}

	inThread := ApplyAIDecision(twoGoalBoard(), "status?", AIDecision{Action: "chat", Reply: "On track."}, nil, nil, nil, nil, Options{GoalID: "goal-browser"})
	for _, m := range inThread.Board.ChatMessages {
		if m.GoalID != "goal-browser" {
			t.Fatalf("in-thread message %q filed under %q, want goal-browser", m.Text, m.GoalID)
		}
	}
}

func TestAICloseGoalNeverGuessesTheGoal(t *testing.T) {
	cases := []struct {
		name     string
		targetID string
		opts     Options
		want     string // archived goal id, "" = nothing closed
	}{
		{"no target, no thread, two goals", "", Options{}, ""},
		{"no target, in thread", "", Options{GoalID: "goal-browser"}, "goal-browser"},
		{"context tag form", "@g:br01 / goal-browser", Options{}, "goal-browser"},
		{"short id", "tm01", Options{}, "goal-teams"},
		{"unknown target does not fall back to thread goal", "goal-missing", Options{GoalID: "goal-teams"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := ApplyAIDecision(twoGoalBoard(), "close the goal, approve", AIDecision{Action: "close_goal", TargetID: tc.targetID, Reply: "Closed."}, nil, nil, nil, nil, tc.opts)
			got := ""
			if res.ArchivedGoal != nil {
				got = res.ArchivedGoal.Goal.ID
			}
			if got != tc.want {
				t.Fatalf("archived %q, want %q", got, tc.want)
			}
			if tc.want == "" && !strings.Contains(lastText(res.Board), "isn't clear which goal") {
				t.Fatalf("expected a which-goal question, got %q", lastText(res.Board))
			}
		})
	}
}

func TestRuleEngineDisbandNeedsAClearGoal(t *testing.T) {
	res := ProcessMessage(twoGoalBoard(), "disband the goal", nil, nil, nil, nil, Options{})
	if len(res.DisbandPods) != 0 || len(goalNodes(res.Board)) != 2 {
		t.Fatalf("ambiguous disband removed work: pods=%d goals=%d", len(res.DisbandPods), len(goalNodes(res.Board)))
	}
	if !strings.Contains(lastText(res.Board), "isn't clear which goal") {
		t.Fatalf("expected a which-goal question, got %q", lastText(res.Board))
	}

	res = ProcessMessage(twoGoalBoard(), "disband the goal @g:tm01", nil, nil, nil, nil, Options{GoalID: "goal-browser"})
	goals := goalNodes(res.Board)
	if len(goals) != 1 || goals[0].ID != "goal-browser" {
		t.Fatalf("expected only the mentioned goal disbanded, remaining %+v", goals)
	}
	if len(res.DisbandPods) != 1 || res.DisbandPods[0].ID != "pod-t" {
		t.Fatalf("expected pod-t cancelled, got %+v", res.DisbandPods)
	}
}
