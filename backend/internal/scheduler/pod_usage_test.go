package scheduler

import (
	"encoding/json"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/ws"
)

// Each finished run's reported usage adds up on the pod, failed runs included.
func TestPodUsageAddsUpAcrossRuns(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{
		Boards: []domain.Board{{
			ID: "ws-1", Name: "Main",
			Nodes: []domain.CanvasNode{{ID: "pod-1", Type: "agent", Persona: "Ada", Title: "Audit", Status: "running"}},
		}},
	})
	sc := New(st, ws.NewHub(), false)
	send := func(typ string, p protocol.JobStatusPayload) {
		raw, _ := json.Marshal(p)
		sc.HandleDeviceFrame("dev-1", protocol.DeviceFrame{Type: typ, WorkspaceID: "ws-1", NodeID: "pod-1", Payload: raw})
	}

	send(protocol.FrameJobCompleted, protocol.JobStatusPayload{ResultSummary: "done", Usage: &domain.PodUsage{
		Runs: 1, Turns: 12, CostUSD: 0.5, InputTokens: 10, OutputTokens: 4000, CacheReadTokens: 300000, CacheWriteTokens: 40000,
	}})
	send(protocol.FrameJobFailed, protocol.JobStatusPayload{Error: "boom", Usage: &domain.PodUsage{
		Runs: 1, Turns: 3, CostUSD: 0.25, OutputTokens: 1000, CacheReadTokens: 90000, CacheWriteTokens: 5000,
	}})
	send(protocol.FrameJobCompleted, protocol.JobStatusPayload{ResultSummary: "no usage reported"})

	board, _ := st.GetBoard("ws-1")
	u := board.Nodes[0].Usage
	want := domain.PodUsage{Runs: 2, Turns: 15, CostUSD: 0.75, InputTokens: 10, OutputTokens: 5000, CacheReadTokens: 390000, CacheWriteTokens: 45000}
	if u == nil || *u != want {
		t.Fatalf("pod usage = %+v, want %+v", u, want)
	}
}
