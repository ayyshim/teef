package domain

import (
	"path"
	"strings"
)

// ImageMimeByExt is the allowlist of image types that image nodes may reference. SVG is deliberately absent.
var ImageMimeByExt = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
}

// Default image node size.
const (
	ImageNodeWidth  = 360
	ImageNodeHeight = 280
)

// IsImagePath reports whether p has an allowlisted image extension.
func IsImagePath(p string) bool {
	_, ok := ImageMimeByExt[strings.ToLower(path.Ext(p))]
	return ok
}
