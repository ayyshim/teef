package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
	"github.com/gorilla/websocket"
)

// A file uploaded against a running goal must reach the connected device as a STEER_POD
// frame carrying its path and extracted text, and must not leak into another workspace.
func TestMidFlightAttachmentSteersConnectedPodAndStaysScoped(t *testing.T) {
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	h := NewServer(Config{PublicURL: "http://localhost:8080", SimMode: true, AttachmentsDir: t.TempDir()}, st, hub, scheduler.New(st, hub, true)).Handler()
	wsA := createWorkspace(t, h, "Teefs")
	wsB := createWorkspace(t, h, "Portfolio")

	const devID = "dev-qa"
	if _, err := st.MutateBoard(wsA, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes,
			domain.CanvasNode{ID: "goal-mf", Type: "goal", Title: "G", SpawnedTaskIDs: []string{"pod-mf"}, Width: 300, Height: 100},
			domain.CanvasNode{ID: "pod-mf", Type: "agent", Title: "P", Status: "running", DeviceID: devID, Width: 300, Height: 100},
		)
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	devSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.ServeDeviceWS(w, r, devID)
	}))
	defer devSrv.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(devSrv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial device: %v", err)
	}
	defer conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	for !hub.IsDeviceConnected(devID) {
		if time.Now().After(deadline) {
			t.Fatal("device never registered")
		}
		time.Sleep(5 * time.Millisecond)
	}

	rr := uploadMultipart(t, h, "/api/workspaces/"+wsA+"/attachments", "notes.txt", []byte("MIDFLIGHT-MARKER use sandbox keys"), map[string]string{"goalId": "goal-mf"})
	if rr.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rr.Code, rr.Body.String())
	}
	var up struct {
		Attachment domain.Attachment `json:"attachment"`
		Node       domain.CanvasNode `json:"node"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &up); err != nil {
		t.Fatalf("decode upload: %v", err)
	}
	if up.Node.Type != "attachment" || up.Node.GoalID != "goal-mf" {
		t.Fatalf("canvas node not linked to goal: %+v", up.Node)
	}

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		var f protocol.DeviceFrame
		if err := conn.ReadJSON(&f); err != nil {
			t.Fatalf("no STEER_POD frame received: %v", err)
		}
		if f.Type != protocol.FrameSteerPod {
			continue
		}
		if f.NodeID != "pod-mf" || f.WorkspaceID != wsA {
			t.Fatalf("steer frame mis-targeted: %+v", f)
		}
		for _, want := range []string{"MIDFLIGHT-MARKER", up.Attachment.StoragePath} {
			if !strings.Contains(string(f.Payload), want) {
				t.Fatalf("steer payload missing %q: %s", want, f.Payload)
			}
		}
		break
	}

	// Cross-workspace: B cannot list or fetch A's attachment.
	if rr := doReq(h, http.MethodGet, "/api/workspaces/"+wsB+"/attachments", nil); strings.Contains(rr.Body.String(), up.Attachment.ID) {
		t.Fatalf("attachment leaked into other workspace list: %s", rr.Body.String())
	}
	for _, path := range []string{"", "/content"} {
		rr := doReq(h, http.MethodGet, "/api/workspaces/"+wsB+"/attachments/"+up.Attachment.ID+path, nil)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("GET %s from other workspace = %d, want 404", path, rr.Code)
		}
	}
}
