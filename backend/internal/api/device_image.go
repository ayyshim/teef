package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/daemon"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/ws"
)

const (
	imageChunkBytes   = 1 << 20
	maxImagePathBytes = 4096
)

// imageChunkTimeout bounds each device round trip; a var so tests can shorten it.
var imageChunkTimeout = 10 * time.Second

// imageFetchError carries the HTTP status for a failed device read.
type imageFetchError struct {
	status int
	msg    string
}

func (e *imageFetchError) Error() string { return e.msg }

// maxChunksInFlight limits concurrent device reads per device, so a playing video cannot starve
// the device's other frames.
const maxChunksInFlight = 4

// chunkSlots holds one buffered channel per device ID.
var chunkSlots sync.Map

func acquireChunkSlot(ctx context.Context, deviceID string) (release func(), err error) {
	v, _ := chunkSlots.LoadOrStore(deviceID, make(chan struct{}, maxChunksInFlight))
	slots := v.(chan struct{})
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// fetchImageChunk asks the device for up to length bytes at offset and maps every failure to an HTTP status.
func (s *Server) fetchImageChunk(ctx context.Context, deviceID, filePath string, offset int64, length int) (protocol.ReadImageResPayload, error) {
	var res protocol.ReadImageResPayload
	frame, err := protocol.NewDeviceFrame(protocol.FrameReadImageReq, deviceID, "", "", "",
		protocol.ReadImageReqPayload{Path: filePath, Offset: offset, Length: length})
	if err != nil {
		return res, &imageFetchError{http.StatusInternalServerError, "could not build device request"}
	}
	release, err := acquireChunkSlot(ctx, deviceID)
	if err != nil {
		return res, &imageFetchError{http.StatusServiceUnavailable, "request canceled"}
	}
	defer release()
	rctx, cancel := context.WithTimeout(ctx, imageChunkTimeout)
	defer cancel()
	resp, err := s.hub.RequestDevice(rctx, deviceID, frame)
	switch {
	case errors.Is(err, ws.ErrDeviceOffline):
		return res, &imageFetchError{http.StatusServiceUnavailable, "device is offline"}
	case errors.Is(err, context.DeadlineExceeded):
		return res, &imageFetchError{http.StatusGatewayTimeout, "device did not reply in time"}
	case err != nil:
		return res, &imageFetchError{http.StatusBadGateway, "device read failed"}
	}
	if err := json.Unmarshal(resp.Payload, &res); err != nil {
		return res, &imageFetchError{http.StatusBadGateway, "invalid reply from device"}
	}
	switch res.Code {
	case "":
		return res, nil
	case daemon.ImageForbidden:
		return res, &imageFetchError{http.StatusForbidden, res.Error}
	case daemon.ImageNotFound:
		return res, &imageFetchError{http.StatusNotFound, "file not found"}
	case daemon.ImageUnsupported:
		return res, &imageFetchError{http.StatusUnsupportedMediaType, res.Error}
	case daemon.ImageTooLarge:
		return res, &imageFetchError{http.StatusRequestEntityTooLarge, res.Error}
	default:
		return res, &imageFetchError{http.StatusBadGateway, "device could not read the file"}
	}
}

// deviceReader is an io.ReadSeeker over a file on a device. It keeps one chunk buffered, which starts
// as the probe so a plain GET costs a single round trip.
type deviceReader struct {
	ctx      context.Context
	s        *Server
	deviceID string
	path     string
	size     int64
	modTime  int64
	buf      []byte
	bufOff   int64
	pos      int64
}

func (d *deviceReader) Seek(offset int64, whence int) (int64, error) {
	var abs int64
	switch whence {
	case io.SeekStart:
		abs = offset
	case io.SeekCurrent:
		abs = d.pos + offset
	case io.SeekEnd:
		abs = d.size + offset
	default:
		return 0, errors.New("invalid whence")
	}
	if abs < 0 {
		return 0, errors.New("negative position")
	}
	d.pos = abs
	return abs, nil
}

func (d *deviceReader) Read(p []byte) (int, error) {
	if d.pos >= d.size {
		return 0, io.EOF
	}
	if d.pos < d.bufOff || d.pos >= d.bufOff+int64(len(d.buf)) {
		want := int(min(int64(imageChunkBytes), d.size-d.pos))
		chunk, err := d.s.fetchImageChunk(d.ctx, d.deviceID, d.path, d.pos, want)
		if err != nil {
			return 0, err
		}
		if chunk.Size != d.size || chunk.ModTime != d.modTime || len(chunk.Data) == 0 || len(chunk.Data) > want {
			return 0, errors.New("file changed while streaming")
		}
		d.buf, d.bufOff = chunk.Data, d.pos
	}
	n := copy(p, d.buf[d.pos-d.bufOff:])
	d.pos += int64(n)
	return n, nil
}

// svgCSP lets an SVG opened in its own tab draw itself and nothing else: no script, no network.
const svgCSP = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; sandbox"

// handleDeviceImage serves a media file from a device's shared folders, chunk by chunk, with Range support.
func (s *Server) handleDeviceImage(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	filePath := r.URL.Query().Get("path")
	if filePath == "" || len(filePath) > maxImagePathBytes || strings.ContainsRune(filePath, 0) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "path is required, without NUL, up to 4096 bytes"})
		return
	}
	known := false
	for _, d := range s.store.Snapshot().Devices {
		if d.ID == deviceID {
			known = true
			break
		}
	}
	if !known {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "device not found"})
		return
	}
	want := domain.MediaTypeForPath(filePath)

	// A plain GET reads a full chunk so a small file needs one round trip; HEAD and Range only probe.
	probeLen := 1
	if r.Method == http.MethodGet && r.Header.Get("Range") == "" {
		probeLen = imageChunkBytes
	}
	probe, err := s.fetchImageChunk(r.Context(), deviceID, filePath, 0, probeLen)
	if err != nil {
		var fe *imageFetchError
		if errors.As(err, &fe) {
			writeJSON(w, fe.status, map[string]any{"error": fe.msg})
		}
		return
	}
	if probe.MimeType != want.Mime {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]any{"error": "file type does not match its extension"})
		return
	}
	if probe.Size > want.MaxBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "file is too large"})
		return
	}

	disposition := "inline"
	if want.Kind == domain.KindFile || r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	if v := mime.FormatMediaType(disposition, map[string]string{"filename": path.Base(strings.ReplaceAll(filePath, `\`, "/"))}); v != "" {
		disposition = v
	}
	csp := "sandbox"
	if want.Kind == domain.KindSVG {
		csp = svgCSP
	}
	h := w.Header()
	h.Set("Content-Type", want.Mime)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", csp)
	h.Set("Content-Disposition", disposition)
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", fmt.Sprintf(`"%d-%d"`, probe.Size, probe.ModTime))
	if strings.Contains(r.Header.Get("Range"), ",") {
		r.Header.Del("Range") // multi-range replies would re-read a chunk per part
	}
	rd := &deviceReader{
		ctx: r.Context(), s: s, deviceID: deviceID, path: filePath,
		size: probe.Size, modTime: probe.ModTime, buf: probe.Data,
	}
	http.ServeContent(w, r, "", time.Unix(0, probe.ModTime), rd)
}

// validateMediaNode returns a message when a media node reference is unusable, or "" when it is fine.
// imageOnly keeps the old {"type":"image"} request limited to image files.
func (s *Server) validateMediaNode(deviceID, filePath string, imageOnly bool) string {
	if strings.TrimSpace(filePath) == "" || len(filePath) > maxImagePathBytes || strings.ContainsRune(filePath, 0) {
		return "filePath is required, without NUL, up to 4096 bytes"
	}
	if imageOnly && domain.MediaTypeForPath(filePath).Kind != domain.KindImage {
		return "filePath must be a .png, .jpg, .jpeg, .gif or .webp file"
	}
	for _, d := range s.store.Snapshot().Devices {
		if d.ID == deviceID {
			return ""
		}
	}
	return "unknown deviceId"
}
