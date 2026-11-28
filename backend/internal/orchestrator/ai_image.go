package orchestrator

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/ayyshim/teef/backend/internal/domain"
)

const (
	maxAIImages    = 12
	imageGridCols  = 3
	imageGridGap   = 24
	frameHeaderGap = 64
)

var reFullDevicePath = regexp.MustCompile(`^@([A-Za-z0-9._-]+)>(/\S*)$`)

type imageRef struct {
	deviceID string
	path     string
}

// dirContains reports whether p is dir or sits below it, matching at a path-segment boundary.
func dirContains(dir, p string) bool {
	dir = path.Clean(dir)
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

// resolveImageRef maps one targetIds entry to a device and a cleaned absolute path. It does no I/O:
// teefd re-checks the real path when the image is served.
func resolveImageRef(raw string, devices []domain.ClientDevice) (imageRef, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsRune(raw, 0) {
		return imageRef{}, "empty or invalid path"
	}
	var dev *domain.ClientDevice
	p := raw
	if m := reFullDevicePath.FindStringSubmatch(raw); m != nil {
		if dev = matchDeviceByHandle(m[1], devices); dev == nil {
			return imageRef{}, "unknown device"
		}
		p = m[2]
	}
	if !strings.HasPrefix(p, "/") {
		return imageRef{}, "not an absolute path"
	}
	p = path.Clean(p)
	if !domain.IsImagePath(p) {
		return imageRef{}, "not a png, jpg, gif or webp file"
	}
	inShared := func(d domain.ClientDevice) bool {
		for _, dir := range d.Directories {
			if dirContains(dir.Path, p) {
				return true
			}
		}
		return false
	}
	if dev != nil {
		if !inShared(*dev) {
			return imageRef{}, "outside the device's shared folders"
		}
		return imageRef{dev.ID, p}, ""
	}
	var matches []string
	for _, d := range devices {
		if inShared(d) {
			matches = append(matches, d.ID)
		}
	}
	switch len(matches) {
	case 0:
		return imageRef{}, "outside every device's shared folders"
	case 1:
		return imageRef{matches[0], p}, ""
	default:
		return imageRef{}, "several devices share this path; use @device>/path"
	}
}

// applyAICreateImage adds image nodes for decision.TargetIDs, optionally inside the frame titled decision.TargetID.
func applyAICreateImage(
	board domain.Board,
	appendPair func(*domain.Board, domain.ChatMessage),
	replyMsg domain.ChatMessage,
	decision AIDecision,
	devices []domain.ClientDevice,
) Result {
	var refs []imageRef
	var notes []string
	seen := map[imageRef]bool{}
	for _, raw := range decision.TargetIDs {
		ref, why := resolveImageRef(raw, devices)
		if why != "" {
			notes = append(notes, fmt.Sprintf("skipped %s (%s)", strings.TrimSpace(raw), why))
			continue
		}
		if seen[ref] {
			continue
		}
		seen[ref] = true
		refs = append(refs, ref)
	}
	if len(refs) > maxAIImages {
		notes = append(notes, fmt.Sprintf("dropped %d images over the limit of %d", len(refs)-maxAIImages, maxAIImages))
		refs = refs[:maxAIImages]
	}

	finish := func(actions []domain.ChatActionRef, res Result) Result {
		if len(notes) > 0 {
			replyMsg.Text = strings.TrimSpace(replyMsg.Text + "\n\n" + strings.Join(notes, "\n"))
		}
		replyMsg.Actions = actions
		appendPair(&board, replyMsg)
		res.Board = board
		return res
	}
	if len(refs) == 0 {
		if len(notes) == 0 {
			notes = append(notes, "no image files given")
		}
		return finish(nil, Result{})
	}

	// Reuse nodes already on the board; only the rest need a position.
	existing := map[imageRef]string{}
	maxZ, maxRight := 10, 60.0
	for _, n := range board.Nodes {
		if n.Type == "image" {
			existing[imageRef{n.DeviceID, n.FilePath}] = n.ID
		}
		if n.Type != "frame" && n.ZIndex > maxZ {
			maxZ = n.ZIndex
		}
		if n.X+n.Width > maxRight {
			maxRight = n.X + n.Width
		}
	}
	var actions []domain.ChatActionRef
	var fresh []imageRef
	for _, ref := range refs {
		if id, ok := existing[ref]; ok {
			actions = append(actions, domain.ChatActionRef{Label: path.Base(ref.path), NodeID: id})
			continue
		}
		fresh = append(fresh, ref)
	}

	frameTitle := strings.TrimSpace(decision.TargetID)
	frameIdx := -1
	startX, startY := maxRight+64, 60.0
	if frameTitle != "" {
		for i, n := range board.Nodes {
			if n.Type == "frame" && strings.EqualFold(n.Title, frameTitle) {
				frameIdx = i
				break
			}
		}
		if frameIdx == -1 && len(fresh) > 0 {
			frames := 0
			for _, n := range board.Nodes {
				if n.Type == "frame" {
					frames++
				}
			}
			board.Nodes = append(board.Nodes, domain.CanvasNode{
				ID: uid("frame"), Type: "frame", Title: frameTitle, PhaseLabel: fmt.Sprintf("%02d", frames+1),
				Tone: "amber", CreatedBy: "orchestrator", X: startX, Y: startY, Width: 440, Height: 520, ZIndex: 1,
			})
			frameIdx = len(board.Nodes) - 1
		}
	}
	if frameIdx >= 0 {
		f := board.Nodes[frameIdx]
		startX, startY = f.X+imageGridGap, f.Y+frameHeaderGap
		for _, n := range board.Nodes {
			cx, cy := n.X+n.Width/2, n.Y+n.Height/2
			if n.Type != "frame" && cx >= f.X && cx <= f.X+f.Width && cy >= f.Y && cy <= f.Y+f.Height {
				if bottom := n.Y + n.Height + imageGridGap; bottom > startY {
					startY = bottom
				}
			}
		}
	}

	var firstID string
	cell := func(i int) (float64, float64) {
		col, row := i%imageGridCols, i/imageGridCols
		return startX + float64(col)*(domain.ImageNodeWidth+imageGridGap),
			startY + float64(row)*(domain.ImageNodeHeight+imageGridGap)
	}
	for i, ref := range fresh {
		x, y := cell(i)
		maxZ++
		id := uid("image")
		board.Nodes = append(board.Nodes, domain.CanvasNode{
			ID: id, Type: "image", DeviceID: ref.deviceID, FilePath: ref.path, CreatedBy: "orchestrator",
			X: x, Y: y, Width: domain.ImageNodeWidth, Height: domain.ImageNodeHeight, ZIndex: maxZ,
		})
		actions = append(actions, domain.ChatActionRef{Label: path.Base(ref.path), NodeID: id})
		if firstID == "" {
			firstID = id
		}
	}
	if frameIdx >= 0 && len(fresh) > 0 {
		f := &board.Nodes[frameIdx]
		cols := min(len(fresh), imageGridCols)
		_, lastY := cell(len(fresh) - 1)
		f.Width = max(f.Width, float64(cols*(domain.ImageNodeWidth+imageGridGap)+imageGridGap))
		f.Height = max(f.Height, lastY+domain.ImageNodeHeight+imageGridGap-f.Y)
	}

	focus := firstID
	if frameIdx >= 0 {
		focus = board.Nodes[frameIdx].ID
	} else if focus == "" {
		focus = actions[0].NodeID
	}
	board.UpdatedAt = "Just now"
	return finish(actions, Result{FocusNodeID: focus, ToastTitle: "Images added", ToastTone: "success"})
}
