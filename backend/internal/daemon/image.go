package daemon

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

const (
	// MaxImageBytes is the largest image teefd will serve.
	MaxImageBytes = 20 << 20
	// maxImageChunk caps one READ_IMAGE_RES so it stays far below the hub's frame limit.
	maxImageChunk = 1 << 20
)

// Error codes carried in ReadImageResPayload.Code.
const (
	ImageForbidden   = "forbidden"
	ImageNotFound    = "not_found"
	ImageUnsupported = "unsupported_type"
	ImageTooLarge    = "too_large"
	ImageReadFailed  = "read_failed"
)

// imageMimeByExt is the allowlist of servable image types. SVG is deliberately absent.
var imageMimeByExt = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
}

func imageFail(code, msg string) protocol.ReadImageResPayload {
	return protocol.ReadImageResPayload{Code: code, Error: msg}
}

// ReadImage returns one chunk of an image that lives inside a shared folder.
// It is stateless: every rule is re-checked on each call.
func ReadImage(sb *Sandbox, req protocol.ReadImageReqPayload) protocol.ReadImageResPayload {
	target := strings.TrimSpace(req.Path)
	if target == "" || strings.ContainsRune(target, 0) {
		return imageFail(ImageForbidden, "invalid path")
	}
	canonical, err := sb.Validate(target)
	if err != nil {
		if errors.Is(err, ErrPathOutsideSandbox) {
			return imageFail(ImageForbidden, err.Error())
		}
		return imageFail(ImageReadFailed, err.Error())
	}
	mime, ok := imageMimeByExt[strings.ToLower(filepath.Ext(canonical))]
	if !ok {
		return imageFail(ImageUnsupported, "not a supported image type")
	}
	info, err := os.Stat(canonical)
	if err != nil {
		if os.IsNotExist(err) {
			return imageFail(ImageNotFound, "file not found")
		}
		return imageFail(ImageReadFailed, err.Error())
	}
	if !info.Mode().IsRegular() {
		return imageFail(ImageUnsupported, "not a regular file")
	}
	if info.Size() > MaxImageBytes {
		return imageFail(ImageTooLarge, fmt.Sprintf("image is larger than %d MiB", MaxImageBytes>>20))
	}
	f, err := os.Open(canonical)
	if err != nil {
		return imageFail(ImageReadFailed, err.Error())
	}
	defer f.Close()

	if req.Offset < 0 || req.Offset > info.Size() {
		return imageFail(ImageReadFailed, "offset out of range")
	}
	length := req.Length
	if length <= 0 || length > maxImageChunk {
		length = maxImageChunk
	}
	if rest := info.Size() - req.Offset; int64(length) > rest {
		length = int(rest)
	}
	buf := make([]byte, length)
	if _, err := f.ReadAt(buf, req.Offset); err != nil && !errors.Is(err, io.EOF) {
		return imageFail(ImageReadFailed, err.Error())
	}
	if req.Offset == 0 {
		// Content must match the extension, whatever chunk length was requested.
		head := make([]byte, min(512, info.Size()))
		if _, err := f.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
			return imageFail(ImageReadFailed, err.Error())
		}
		if http.DetectContentType(head) != mime {
			return imageFail(ImageUnsupported, "file content does not match its image extension")
		}
	}
	return protocol.ReadImageResPayload{
		MimeType: mime,
		Size:     info.Size(),
		ModTime:  info.ModTime().UnixNano(),
		Data:     buf,
	}
}
