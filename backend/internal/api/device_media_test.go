package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func mp4Bytes(n int) []byte {
	head := append([]byte{0, 0, 0, 0x18}, []byte("ftypisom\x00\x00\x02\x00isomiso2")...)
	body := make([]byte, n)
	for i := range body {
		body[i] = byte(i % 251)
	}
	return append(head, body...)
}

func do(t *testing.T, method, target string, hdr ...string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, target, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, body
}

func TestDeviceMediaKindsAndHeaders(t *testing.T) {
	e := newImageEnv(t, false)
	e.connectDevice(t)
	files := map[string][]byte{
		"vector.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`),
		"clip.mp4":   mp4Bytes(100),
		"raw.mp3":    {0xFF, 0xFB, 0x90, 0x00, 1, 2, 3},
		"doc.pdf":    []byte("%PDF-1.7\n%%EOF"),
		"page.html":  []byte("<script>alert(1)</script>"),
		"data.json":  []byte(`{"a":1}`),
		"Makefile":   []byte("all:\n"),
		"blob.bin":   {0, 1, 2, 3},
		"ünï.txt":    []byte("unicode name"),
	}
	for name, data := range files {
		_ = os.WriteFile(filepath.Join(e.root, name), data, 0o644)
	}
	const sandbox = "sandbox"
	tests := []struct {
		name, query, mime, csp, dispPrefix string
	}{
		{"vector.svg", "", "image/svg+xml", svgCSP, "inline"},
		{"clip.mp4", "", "video/mp4", sandbox, "inline"},
		{"raw.mp3", "", "audio/mpeg", sandbox, "inline"},
		{"doc.pdf", "", "application/pdf", sandbox, "inline"},
		{"page.html", "", "text/plain; charset=utf-8", sandbox, "inline"}, // never text/html
		{"data.json", "", "text/plain; charset=utf-8", sandbox, "inline"}, // never application/json
		{"Makefile", "", "application/octet-stream", sandbox, "attachment"},
		{"blob.bin", "", "application/octet-stream", sandbox, "attachment"},
		{"clip.mp4", "&download=1", "video/mp4", sandbox, "attachment"},
		{"ünï.txt", "", "text/plain; charset=utf-8", sandbox, "inline; filename*=utf-8''%C3%BCn%C3%AF.txt"},
	}
	for _, tc := range tests {
		t.Run(tc.name+tc.query, func(t *testing.T) {
			resp, body := do(t, http.MethodGet, e.url(filepath.Join(e.root, tc.name))+tc.query)
			if resp.StatusCode != http.StatusOK || !bytes.Equal(body, files[tc.name]) {
				t.Fatalf("status %d, %d bytes", resp.StatusCode, len(body))
			}
			if got := resp.Header.Get("Content-Type"); got != tc.mime {
				t.Errorf("Content-Type = %q, want %q", got, tc.mime)
			}
			if got := resp.Header.Get("Content-Security-Policy"); got != tc.csp {
				t.Errorf("CSP = %q, want %q", got, tc.csp)
			}
			if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("nosniff = %q", got)
			}
			if got := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(got, tc.dispPrefix) {
				t.Errorf("Content-Disposition = %q, want prefix %q", got, tc.dispPrefix)
			}
			if resp.Header.Get("Accept-Ranges") != "bytes" {
				t.Errorf("Accept-Ranges = %q", resp.Header.Get("Accept-Ranges"))
			}
		})
	}
}

