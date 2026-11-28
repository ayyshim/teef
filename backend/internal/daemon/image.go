package daemon

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
)

const (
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

func imageFail(code, msg string) protocol.ReadImageResPayload {
	return protocol.ReadImageResPayload{Code: code, Error: msg}
}

// ReadImage returns one chunk of a media file that lives inside a shared folder.
// The READ_IMAGE frames keep their name but now carry every media kind.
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
	mt := domain.MediaTypeForPath(canonical)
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
	if info.Size() > mt.MaxBytes {
		return imageFail(ImageTooLarge, fmt.Sprintf("file is larger than %d MiB", mt.MaxBytes>>20))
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
		n, err := f.ReadAt(head, 0)
		if err != nil && !errors.Is(err, io.EOF) {
			return imageFail(ImageReadFailed, err.Error())
		}
		head = head[:n]
		if !mt.MatchesContent(head) {
			return imageFail(ImageUnsupported, "file content does not match its extension")
		}
	}
	return protocol.ReadImageResPayload{
		MimeType: mt.Mime,
		Size:     info.Size(),
		ModTime:  info.ModTime().UnixNano(),
		Data:     buf,
	}
}
