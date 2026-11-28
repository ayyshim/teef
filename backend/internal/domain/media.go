package domain

import (
	"bytes"
	"net/http"
	"path"
	"strings"
)

// Default media node size.
const (
	MediaNodeWidth  = 360
	MediaNodeHeight = 280
)

// Media kinds. They are stamped on a node from its file path and never sent by clients.
const (
	KindImage = "image"
	KindSVG   = "svg"
	KindVideo = "video"
	KindAudio = "audio"
	KindPDF   = "pdf"
	KindText  = "text"
	KindFile  = "file"
)

// MediaType describes how one file extension is served.
type MediaType struct {
	Kind     string
	Mime     string // Content-Type the hub sends, whatever the file's own bytes say
	MaxBytes int64
	ext      string
}

const (
	miB = 1 << 20
	giB = 1 << 30
)

var mediaByExt = map[string]MediaType{
	".png":  {Kind: KindImage, Mime: "image/png", MaxBytes: 20 * miB},
	".jpg":  {Kind: KindImage, Mime: "image/jpeg", MaxBytes: 20 * miB},
	".jpeg": {Kind: KindImage, Mime: "image/jpeg", MaxBytes: 20 * miB},
	".gif":  {Kind: KindImage, Mime: "image/gif", MaxBytes: 20 * miB},
	".webp": {Kind: KindImage, Mime: "image/webp", MaxBytes: 20 * miB},
	".svg":  {Kind: KindSVG, Mime: "image/svg+xml", MaxBytes: 5 * miB},
	".mp4":  {Kind: KindVideo, Mime: "video/mp4", MaxBytes: giB},
	".webm": {Kind: KindVideo, Mime: "video/webm", MaxBytes: giB},
	".mov":  {Kind: KindVideo, Mime: "video/quicktime", MaxBytes: giB},
	".mp3":  {Kind: KindAudio, Mime: "audio/mpeg", MaxBytes: giB},
	".wav":  {Kind: KindAudio, Mime: "audio/wav", MaxBytes: giB},
	".ogg":  {Kind: KindAudio, Mime: "audio/ogg", MaxBytes: giB},
	".m4a":  {Kind: KindAudio, Mime: "audio/mp4", MaxBytes: giB},
	".pdf":  {Kind: KindPDF, Mime: "application/pdf", MaxBytes: 100 * miB},
}

// textExts are served as text/plain so a browser never renders them as a page.
const textExts = "txt log diff patch md markdown mdx json csv tsv html htm xml sh bash zsh c h cc cpp cxx hpp cs " +
	"css scss go ini toml java kt kts js jsx mjs cjs ts tsx mts cts php py rb rs sql swift yaml yml"

func init() {
	for _, e := range strings.Fields(textExts) {
		mediaByExt["."+e] = MediaType{Kind: KindText, Mime: "text/plain; charset=utf-8", MaxBytes: 100 * miB}
	}
}

// MediaTypeForPath maps a path's lower-cased extension to its media type. Unknown extensions are kind file.
func MediaTypeForPath(p string) MediaType {
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(p, `\`, "/")))
	if mt, ok := mediaByExt[ext]; ok {
		mt.ext = ext
		return mt
	}
	return MediaType{Kind: KindFile, Mime: "application/octet-stream", MaxBytes: 100 * miB, ext: ext}
}

// MatchesContent reports whether head (the first 512 bytes of a file) fits the type's extension.
func (mt MediaType) MatchesContent(head []byte) bool {
	sniff := http.DetectContentType(head)
	switch mt.ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return sniff == mt.Mime
	case ".svg":
		return strings.HasPrefix(sniff, "text/")
	case ".mp4", ".m4a":
		return hasBox(head)
	case ".mov":
		return hasBox(head, "ftyp", "moov", "mdat", "wide", "free", "skip")
	case ".webm":
		return sniff == "video/webm"
	case ".mp3":
		return bytes.HasPrefix(head, []byte("ID3")) || (len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0)
	case ".wav":
		return sniff == "audio/wave"
	case ".ogg":
		return sniff == "application/ogg"
	case ".pdf":
		return sniff == "application/pdf"
	}
	if mt.Kind == KindText {
		return strings.HasPrefix(sniff, "text/")
	}
	return true
}

// hasBox checks the ISO box type at bytes 4-8; with no names it requires "ftyp".
func hasBox(head []byte, names ...string) bool {
	if len(head) < 8 {
		return false
	}
	if len(names) == 0 {
		names = []string{"ftyp"}
	}
	box := string(head[4:8])
	for _, n := range names {
		if box == n {
			return true
		}
	}
	return false
}