func TestDeviceMediaRange(t *testing.T) {
	e := newImageEnv(t, false)
	e.connectDevice(t)
	data := mp4Bytes(3<<20 + 77) // spans four chunks
	p := filepath.Join(e.root, "clip.mp4")
	_ = os.WriteFile(p, data, 0o644)
	total := len(data)
	empty := filepath.Join(e.root, "empty.txt")
	_ = os.WriteFile(empty, nil, 0o644)

	tests := []struct {
		name, rng, target string
		status            int
		from, to          int // inclusive, for 200/206 bodies
		contentRange      string
	}{
		{"whole file", "", p, 200, 0, total - 1, ""},
		{"first bytes", "bytes=2-5", p, 206, 2, 5, "bytes 2-5/" + strconv.Itoa(total)},
		{"open ended", "bytes=" + strconv.Itoa(total-10) + "-", p, 206, total - 10, total - 1, "bytes " + strconv.Itoa(total-10) + "-" + strconv.Itoa(total-1) + "/" + strconv.Itoa(total)},
		{"suffix", "bytes=-3", p, 206, total - 3, total - 1, "bytes " + strconv.Itoa(total-3) + "-" + strconv.Itoa(total-1) + "/" + strconv.Itoa(total)},
		{"across chunks", "bytes=1048000-2200000", p, 206, 1048000, 2200000, "bytes 1048000-2200000/" + strconv.Itoa(total)},
		{"past the end", "bytes=" + strconv.Itoa(total+20) + "-", p, 416, 0, -1, "bytes */" + strconv.Itoa(total)},
		{"multi range falls back to whole file", "bytes=0-1,5-6", p, 200, 0, total - 1, ""},
		{"range on empty file", "bytes=0-4", empty, 200, 0, -1, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var hdr []string
			if tc.rng != "" {
				hdr = []string{"Range", tc.rng}
			}
			resp, body := do(t, http.MethodGet, e.url(tc.target), hdr...)
			if resp.StatusCode != tc.status {
				t.Fatalf("status %d, want %d: %.80s", resp.StatusCode, tc.status, body)
			}
			if got := resp.Header.Get("Content-Range"); got != tc.contentRange {
				t.Errorf("Content-Range = %q, want %q", got, tc.contentRange)
			}
			if tc.status == 416 {
				return
			}
			if want := data[tc.from : tc.to+1]; tc.target == p && !bytes.Equal(body, want) {
				t.Fatalf("body is %d bytes, want %d", len(body), len(want))
			}
			if tc.target == empty && len(body) != 0 {
				t.Fatalf("empty file returned %d bytes", len(body))
			}
		})
	}
}

func TestDeviceMediaConditionalAndHead(t *testing.T) {
	e := newImageEnv(t, false)
	e.connectDevice(t)
	data := mp4Bytes(5000)
	p := filepath.Join(e.root, "clip.mp4")
	_ = os.WriteFile(p, data, 0o644)

	resp, _ := do(t, http.MethodHead, e.url(p))
	etag := resp.Header.Get("ETag")
	if resp.StatusCode != 200 || etag == "" || resp.Header.Get("Content-Length") != strconv.Itoa(len(data)) {
		t.Fatalf("HEAD: %d etag=%q length=%q", resp.StatusCode, etag, resp.Header.Get("Content-Length"))
	}
	if _, body := do(t, http.MethodHead, e.url(p)); len(body) != 0 {
		t.Fatal("HEAD returned a body")
	}
	if resp, _ := do(t, http.MethodGet, e.url(p), "If-None-Match", etag); resp.StatusCode != http.StatusNotModified {
		t.Fatalf("If-None-Match: %d", resp.StatusCode)
	}
	// If-Range with a stale validator ignores the Range and sends the whole file.
	resp, body := do(t, http.MethodGet, e.url(p), "Range", "bytes=0-9", "If-Range", `"stale"`)
	if resp.StatusCode != 200 || len(body) != len(data) {
		t.Fatalf("stale If-Range: %d with %d bytes", resp.StatusCode, len(body))
	}
	resp, body = do(t, http.MethodGet, e.url(p), "Range", "bytes=0-9", "If-Range", etag)
	if resp.StatusCode != 206 || len(body) != 10 {
		t.Fatalf("matching If-Range: %d with %d bytes", resp.StatusCode, len(body))
	}
	// HEAD maps errors to a status with no body.
	if resp, body := do(t, http.MethodHead, e.url(filepath.Join(e.root, "gone.mp4"))); resp.StatusCode != 404 || len(body) != 0 {
		t.Fatalf("HEAD missing: %d", resp.StatusCode)
	}
}

