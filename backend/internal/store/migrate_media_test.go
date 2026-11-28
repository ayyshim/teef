package store

import (
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func TestMigrateImageNodesToMedia(t *testing.T) {
	snap := domain.WorkspaceSnapshot{Boards: []domain.Board{{
		ID: "b1",
		Nodes: []domain.CanvasNode{
			{ID: "image-1", Type: "image", DeviceID: "d", FilePath: "/s/a.PNG", Title: "cap", X: 5, Y: 6, Width: 360, Height: 280, ZIndex: 12, CreatedBy: "operator"},
			{ID: "media-1", Type: "media", DeviceID: "d", FilePath: "/s/clip.mp4"},
			{ID: "media-2", Type: "media", DeviceID: "d", FilePath: "/s/x.png", MediaKind: "image"},
			{ID: "media-3", Type: "media", DeviceID: "d", FilePath: "/s/Makefile", MediaKind: "image"}, // stale kind
			{ID: "sticky-1", Type: "sticky"},
		},
		Edges: []domain.CanvasEdge{{ID: "e1", SourceID: "image-1", TargetID: "sticky-1"}},
	}}}

	if got := migrateImageNodesToMedia(&snap); got != 3 {
		t.Fatalf("changed = %d, want 3", got)
	}
	b := snap.Boards[0]
	want := map[string]struct{ typ, kind string }{
		"image-1": {"media", "image"}, "media-1": {"media", "video"}, "media-2": {"media", "image"},
		"media-3": {"media", "file"}, "sticky-1": {"sticky", ""},
	}
	for _, n := range b.Nodes {
		if w := want[n.ID]; n.Type != w.typ || n.MediaKind != w.kind {
			t.Errorf("%s: type=%q kind=%q, want %+v", n.ID, n.Type, n.MediaKind, w)
		}
	}
	first := b.Nodes[0]
	if first.Title != "cap" || first.X != 5 || first.Y != 6 || first.Width != 360 || first.Height != 280 || first.ZIndex != 12 ||
		first.CreatedBy != "operator" || first.FilePath != "/s/a.PNG" || len(b.Edges) != 1 || b.Edges[0].SourceID != "image-1" {
		t.Fatalf("image node lost data: %+v", first)
	}
	if got := migrateImageNodesToMedia(&snap); got != 0 {
		t.Fatalf("second run changed %d nodes", got)
	}
}
