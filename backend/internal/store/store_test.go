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
	if len(snap.Boards) != 1 {
		t.Fatalf("expected 1 blank workspace when sim=false, got %d", len(snap.Boards))
	}
	if snap.Boards[0].SimulationRunning {
		t.Fatalf("expected SimulationRunning=false when sim=false")
	}
	for _, team := range snap.Teams {
		for _, m := range team.Members {
			if m.PreferredDeviceID != "" {
				t.Fatalf("expected cleared PreferredDeviceID on %s when sim=false, got %q", m.Name, m.PreferredDeviceID)
			}
		}
	}
}
