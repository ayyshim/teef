package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func seedPlanGate(t *testing.T, st *store.Store, wsID string) {
	t.Helper()
	_, err := st.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes, domain.CanvasNode{
			ID: "goal-p", Type: "goal", Title: "Native browser", Status: "plan", Width: 300, Height: 100,
			Plan: &domain.GoalPlan{Tasks: []domain.PlannedTask{{ID: "pt-1", Title: "Backend", Prompt: "build", OwnerName: "David"}}},
		})
		b.InboxItems = append(b.InboxItems, domain.InboxItem{
			ID: "inbox-p", NodeID: "goal-p", AgentName: "Orchestrator", Kind: "plan_approval",
			Title: "Approve plan: Native browser", Options: []string{"Approve & start pods", "Reject plan"}, Status: "open",
		})
		return nil
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func goalStatus(t *testing.T, st *store.Store, wsID, goalID string) (string, bool) {
	t.Helper()
	b, ok := st.GetBoard(wsID)
	if !ok {
		t.Fatal("board not found")
	}
	for _, n := range b.Nodes {
		if n.ID == goalID {
			return n.Status, true
		}
	}
	return "", false
}

// The inbox sends every option label as action "answer". "Reject plan" must hold the
// plan; it used to fall through to approval and start the pods.
func TestInboxRejectPlanOptionHoldsPlan(t *testing.T) {
	st, h, wsID := newAttachmentServer(t)
	seedPlanGate(t, st, wsID)

	rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/inbox/inbox-p/resolve", map[string]any{"action": "answer", "resolution": "Reject plan"})
	if rr.Code != http.StatusOK {
		t.Fatalf("resolve = %d: %s", rr.Code, rr.Body.String())
	}
	if status, _ := goalStatus(t, st, wsID, "goal-p"); status != "plan" {
		t.Fatalf("goal status = %q after Reject plan, want plan", status)
	}
}

func TestInboxApprovePlanOptionStartsPods(t *testing.T) {
	st, h, wsID := newAttachmentServer(t)
	seedPlanGate(t, st, wsID)

	rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/inbox/inbox-p/resolve", map[string]any{"action": "answer", "resolution": "Approve & start pods"})
	if rr.Code != http.StatusOK {
		t.Fatalf("resolve = %d: %s", rr.Code, rr.Body.String())
	}
	if status, _ := goalStatus(t, st, wsID, "goal-p"); status != "orchestrating" {
		t.Fatalf("goal status = %q after Approve & start pods, want orchestrating", status)
	}
}

// "Request follow-up" on a close review must keep the goal on the canvas.
func TestInboxRequestFollowUpKeepsGoalOpen(t *testing.T) {
	st, h, wsID := newAttachmentServer(t)
	_, err := st.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes,
			domain.CanvasNode{ID: "goal-c", Type: "goal", Title: "Done goal", Status: "orchestrating", SpawnedTaskIDs: []string{"pod-c"}, Width: 300, Height: 100},
			domain.CanvasNode{ID: "pod-c", Type: "agent", Title: "P", Status: "done", Width: 300, Height: 100},
		)
		b.InboxItems = append(b.InboxItems, domain.InboxItem{
			ID: "inbox-c", NodeID: "goal-c", AgentName: "Orchestrator", Kind: "close_review",
			Title: "Close goal", Options: []string{"Approve & close goal", "Request follow-up"}, Status: "open",
		})
		return nil
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/inbox/inbox-c/resolve", map[string]any{"action": "answer", "resolution": "Request follow-up"})
	if rr.Code != http.StatusOK {
		t.Fatalf("resolve = %d: %s", rr.Code, rr.Body.String())
	}
	if _, ok := goalStatus(t, st, wsID, "goal-c"); !ok {
		t.Fatal("goal was archived after Request follow-up")
	}
}

// A chat message sent outside any goal must not be filed under the first goal on the board.
func TestOrchestratorMessageWithoutGoalStaysUnfiled(t *testing.T) {
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	// Keep the detached orchestrator turn offline (no devices, no API provider).
	st.UpdateSettings(func(cur *domain.HubSettings) { cur.Orchestrator.Provider = "device_cli" })
	hub := ws.NewHub()
	h := NewServer(Config{PublicURL: "http://localhost:8080", AttachmentsDir: t.TempDir()}, st, hub, scheduler.New(st, hub, false)).Handler()
	wsID := createWorkspace(t, h, "Live WS")
	goalID, _ := seedGoalAndPod(t, st, wsID)

	post := func(body map[string]any) domain.ChatMessage {
		t.Helper()
		rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/orchestrator/messages", body)
		if rr.Code != http.StatusOK {
			t.Fatalf("message: %d %s", rr.Code, rr.Body.String())
		}
		var out struct {
			Board domain.Board `json:"board"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		for _, m := range out.Board.ChatMessages {
			if m.Sender == "operator" && m.Text == body["text"] {
				return m
			}
		}
		t.Fatalf("operator message %q missing", body["text"])
		return domain.ChatMessage{}
	}

	if m := post(map[string]any{"text": "plan the native browser work"}); m.GoalID != "" || m.Category == "goal" {
		t.Fatalf("message without goal_id filed under %q (%s)", m.GoalID, m.Category)
	}
	if m := post(map[string]any{"text": "status?", "goal_id": goalID}); m.GoalID != goalID {
		t.Fatalf("goal_id message filed under %q, want %q", m.GoalID, goalID)
	}
}