func TestDeviceMediaRejects(t *testing.T) {
	e := newImageEnv(t, false)
	e.connectDevice(t)
	secret := []byte("secret text")
	_ = os.WriteFile(filepath.Join(e.outside, "secret.txt"), secret, 0o644)
	_ = os.WriteFile(filepath.Join(e.outside, "secret.mp4"), mp4Bytes(10), 0o644)
	_ = os.WriteFile(filepath.Join(e.root, "disguised.mp4"), []byte("this is not a video"), 0o644)
	_ = os.WriteFile(filepath.Join(e.root, "disguised.pdf"), testPNG(t, 0), 0o644)
	_ = os.WriteFile(filepath.Join(e.root, "script.png"), []byte("<script>alert(1)</script>"), 0o644)
	_ = os.WriteFile(filepath.Join(e.root, "real.txt"), []byte("hello"), 0o644)
	_ = os.WriteFile(filepath.Join(e.root, "bigsvg.svg"), append([]byte("<svg>"), make([]byte, 5<<20)...), 0o644)
	_ = os.Symlink(filepath.Join(e.outside, "secret.txt"), filepath.Join(e.root, "link.txt"))
	_ = os.Symlink(filepath.Join(e.outside, "secret.mp4"), filepath.Join(e.root, "link.mp4"))
	_ = os.Symlink(filepath.Join(e.root, "real.txt"), filepath.Join(e.root, "retyped.png")) // target type differs
	_ = os.Symlink(e.outside, filepath.Join(e.root, "dirlink"))
	_ = os.Mkdir(filepath.Join(e.root, "folder.mp4"), 0o755)

	tests := []struct {
		name, path string
		want       int
	}{
		{"traversal", e.root + "/../secret/secret.txt", 403},
		{"traversal deep", e.root + "/a/../../secret/secret.mp4", 403},
		{"outside root", filepath.Join(e.outside, "secret.txt"), 403},
		{"system file", "/etc/hosts", 403},
		{"symlink file escape", filepath.Join(e.root, "link.txt"), 403},
		{"symlink video escape", filepath.Join(e.root, "link.mp4"), 403},
		{"symlinked dir escape", filepath.Join(e.root, "dirlink", "secret.txt"), 403},
		{"prefix sibling", e.root + "-evil/x.txt", 403},
		{"video that is text", filepath.Join(e.root, "disguised.mp4"), 415},
		{"pdf that is png", filepath.Join(e.root, "disguised.pdf"), 415},
		{"png that is html", filepath.Join(e.root, "script.png"), 415},
		{"symlink retyped to png", filepath.Join(e.root, "retyped.png"), 415},
		{"directory", filepath.Join(e.root, "folder.mp4"), 415},
		{"oversize svg", filepath.Join(e.root, "bigsvg.svg"), 413},
		{"missing", filepath.Join(e.root, "gone.pdf"), 404},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := do(t, http.MethodGet, e.url(tc.path))
			if resp.StatusCode != tc.want {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tc.want, body)
			}
			if bytes.Contains(body, secret) {
				t.Fatal("response leaked secret content")
			}
			if resp.Header.Get("Content-Type") != "application/json" {
				t.Errorf("error Content-Type = %q", resp.Header.Get("Content-Type"))
			}
		})
	}
	// A Range request must not bypass the checks either.
	if resp, _ := do(t, http.MethodGet, e.url(filepath.Join(e.root, "link.mp4")), "Range", "bytes=0-5"); resp.StatusCode != 403 {
		t.Fatalf("range on symlink escape: %d", resp.StatusCode)
	}
	if resp, _ := do(t, http.MethodGet, e.url(filepath.Join(e.root, "disguised.mp4")), "Range", "bytes=5-9"); resp.StatusCode != 415 {
		t.Fatalf("range on disguised file: %d", resp.StatusCode)
	}
}

func TestDeviceMediaFileChangesMidStream(t *testing.T) {
	e := newImageEnv(t, false)
	e.connectDevice(t)
	p := filepath.Join(e.root, "clip.mp4")
	data := mp4Bytes(16 << 20) // too big for socket buffers to absorb, so later chunks are fetched after the change
	_ = os.WriteFile(p, data, 0o644)

	req, _ := http.NewRequest(http.MethodGet, e.url(p), nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	// Headers are out and the first chunk is buffered; change the file before the rest is read.
	first := make([]byte, 1024)
	if _, err := io.ReadFull(resp.Body, first); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	_ = os.WriteFile(p, mp4Bytes(16<<20+1), 0o644)
	rest, err := io.ReadAll(resp.Body)
	if err == nil && len(first)+len(rest) == len(data) {
		t.Fatal("changed file was streamed to the end without an error")
	}
}

func TestChunkSlotsLimitPerDevice(t *testing.T) {
	ctx := t.Context()
	var releases []func()
	for i := 0; i < maxChunksInFlight; i++ {
		rel, err := acquireChunkSlot(ctx, "dev-slots")
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, rel)
	}
	// Another device is not affected.
	rel, err := acquireChunkSlot(ctx, "dev-other")
	if err != nil {
		t.Fatal(err)
	}
	rel()
	// The next slot for the same device waits until its context ends.
	wctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := acquireChunkSlot(wctx, "dev-slots"); err == nil {
		t.Fatal("acquired a slot beyond the limit")
	}
	releases[0]()
	if rel, err := acquireChunkSlot(ctx, "dev-slots"); err != nil {
		t.Fatalf("slot not freed: %v", err)
	} else {
		rel()
	}
}
