package api

import (
	"net/http"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// Clearing an image caption sends "title": ""; a move that leaves title out keeps it.
func TestBatchNodesClearsTitleOnlyWhenSent(t *testing.T) {
	st, h, wsID := newAttachmentServer(t)
	if _, err := st.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes, domain.CanvasNode{ID: "img-1", Type: "media", MediaKind: "image", Title: "Login page", X: 10, Y: 10, Width: 360, Height: 280})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	title := func() string {
		b, _ := st.GetBoard(wsID)
		for _, n := range b.Nodes {
			if n.ID == "img-1" {
				return n.Title
			}
		}
		t.Fatal("img-1 missing")
		return ""
	}
	path := "/api/workspaces/" + wsID + "/nodes/batch"

	if rr := doReq(h, http.MethodPatch, path, map[string]any{"nodes": []map[string]any{{"id": "img-1", "x": 50, "y": 60}}}); rr.Code != http.StatusOK {
		t.Fatalf("move = %d %s", rr.Code, rr.Body.String())
	}
	if got := title(); got != "Login page" {
		t.Fatalf("move without title changed it to %q", got)
	}
	if rr := doReq(h, http.MethodPatch, path, map[string]any{"nodes": []map[string]any{{"id": "img-1", "x": 50, "y": 60, "title": ""}}}); rr.Code != http.StatusOK {
		t.Fatalf("clear = %d %s", rr.Code, rr.Body.String())
	}
	if got := title(); got != "" {
		t.Fatalf("caption not cleared: %q", got)
	}
}
