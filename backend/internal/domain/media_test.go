package domain

import (
	"bytes"
	"testing"
)

func TestMediaTypeForPath(t *testing.T) {
	tests := []struct {
		path, kind, mime string
		max              int64
	}{
		{"/a/b.PNG", KindImage, "image/png", 20 * miB},
		{"/a/b.jpeg", KindImage, "image/jpeg", 20 * miB},
		{"/a/b.webp", KindImage, "image/webp", 20 * miB},
		{"/a/b.svg", KindSVG, "image/svg+xml", 5 * miB},
		{"/a/b.mp4", KindVideo, "video/mp4", giB},
		{"/a/b.mov", KindVideo, "video/quicktime", giB},
		{"/a/b.webm", KindVideo, "video/webm", giB},
		{"/a/b.mp3", KindAudio, "audio/mpeg", giB},
		{"/a/b.wav", KindAudio, "audio/wav", giB},
		{"/a/b.m4a", KindAudio, "audio/mp4", giB},
		{"/a/b.pdf", KindPDF, "application/pdf", 100 * miB},
		{"/a/b.html", KindText, "text/plain; charset=utf-8", 100 * miB},
		{"/a/b.go", KindText, "text/plain; charset=utf-8", 100 * miB},
		{"/a/run.LOG", KindText, "text/plain; charset=utf-8", 100 * miB},
		{"/a/Makefile", KindFile, "application/octet-stream", 100 * miB},
		{"/a/.env", KindFile, "application/octet-stream", 100 * miB},
		{"/a/b.exe", KindFile, "application/octet-stream", 100 * miB},
		{"/a/b.png.exe", KindFile, "application/octet-stream", 100 * miB},
		{`C:\a\b.mp4`, KindVideo, "video/mp4", giB},
	}
	for _, tc := range tests {
		got := MediaTypeForPath(tc.path)
		if got.Kind != tc.kind || got.Mime != tc.mime || got.MaxBytes != tc.max {
			t.Errorf("%s: got %s %s %d", tc.path, got.Kind, got.Mime, got.MaxBytes)
		}
	}
}

func box(name string) []byte {
	return append([]byte{0, 0, 0, 0x18}, append([]byte(name), make([]byte, 20)...)...)
}

func TestMatchesContent(t *testing.T) {
	pngHead := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	tests := []struct {
		name, path string
		head       []byte
		want       bool
	}{
		{"png ok", "a.png", pngHead, true},
		{"png disguised text", "a.png", []byte("hello"), false},
		{"jpg holding png", "a.jpg", pngHead, false},
		{"svg ok", "a.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), true},
		{"svg binary", "a.svg", pngHead, false},
		{"mp4 ok", "a.mp4", box("ftypisom"), true},
		{"mp4 not ftyp", "a.mp4", box("moovxxxx"), false},
		{"m4a ok", "a.m4a", box("ftypM4A "), true},
		{"mov moov", "a.mov", box("moovxxxx"), true},
		{"mov wide", "a.mov", box("widexxxx"), true},
		{"mov junk", "a.mov", box("junkxxxx"), false},
		{"mp4 too short", "a.mp4", []byte("ftyp"), false},
		{"webm ok", "a.webm", []byte{0x1A, 0x45, 0xDF, 0xA3, 0, 0, 0, 0}, true},
		{"webm text", "a.webm", []byte("hello"), false},
		{"mp3 id3", "a.mp3", []byte("ID3\x04\x00"), true},
		{"mp3 raw frame", "a.mp3", []byte{0xFF, 0xFB, 0x90, 0x00}, true},
		{"mp3 text", "a.mp3", []byte("hello"), false},
		{"wav ok", "a.wav", []byte("RIFF\x24\x00\x00\x00WAVEfmt "), true},
		{"wav riff avi", "a.wav", []byte("RIFF\x24\x00\x00\x00AVI LIST"), false},
		{"ogg ok", "a.ogg", []byte("OggS\x00\x02"), true},
		{"pdf ok", "a.pdf", []byte("%PDF-1.7\n"), true},
		{"pdf text", "a.pdf", []byte("hello"), false},
		{"txt ok", "a.txt", []byte("hello \x1b[31mred\x1b[0m"), true},
		{"txt binary", "a.txt", append([]byte{0x00, 0x01, 0x02}, bytes.Repeat([]byte{0xFF}, 40)...), false},
		{"txt empty", "a.txt", nil, true},
		{"svg empty", "a.svg", nil, true},
		{"mp4 empty", "a.mp4", nil, false},
		{"file anything", "a.bin", pngHead, true},
	}
	for _, tc := range tests {
		if got := MediaTypeForPath(tc.path).MatchesContent(tc.head); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}
