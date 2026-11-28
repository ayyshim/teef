package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strconv"
	"strings"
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

// fetchImageChunk asks the device for one chunk and maps every failure to an HTTP status.
func (s *Server) fetchImageChunk(ctx context.Context, deviceID, filePath string, offset int64) (protocol.ReadImageResPayload, error) {
	var res protocol.ReadImageResPayload
	frame, err := protocol.NewDeviceFrame(protocol.FrameReadImageReq, deviceID, "", "", "",
		protocol.ReadImageReqPayload{Path: filePath, Offset: offset, Length: imageChunkBytes})
	if err != nil {
		return res, &imageFetchError{http.StatusInternalServerError, "could not build device request"}
	}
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

// handleDeviceImage streams an image from a device's shared folders, chunk by chunk.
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

	first, err := s.fetchImageChunk(r.Context(), deviceID, filePath, 0)
	if err != nil {
		var fe *imageFetchError
		if errors.As(err, &fe) {
			writeJSON(w, fe.status, map[string]any{"error": fe.msg})
		}
		return
	}
	if first.Size > daemon.MaxImageBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "image is too large"})
		return
	}

	etag := fmt.Sprintf(`"%d-%d"`, first.Size, first.ModTime)
	h := w.Header()
	h.Set("Content-Type", first.MimeType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", path.Base(strings.ReplaceAll(filePath, `\`, "/"))))
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Length", strconv.FormatInt(first.Size, 10))
	w.WriteHeader(http.StatusOK)

	written := int64(0)
	chunk := first
	for {
		if _, err := w.Write(chunk.Data); err != nil {
			return
		}
		written += int64(len(chunk.Data))
		if written >= first.Size {
			return
		}
		if len(chunk.Data) == 0 {
			panic(http.ErrAbortHandler) // device returned nothing before EOF
		}
		next, err := s.fetchImageChunk(r.Context(), deviceID, filePath, written)
		if err != nil || next.Size != first.Size || next.ModTime != first.ModTime || written+int64(len(next.Data)) > first.Size {
			// Headers are already sent: abort so the browser sees a broken image, not a short one.
			panic(http.ErrAbortHandler)
		}
		chunk = next
	}
}

// validateImageNode returns a message when an image node reference is unusable, or "" when it is fine.
func (s *Server) validateImageNode(deviceID, filePath string) string {
	if strings.TrimSpace(filePath) == "" || len(filePath) > maxImagePathBytes || strings.ContainsRune(filePath, 0) {
		return "filePath is required, without NUL, up to 4096 bytes"
	}
	if !domain.IsImagePath(filePath) {
		return "filePath must be a .png, .jpg, .jpeg, .gif or .webp file"
	}
	for _, d := range s.store.Snapshot().Devices {
		if d.ID == deviceID {
			return ""
		}
	}
	return "unknown deviceId"
}
