package scheduler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/ws"
	"github.com/gorilla/websocket"
)

func dialTestDevice(t *testing.T, hub *ws.Hub, devID string) *websocket.Conn {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.ServeDeviceWS(w, r, devID)
	}))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial device: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	deadline := time.Now().Add(2 * time.Second)
	for !hub.IsDeviceConnected(devID) {
		if time.Now().After(deadline) {
			t.Fatal("device never registered")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return conn
}

// A job whose pod left the board (goal closed while it ran) must be cancelled on the
// device, once, instead of running on unseen against the shared worktree.
func TestOrphanedJobIsCancelledOnce(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{Boards: []domain.Board{{
		ID: "ws-1", Name: "Main",
		Nodes: []domain.CanvasNode{{ID: "pod-live", Type: "agent", Status: "running"}},
	}}})
	hub := ws.NewHub()
	sc := New(st, hub, false)
	conn := dialTestDevice(t, hub, "dev-1")

	line, _ := json.Marshal(protocol.TerminalLinePayload{Line: domain.TerminalLine{ID: "tl-1", Kind: "out", Text: "editing chromium.go"}})
	orphan := protocol.DeviceFrame{Type: protocol.FrameTerminalLine, JobID: "job-pod-gone", WorkspaceID: "ws-1", NodeID: "pod-gone", Payload: line}
	live := protocol.DeviceFrame{Type: protocol.FrameTerminalLine, JobID: "job-pod-live", WorkspaceID: "ws-1", NodeID: "pod-live", Payload: line}

	sc.HandleDeviceFrame("dev-1", orphan)
	sc.HandleDeviceFrame("dev-1", orphan) // teefd echoes the cancel as a line; no second cancel
	sc.HandleDeviceFrame("dev-1", live)

	cancels := map[string]int{}
	_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	for {
		var f protocol.DeviceFrame
		if err := conn.ReadJSON(&f); err != nil {
			break
		}
		if f.Type == protocol.FrameCancelExecution {
			cancels[f.JobID]++
		}
	}
	if cancels["job-pod-gone"] != 1 {
		t.Fatalf("orphaned job cancels = %d, want 1", cancels["job-pod-gone"])
	}
	if cancels["job-pod-live"] != 0 {
		t.Fatal("live pod's job was cancelled")
	}
}
