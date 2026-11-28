package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

const e2ePage = `<!doctype html><html><head><title>Teef E2E</title></head><body>
<input id="name"><button id="go" onclick="document.getElementById('out').textContent='hello '+document.getElementById('name').value">Go</button>
<p id="out"></p></body></html>`

// realChromium downloads (once) and returns Chrome for Testing headless-shell.
// Opt in with TEEF_BROWSER_E2E=1; TEEF_BROWSER_CACHE overrides the cache dir.
func realChromium(t *testing.T) string {
	t.Helper()
	if os.Getenv("TEEF_BROWSER_E2E") != "1" {
		t.Skip("set TEEF_BROWSER_E2E=1 to run against a real Chromium (downloads ~100MB once)")
	}
	dir := os.Getenv("TEEF_BROWSER_CACHE")
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		dir = filepath.Join(base, "teef-browser-e2e")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	bin, err := (&Installer{Dir: dir}).Ensure(ctx)
	if err != nil {
		t.Fatalf("install chromium: %v", err)
	}
	return bin
}

func TestChromeDriverEndToEnd(t *testing.T) {
	bin := realChromium(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(e2ePage))
	}))
	defer srv.Close()

	ctx := context.Background()
	d, err := NewChromeDriver(ctx, bin, filepath.Join(t.TempDir(), "profile"))
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer d.Close()

	p, err := d.Navigate(ctx, srv.URL)
	if err != nil || p.Title != "Teef E2E" {
		t.Fatalf("navigate = %+v, %v", p, err)
	}
	if _, err := d.Navigate(ctx, "file:///etc/passwd"); err == nil {
		t.Fatal("file: url was allowed")
	}
	if err := d.Type(ctx, "#name", "teef", true); err != nil {
		t.Fatalf("type: %v", err)
	}
	if err := d.Click(ctx, "#go"); err != nil {
		t.Fatalf("click: %v", err)
	}
	if txt, err := d.Text(ctx, "#out"); err != nil || txt != "hello teef" {
		t.Fatalf("text = %q, %v", txt, err)
	}
	if v, err := d.Eval(ctx, "1+1"); err != nil || string(v) != "2" {
		t.Fatalf("eval = %s, %v", v, err)
	}
	if html, err := d.DOM(ctx, "#out"); err != nil || !bytes.Contains([]byte(html), []byte("hello teef")) {
		t.Fatalf("dom = %q, %v", html, err)
	}
	shot, err := d.Screenshot(ctx, false)
	if err != nil || !bytes.HasPrefix(shot, []byte("\x89PNG")) {
		t.Fatalf("screenshot: %d bytes, %v", len(shot), err)
	}
	if err := d.SetViewport(ctx, 1440, 900); err != nil {
		t.Fatalf("viewport: %v", err)
	}
	shot, err = d.Screenshot(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(shot)); err != nil || cfg.Width != 1440 || cfg.Height != 900 {
		t.Fatalf("viewport screenshot = %+v, %v; want 1440x900", cfg, err)
	}
	full, err := d.Screenshot(ctx, true)
	if err != nil || !bytes.HasPrefix(full, []byte("\x89PNG")) {
		t.Fatalf("full-page screenshot is not a PNG: %d bytes, %v", len(full), err)
	}

	frames := make(chan protocol.BrowserFramePayload, 16)
	if err := d.StartScreencast(func(f protocol.BrowserFramePayload) {
		select {
		case frames <- f:
		default:
		}
	}); err != nil {
		t.Fatalf("screencast: %v", err)
	}
	// Operator keystrokes go through Input; they also make the page repaint.
	if _, err := d.Eval(ctx, "document.getElementById('name').value='';document.getElementById('name').focus()"); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []protocol.BrowserInput{
		{Type: "keyDown", Key: "x", Code: "KeyX", Text: "x"},
		{Type: "keyUp", Key: "x", Code: "KeyX"},
	} {
		if err := d.Input(ctx, ev); err != nil {
			t.Fatalf("input %s: %v", ev.Type, err)
		}
	}
	if v, err := d.Eval(ctx, "document.getElementById('name').value"); err != nil || string(v) != `"x"` {
		t.Fatalf("value after key input = %s, %v", v, err)
	}
	// Keys that type no text need their virtual key code to act.
	for _, ev := range []protocol.BrowserInput{
		{Type: "keyDown", Key: "Backspace", Code: "Backspace", KeyCode: 8},
		{Type: "keyUp", Key: "Backspace", Code: "Backspace", KeyCode: 8},
	} {
		if err := d.Input(ctx, ev); err != nil {
			t.Fatalf("input %s: %v", ev.Type, err)
		}
	}
	if v, err := d.Eval(ctx, "document.getElementById('name').value"); err != nil || string(v) != `""` {
		t.Fatalf("value after backspace = %s, %v", v, err)
	}
	select {
	case f := <-frames:
		jpg, err := base64.StdEncoding.DecodeString(f.Data)
		if err != nil || !bytes.HasPrefix(jpg, []byte{0xFF, 0xD8}) || f.Width == 0 {
			t.Fatalf("bad frame: %d bytes, %dx%d, %v", len(jpg), f.Width, f.Height, err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no screencast frame")
	}
	if err := d.StopScreencast(); err != nil {
		t.Fatalf("stop screencast: %v", err)
	}

	d.Close()
	if d.Alive() {
		t.Fatal("driver alive after Close")
	}
	if _, err := d.Page(ctx); err != errBrowserGone {
		t.Fatalf("page after close = %v, want errBrowserGone", err)
	}
}
