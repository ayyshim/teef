package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

// Deleting a workspace must stop pods still running in it, and the last workspace stays.
func TestDeleteWorkspaceCancelsLivePodsAndKeepsLastWorkspace(t *testing.T) {
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	h := NewServer(Config{PublicURL: "http://localhost:8080", AttachmentsDir: t.TempDir()}, st, hub, scheduler.New(st, hub, false)).Handler()
	wsA := createWorkspace(t, h, "Doomed")
	createWorkspace(t, h, "Keeper")

	const devID = "dev-del"
	if _, err := st.MutateBoard(wsA, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes,
			domain.CanvasNode{ID: "pod-live", Type: "agent", Status: "running", DeviceID: devID, Width: 300, Height: 100},
			domain.CanvasNode{ID: "pod-done", Type: "agent", Status: "done", DeviceID: devID, Width: 300, Height: 100},
		)
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	conn := dialDevice(t, hub, devID)

	if rr := doReq(h, http.MethodDelete, "/api/workspaces/"+wsA, nil); rr.Code != http.StatusOK {
		t.Fatalf("delete = %d: %s", rr.Code, rr.Body.String())
	}
	if _, ok := st.GetBoard(wsA); ok {
		t.Fatal("workspace still exists after delete")
	}

	cancels := map[string]int{}
	_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	for {
		var f protocol.DeviceFrame
		if err := conn.ReadJSON(&f); err != nil {
			break
		}
		if f.Type == protocol.FrameCancelExecution {
			cancels[f.NodeID]++
		}
	}
	if cancels["pod-live"] != 1 || cancels["pod-done"] != 0 {
		t.Fatalf("cancels = %v, want only pod-live once", cancels)
	}

	// Delete down to one workspace; the last one is refused.
	rr := doReq(h, http.MethodGet, "/api/workspaces", nil)
	var boards []domain.Board
	if err := json.Unmarshal(rr.Body.Bytes(), &boards); err != nil {
		t.Fatalf("list workspaces: %v (%s)", err, rr.Body.String())
	}
	for i, b := range boards {
		want := http.StatusOK
		if i == len(boards)-1 {
			want = http.StatusBadRequest
		}
		if rr := doReq(h, http.MethodDelete, "/api/workspaces/"+b.ID, nil); rr.Code != want {
			t.Fatalf("delete %d of %d = %d, want %d: %s", i+1, len(boards), rr.Code, want, rr.Body.String())
		}
	}
}
