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

	conn := dialDevice(t, hub, devID)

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

// dialDevice connects a fake teefd device socket to hub and waits until it is registered.
func dialDevice(t *testing.T, hub *ws.Hub, devID string) *websocket.Conn {
	t.Helper()
	devSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.ServeDeviceWS(w, r, devID)
	}))
	t.Cleanup(devSrv.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(devSrv.URL, "http"), nil)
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

// The agent inspector uploads files unlinked, then posts one agent message: the pod must be
// steered exactly once, with the operator's text and the file path in the same directive.
func TestAgentMessageWithAttachmentSteersPodOnce(t *testing.T) {
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	h := NewServer(Config{PublicURL: "http://localhost:8080", SimMode: true, AttachmentsDir: t.TempDir()}, st, hub, scheduler.New(st, hub, true)).Handler()
	wsID := createWorkspace(t, h, "Teefs")

	const devID = "dev-once"
	if _, err := st.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes,
			domain.CanvasNode{ID: "goal-once", Type: "goal", Title: "G", SpawnedTaskIDs: []string{"pod-once"}, Width: 300, Height: 100},
			domain.CanvasNode{ID: "pod-once", Type: "agent", Title: "P", Status: "running", DeviceID: devID, Width: 300, Height: 100},
		)
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	conn := dialDevice(t, hub, devID)

	var up struct {
		Attachment domain.Attachment `json:"attachment"`
	}
	_ = json.Unmarshal(uploadMultipart(t, h, "/api/workspaces/"+wsID+"/attachments", "trace.log", []byte("ERR 504"), map[string]string{"source": "agent_chat"}).Body.Bytes(), &up)
	rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/tasks/pod-once/messages", map[string]any{
		"text": "check this trace", "attachmentIds": []string{up.Attachment.ID},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("agent message: %d %s", rr.Code, rr.Body.String())
	}

	var directives []string
	_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	for {
		var f protocol.DeviceFrame
		if err := conn.ReadJSON(&f); err != nil {
			break
		}
		var p protocol.SteerPodPayload
		if f.Type == protocol.FrameSteerPod && json.Unmarshal(f.Payload, &p) == nil {
			directives = append(directives, p.Directive)
		}
	}
	if len(directives) != 1 {
		t.Fatalf("want exactly one steer, got %d: %q", len(directives), directives)
	}
	for _, want := range []string{"check this trace", up.Attachment.StoragePath} {
		if !strings.Contains(directives[0], want) {
			t.Fatalf("steer directive missing %q: %s", want, directives[0])
		}
	}
}
