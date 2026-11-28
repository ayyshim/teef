package orchestrator

import (
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func imageTestDevices() []domain.ClientDevice {
	return []domain.ClientDevice{
		{ID: "dev-a", Name: "Mac Studio", Directories: []domain.DeviceDirectory{{Path: "/work/app"}, {Path: "/shots/"}}},
		{ID: "dev-b", Name: "Linux Box", Directories: []domain.DeviceDirectory{{Path: "/srv/shared"}, {Path: "/work/app"}}},
	}
}

func applyImages(board domain.Board, targetID string, ids ...string) Result {
	return ApplyAIDecision(board, "show screenshots", AIDecision{Action: "create_image", TargetID: targetID, TargetIDs: ids, Reply: "Added."},
		nil, nil, nil, imageTestDevices(), Options{})
}

func imageNodes(b domain.Board) []domain.CanvasNode {
	var out []domain.CanvasNode
	for _, n := range b.Nodes {
		if n.Type == "media" || n.Type == "image" {
			out = append(out, n)
		}
	}
	return out
}

func lastReply(b domain.Board) domain.ChatMessage { return b.ChatMessages[len(b.ChatMessages)-1] }

func TestCreateImageResolvesBareAndDevicePaths(t *testing.T) {
	board := domain.Board{ID: "ws"}
	res := applyImages(board, "",
		"/shots/a.png",                  // bare path, only dev-a shares /shots
		"@linux-box>/srv/shared/b.JPG",  // explicit device
		"/work/app/c.png",               // shared by two devices: ambiguous
		"/etc/passwd.png",               // outside every shared folder
		"/shots/../etc/x.png",           // cleans to outside
		"/shots-evil/x.png",             // segment-boundary prefix trap
		"relative/a.png",                // not absolute
		"@nobody>/shots/a.png",          // unknown device
		"@mac-studio>/srv/shared/b.png", // device does not share it
	)
	imgs := imageNodes(res.Board)
	if len(imgs) != 2 {
		t.Fatalf("want 2 image nodes, got %d: %+v", len(imgs), imgs)
	}
	if imgs[0].DeviceID != "dev-a" || imgs[0].FilePath != "/shots/a.png" ||
		imgs[1].DeviceID != "dev-b" || imgs[1].FilePath != "/srv/shared/b.JPG" {
		t.Fatalf("unexpected nodes: %+v", imgs)
	}
	for _, n := range imgs {
		if n.CreatedBy != "orchestrator" || n.Title != "" || n.Width != 360 || n.Height != 280 {
			t.Fatalf("bad node: %+v", n)
		}
	}
	reply := lastReply(res.Board)
	if got := strings.Count(reply.Text, "skipped"); got != 7 {
		t.Fatalf("reply lists %d skipped paths, want 7:\n%s", got, reply.Text)
	}
	if len(reply.Actions) != 2 || reply.Actions[0].Label != "a.png" || res.FocusNodeID != imgs[0].ID || res.ToastTitle != "Added to canvas" {
		t.Fatalf("bad result: actions=%+v focus=%q toast=%q", reply.Actions, res.FocusNodeID, res.ToastTitle)
	}
	// No frame: the grid sits right of existing content at y=60.
	if imgs[0].X != 60+64 || imgs[0].Y != 60 {
		t.Fatalf("grid origin = (%v,%v)", imgs[0].X, imgs[0].Y)
	}
}

func TestCreateImageNothingValid(t *testing.T) {
	res := applyImages(domain.Board{ID: "ws"}, "", "/etc/x.png")
	if len(imageNodes(res.Board)) != 0 || res.ToastTitle != "" {
		t.Fatalf("expected no nodes or toast: %+v", res)
	}
	if !strings.Contains(lastReply(res.Board).Text, "skipped /etc/x.png") {
		t.Fatalf("reply = %q", lastReply(res.Board).Text)
	}
}

func TestCreateImageDedupesExistingAndRepeated(t *testing.T) {
	board := domain.Board{ID: "ws", Nodes: []domain.CanvasNode{
		{ID: "image-old", Type: "image", DeviceID: "dev-a", FilePath: "/shots/a.png", Width: 360, Height: 280},
	}}
	res := applyImages(board, "", "/shots/a.png", "/shots/a.png", "/shots/b.png", "/shots/./b.png")
	imgs := imageNodes(res.Board)
	if len(imgs) != 2 {
		t.Fatalf("want old + one new node, got %d", len(imgs))
	}
	acts := lastReply(res.Board).Actions
	if len(acts) != 2 || acts[0].NodeID != "image-old" || acts[1].NodeID != imgs[1].ID {
		t.Fatalf("actions should reference the existing node first: %+v", acts)
	}
}

func TestCreateImageLimitsToTwelve(t *testing.T) {
	var ids []string
	for i := 0; i < 13; i++ {
		ids = append(ids, "/shots/"+string(rune('a'+i))+".png")
	}
	res := applyImages(domain.Board{ID: "ws"}, "", ids...)
	imgs := imageNodes(res.Board)
	if len(imgs) != 12 {
		t.Fatalf("want 12 images, got %d", len(imgs))
	}
	if !strings.Contains(lastReply(res.Board).Text, "dropped 1 files") {
		t.Fatalf("reply should note dropped extras: %q", lastReply(res.Board).Text)
	}
	// 3 columns: the 4th image starts a new row.
	if imgs[3].X != imgs[0].X || imgs[3].Y != imgs[0].Y+280+24 || imgs[1].X != imgs[0].X+360+24 {
		t.Fatalf("grid layout wrong: %+v %+v %+v", imgs[0], imgs[1], imgs[3])
	}
}

func TestCreateImageInExistingFrame(t *testing.T) {
	board := domain.Board{ID: "ws", Nodes: []domain.CanvasNode{
		{ID: "frame-1", Type: "frame", Title: "Screens", X: 100, Y: 100, Width: 440, Height: 300, ZIndex: 1},
		{ID: "sticky-1", Type: "sticky", X: 120, Y: 180, Width: 220, Height: 132, ZIndex: 20},
		{ID: "far", Type: "sticky", X: 2000, Y: 2000, Width: 220, Height: 132, ZIndex: 5},
	}}
	res := applyImages(board, "screens", "/shots/a.png", "/shots/b.png", "/shots/c.png", "/shots/d.png")
	imgs := imageNodes(res.Board)
	if len(imgs) != 4 {
		t.Fatalf("want 4 images, got %d", len(imgs))
	}
	var frame domain.CanvasNode
	frames := 0
	for _, n := range res.Board.Nodes {
		if n.Type == "frame" {
			frame = n
			frames++
		}
	}
	if frames != 1 || frame.ID != "frame-1" {
		t.Fatalf("existing frame should be reused, frames=%d", frames)
	}
	// Below the sticky child (bottom 312) plus a gap; first column starts one gap inside the frame.
	if imgs[0].X != 124 || imgs[0].Y != 312+24 {
		t.Fatalf("first image at (%v,%v)", imgs[0].X, imgs[0].Y)
	}
	for _, n := range imgs {
		if n.X < frame.X || n.X+n.Width > frame.X+frame.Width || n.Y+n.Height > frame.Y+frame.Height {
			t.Fatalf("image %+v is outside frame %+v", n, frame)
		}
	}
	if res.FocusNodeID != "frame-1" {
		t.Fatalf("focus = %q, want the frame", res.FocusNodeID)
	}
}

func TestCreateImageCreatesMissingFrame(t *testing.T) {
	board := domain.Board{ID: "ws", Nodes: []domain.CanvasNode{
		{ID: "n1", Type: "sticky", X: 0, Y: 0, Width: 300, Height: 100, ZIndex: 3},
	}}
	res := applyImages(board, "Login flow", "/shots/a.png")
	var frame domain.CanvasNode
	for _, n := range res.Board.Nodes {
		if n.Type == "frame" {
			frame = n
		}
	}
	imgs := imageNodes(res.Board)
	if frame.Title != "Login flow" || frame.CreatedBy != "orchestrator" || len(imgs) != 1 {
		t.Fatalf("frame=%+v imgs=%d", frame, len(imgs))
	}
	if imgs[0].X != frame.X+24 || imgs[0].Y != frame.Y+64 || imgs[0].X+imgs[0].Width > frame.X+frame.Width ||
		imgs[0].Y+imgs[0].Height > frame.Y+frame.Height {
		t.Fatalf("image %+v not inside frame %+v", imgs[0], frame)
	}
	if res.FocusNodeID != frame.ID {
		t.Fatalf("focus = %q, want frame %q", res.FocusNodeID, frame.ID)
	}
}

func TestNormalizeCreateImageAction(t *testing.T) {
	if normalizeAIAction(" Create_Image ") != "create_image" || defaultIntentTag("create_image") != "Workspace" {
		t.Fatal("create_image is not wired into normalizeAIAction/defaultIntentTag")
	}
}

func TestCreateMediaAcceptsEveryKind(t *testing.T) {
	files := map[string]string{
		"/shots/a.png": "image", "/shots/v.svg": "svg", "/shots/c.mp4": "video", "/shots/d.mp3": "audio",
		"/shots/e.pdf": "pdf", "/shots/notes.txt": "text", "/shots/Makefile": "file", "/shots/blob.bin": "file",
	}
	var ids []string
	for p := range files {
		ids = append(ids, p)
	}
	res := ApplyAIDecision(domain.Board{ID: "ws"}, "show files", AIDecision{Action: "create_media", TargetIDs: ids, Reply: "Added."},
		nil, nil, nil, imageTestDevices(), Options{})
	nodes := imageNodes(res.Board)
	if len(nodes) != len(files) {
		t.Fatalf("want %d media nodes, got %d: %s", len(files), len(nodes), lastReply(res.Board).Text)
	}
	for _, n := range nodes {
		if n.Type != "media" || n.MediaKind != files[n.FilePath] || n.Width != 360 || n.Height != 280 {
			t.Errorf("%s: %+v", n.FilePath, n)
		}
	}
	// Even a non-media file must still live inside a shared folder.
	res = ApplyAIDecision(domain.Board{ID: "ws"}, "x", AIDecision{Action: "create_media", TargetIDs: []string{"/etc/passwd", "/shots/../etc/hosts.txt"}, Reply: "x"},
		nil, nil, nil, imageTestDevices(), Options{})
	if len(imageNodes(res.Board)) != 0 {
		t.Fatal("files outside shared folders were added")
	}
}

func TestCreateMediaDedupesAgainstMediaNodes(t *testing.T) {
	board := domain.Board{ID: "ws", Nodes: []domain.CanvasNode{
		{ID: "media-old", Type: "media", MediaKind: "video", DeviceID: "dev-a", FilePath: "/shots/c.mp4", Width: 360, Height: 280},
	}}
	res := ApplyAIDecision(board, "x", AIDecision{Action: "create_media", TargetIDs: []string{"/shots/c.mp4"}, Reply: "x"},
		nil, nil, nil, imageTestDevices(), Options{})
	if len(imageNodes(res.Board)) != 1 || lastReply(res.Board).Actions[0].NodeID != "media-old" {
		t.Fatalf("duplicate media node created: %+v", res.Board.Nodes)
	}
}

func TestNormalizeCreateMediaAction(t *testing.T) {
	if normalizeAIAction(" Create_Media ") != "create_media" || defaultIntentTag("create_media") != "Workspace" {
		t.Fatal("create_media is not wired into normalizeAIAction/defaultIntentTag")
	}
}
