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

func TestOperatorImageNodeLifecycle(t *testing.T) {
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	hub := ws.NewHub()
	h := NewServer(Config{PublicURL: "http://localhost:8080"}, st, hub, scheduler.New(st, hub, false)).Handler()
	wsID := createWorkspace(t, h, "Images")
	devID := "dev-img"
	pt, _ := st.CreatePairingToken("u1", 60e9)
	dev, _, err := st.ExchangePairingToken(pt.Code, domain.ClientDevice{ID: devID, Name: "mac"})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/workspaces/" + wsID

	bad := []map[string]any{
		{"type": "image", "deviceId": dev.ID},                                 // no path
		{"type": "image", "deviceId": dev.ID, "filePath": "/a/b.svg"},         // image compat path stays image-only
		{"type": "image", "deviceId": dev.ID, "filePath": "/a/b.txt"},         // not an image
		{"type": "media", "deviceId": dev.ID},                                 // no path
		{"type": "media", "deviceId": "nope", "filePath": "/a/b.mp4"},         // unknown device
		{"type": "media", "deviceId": dev.ID, "filePath": "/a/b.mp4\x00.txt"}, // NUL
		{"type": "image", "deviceId": "nope", "filePath": "/a/b.png"},         // unknown device
		{"type": "image", "deviceId": dev.ID, "filePath": "/a/b.png\x00.txt"}, // NUL
	}
	for i, body := range bad {
		if rr := doReq(h, http.MethodPost, base+"/operator-nodes", body); rr.Code != http.StatusBadRequest {
			t.Fatalf("bad[%d]: status %d, want 400: %s", i, rr.Code, rr.Body.String())
		}
	}

	rr := doReq(h, http.MethodPost, base+"/operator-nodes", map[string]any{
		"type": "image", "x": 80, "y": 90, "deviceId": dev.ID, "filePath": "/shared/Shot.PNG", "title": " login ",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		Node domain.CanvasNode `json:"node"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	n := resp.Node
	if n.Type != "media" || n.MediaKind != "image" || n.DeviceID != dev.ID || n.FilePath != "/shared/Shot.PNG" || n.Title != "login" ||
		n.CreatedBy != "operator" || n.X != 80 || n.Y != 90 || n.Width != 360 || n.Height != 280 || n.ZIndex < 11 {
		t.Fatalf("unexpected node: %+v", n)
	}

	// Move, resize and caption through the existing batch PATCH.
	rr = doReq(h, http.MethodPatch, base+"/nodes/batch", map[string]any{"nodes": []map[string]any{
		{"id": n.ID, "x": 10, "y": 20, "width": 500, "height": 300, "title": "renamed"},
	}})
	if rr.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rr.Code, rr.Body.String())
	}
	board, _ := st.GetBoard(wsID)
	var got domain.CanvasNode
	for _, bn := range board.Nodes {
		if bn.ID == n.ID {
			got = bn
		}
	}
	if got.X != 10 || got.Width != 500 || got.Title != "renamed" || got.FilePath != "/shared/Shot.PNG" {
		t.Fatalf("patched node: %+v", got)
	}

	if rr := doReq(h, http.MethodDelete, base+"/nodes", map[string]any{"ids": []string{n.ID}}); rr.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rr.Code, rr.Body.String())
	}
	board, _ = st.GetBoard(wsID)
	for _, bn := range board.Nodes {
		if bn.ID == n.ID {
			t.Fatal("image node still on board after delete")
		}
	}
}
