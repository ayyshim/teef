package store

import (
	"context"
	"testing"
)

func TestStoreSeedWithoutSimStartsClean(t *testing.T) {
	st, err := New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	snap := st.Snapshot()
	if len(snap.Devices) != 0 {
		t.Fatalf("expected 0 devices when sim=false, got %d", len(snap.Devices))
	}
	if len(snap.Teams) != 0 {
		t.Fatalf("expected 0 teams when sim=false, got %d", len(snap.Teams))
	}
	if len(snap.Personas) != 0 {
		t.Fatalf("expected 0 personas when sim=false, got %d", len(snap.Personas))
	}
	if len(snap.Skills) != 0 {
		t.Fatalf("expected 0 skills when sim=false, got %d", len(snap.Skills))
	}
	if len(snap.Boards) != 1 {
		t.Fatalf("expected 1 blank workspace when sim=false, got %d", len(snap.Boards))
	}
	b := snap.Boards[0]
	if b.ActiveTeamID != "" {
		t.Fatalf("expected empty ActiveTeamID when sim=false, got %q", b.ActiveTeamID)
	}
	if b.SimulationRunning {
		t.Fatalf("expected SimulationRunning=false when sim=false")
	}
	if len(b.Nodes) != 0 || len(b.ChatMessages) != 0 {
		t.Fatalf("expected blank board with 0 nodes and 0 chat messages, got nodes=%d chats=%d", len(b.Nodes), len(b.ChatMessages))
	}
}
