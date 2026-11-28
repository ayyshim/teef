package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func TestQAShortIDsBackfilledOnLoadAndStableAcrossBoots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	legacy := persistedState{Snapshot: domain.WorkspaceSnapshot{
		Boards: []domain.Board{{
			ID:           "W1",
			Name:         "Legacy",
			Nodes:        []domain.CanvasNode{{ID: "g1", Type: "goal"}, {ID: "t1", Type: "agent"}},
			InboxItems:   []domain.InboxItem{{ID: "i1", Status: "open"}},
			ChatMessages: []domain.ChatMessage{{ID: "c1", Sender: "Operator", Text: "hi"}},
		}},
	}}
	raw, _ := json.Marshal(legacy)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	st1, err := New(context.Background(), NewFilePersistence(path), false)
	if err != nil {
		t.Fatal(err)
	}
	b1, ok := st1.GetBoard("W1")
	if !ok {
		t.Fatal("legacy board not loaded")
	}
	ids1 := []string{b1.ShortID, b1.Nodes[0].ShortID, b1.Nodes[1].ShortID, b1.InboxItems[0].ShortID, b1.ChatMessages[0].ShortID}
	for i, id := range ids1 {
		if id == "" {
			t.Fatalf("entity %d not backfilled on load", i)
		}
	}
	st1.Close()

	st2, err := New(context.Background(), NewFilePersistence(path), false)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	b2, _ := st2.GetBoard("W1")
	ids2 := []string{b2.ShortID, b2.Nodes[0].ShortID, b2.Nodes[1].ShortID, b2.InboxItems[0].ShortID, b2.ChatMessages[0].ShortID}
	for i := range ids1 {
		if ids1[i] != ids2[i] {
			t.Fatalf("short ID %d changed across boots: %q -> %q", i, ids1[i], ids2[i])
		}
	}
}

func TestQAShortIDsAssignedAfterMutations(t *testing.T) {
	st, err := New(context.Background(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	wsID := st.Snapshot().Boards[0].ID

	b, err := st.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes, domain.CanvasNode{ID: "new-task", Type: "agent"})
		b.InboxItems = append(b.InboxItems, domain.InboxItem{ID: "new-inbox"})
		b.ChatMessages = append(b.ChatMessages, domain.ChatMessage{ID: "new-msg"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if b.Nodes[len(b.Nodes)-1].ShortID == "" || b.InboxItems[len(b.InboxItems)-1].ShortID == "" || b.ChatMessages[len(b.ChatMessages)-1].ShortID == "" {
		t.Fatalf("MutateBoard did not assign short IDs to new entities")
	}

	_ = st.Mutate(func(s *domain.WorkspaceSnapshot) error {
		s.Boards = append(s.Boards, domain.Board{ID: "added-ws", Nodes: []domain.CanvasNode{{ID: "x", Type: "goal"}}})
		return nil
	})
	added, _ := st.GetBoard("added-ws")
	if added.ShortID == "" || added.Nodes[0].ShortID == "" {
		t.Fatalf("Mutate did not backfill new workspace: %+v", added)
	}
}
