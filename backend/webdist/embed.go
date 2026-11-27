package webdist

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embedded embed.FS

// FS returns the embedded frontend build directory.
func FS() (fs.FS, error) {
	return fs.Sub(embedded, "dist")
}
