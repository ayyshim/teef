package scheduler

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func TestPendingQuestion(t *testing.T) {
	cases := []struct{ summary, want string }{
		{"All done, tests pass.", ""},
		{"QUESTION: Another session edits frontend/. Stop or take over?", "Another session edits frontend/. Stop or take over?"},
		{"## Summary\nBuilt the API.\n\n**QUESTION:** Push to main?\nI did not push.", "Push to main?\nI did not push."},
		{"- clarification needed: which port?", "which port?"},
		{"The question: is open in prose, not a line start.", ""},
	}
	for _, c := range cases {
		if got := pendingQuestion(c.summary); got != c.want {
			t.Errorf("pendingQuestion(%q) = %q, want %q", c.summary, got, c.want)
		}
	}
	if got := questionTitle("Push to main?\nI did not push."); got != "Push to main?" {
		t.Errorf("questionTitle = %q", got)
	}
	long := strings.Repeat("é", 1000)
	if got := pendingQuestion("QUESTION: " + long); !strings.HasSuffix(got, "…") || !json.Valid([]byte(`"`+got+`"`)) {
		t.Errorf("long question not cut on a rune boundary: %q", got[len(got)-8:])
	}
}

// A pod whose run ends on a question waits in the Inbox instead of completing, so its
// dependents stay queued; its session, summary and usage are kept.
func TestRunEndingOnAQuestionOpensAnInboxGate(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{
		Boards: []domain.Board{{
			ID: "ws-1", Name: "Main",
			Nodes: []domain.CanvasNode{
				{ID: "goal-1", Type: "goal", Title: "Ship", Status: "orchestrating", SpawnedTaskIDs: []string{"pod-1", "pod-2"}},
				{ID: "pod-1", Type: "agent", Persona: "Ada", Title: "UI", Status: "running"},
				{ID: "pod-2", Type: "agent", Persona: "Maya", Title: "QA", Status: "queued", WaitingOn: "Waiting on Ada (running)"},
			},
			Edges: []domain.CanvasEdge{
				{ID: "e1", SourceID: "goal-1", TargetID: "pod-1", Kind: "dependency"},
				{ID: "e2", SourceID: "goal-1", TargetID: "pod-2", Kind: "dependency"},
				{ID: "e3", SourceID: "pod-1", TargetID: "pod-2", Kind: "dependency"},
			},
		}},
	})
	sc := New(st, ws.NewHub(), false)
	raw, _ := json.Marshal(protocol.JobStatusPayload{
		SessionID:     "sess-ada",
		ResultSummary: "I stopped before wiring the UI.\n\nQUESTION: Another session edits frontend/ in this worktree. Should I stand down or reconcile?",
		Usage:         &domain.PodUsage{Runs: 1, Turns: 9, CostUSD: 0.4},
	})
	sc.HandleDeviceFrame("dev-1", protocol.DeviceFrame{Type: protocol.FrameJobCompleted, WorkspaceID: "ws-1", NodeID: "pod-1", Payload: raw})

	board, _ := st.GetBoard("ws-1")
	var pod1, pod2 domain.CanvasNode
	for _, n := range board.Nodes {
		switch n.ID {
		case "pod-1":
			pod1 = n
		case "pod-2":
			pod2 = n
		}
	}
	if pod1.Status != "needs_you" || pod1.SessionID != "sess-ada" || pod1.Usage == nil || pod1.Usage.Turns != 9 || !strings.Contains(pod1.ResultSummary, "stopped before wiring") {
		t.Fatalf("pod-1 = %+v", pod1)
	}
	if pod2.Status != "queued" {
		t.Fatalf("dependent pod started while the question is open: %q", pod2.Status)
	}
	if len(board.InboxItems) != 1 {
		t.Fatalf("inbox = %+v", board.InboxItems)
	}
	item := board.InboxItems[0]
	if item.Kind != "question" || item.NodeID != "pod-1" || item.AgentName != "Ada" || item.Status != "open" || pod1.PendingGateID != item.ID {
		t.Fatalf("inbox item = %+v (pod gate %q)", item, pod1.PendingGateID)
	}
	if item.Title != "Another session edits frontend/ in this worktree. Should I stand down or reconcile?" || !strings.HasPrefix(item.Detail, "Another session") {
		t.Fatalf("inbox title/detail = %q / %q", item.Title, item.Detail)
	}
}
