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
	}, nil); err != nil {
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

const popupOpener = `<!doctype html><html><head><title>Opener</title></head><body>
<p id="status">waiting</p>
<a id="blank" href="/popup" target="_blank">blank</a>
<button id="open" onclick="window.__w=window.open('/popup','signin','width=480,height=600')">open</button>
<script>window.addEventListener('message',function(e){document.getElementById('status').textContent='popup said: '+e.data})</script>
</body></html>`

const popupPage = `<!doctype html><html><head><title>Popup</title></head><body>
<input id="code"><button id="ok" onclick="if(window.opener)window.opener.postMessage('signed-in:'+document.getElementById('code').value,'*');window.close()">ok</button>
<button id="nested" onclick="window.open('/nested')">nested</button>
</body></html>`

const nestedPage = `<!doctype html><html><head><title>Nested</title></head><body><button id="close" onclick="window.close()">close</button></body></html>`

func waitPage(t *testing.T, d Driver, title string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		p, err := d.Page(context.Background())
		if err == nil && p.Title == title {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("page = %+v, %v; want title %q", p, err, title)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestChromeDriverFollowsPopups(t *testing.T) {
	bin := realChromium(t)
	mux := http.NewServeMux()
	page := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(body))
		}
	}
	mux.HandleFunc("/", page(popupOpener))
	mux.HandleFunc("/popup", page(popupPage))
	mux.HandleFunc("/nested", page(nestedPage))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx := context.Background()
	d, err := NewChromeDriver(ctx, bin, filepath.Join(t.TempDir(), "profile"))
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer d.Close()

	frames := make(chan protocol.BrowserFramePayload, 64)
	changes := make(chan struct{}, 16)
	if err := d.StartScreencast(func(f protocol.BrowserFramePayload) {
		select {
		case frames <- f:
		default:
		}
	}, func() {
		select {
		case changes <- struct{}{}:
		default:
		}
	}); err != nil {
		t.Fatalf("screencast: %v", err)
	}
	drain := func() {
		for {
			select {
			case <-frames:
			default:
				return
			}
		}
	}
	frameAfterSwitch := func(what string) {
		t.Helper()
		drain()
		// A repaint makes Chromium send a frame from the tab being cast.
		_, _ = d.Eval(ctx, "document.body.style.background='#'+Math.floor(Math.random()*0xffffff).toString(16)")
		select {
		case <-frames:
		case <-time.After(10 * time.Second):
			t.Fatalf("no screencast frame after %s", what)
		}
	}

	if _, err := d.Navigate(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}

	for _, sel := range []string{"#open", "#blank"} {
		if err := d.Click(ctx, sel); err != nil {
			t.Fatalf("click %s: %v", sel, err)
		}
		waitPage(t, d, "Popup")
		select {
		case <-changes:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: no tab-change callback", sel)
		}
		if err := d.Type(ctx, "#code", "42", true); err != nil {
			t.Fatalf("%s: type in popup: %v", sel, err)
		}
		frameAfterSwitch("popup " + sel)
		// The popup closes itself; the browser must survive and the opener is back.
		if err := d.Click(ctx, "#ok"); err != nil {
			t.Fatalf("%s: click in popup: %v", sel, err)
		}
		waitPage(t, d, "Opener")
		if !d.Alive() {
			t.Fatalf("%s: browser marked dead after the popup closed", sel)
		}
		frameAfterSwitch("popup close " + sel)
		if sel == "#open" {
			// window.open keeps window.opener, so the sign-in handoff works.
			if txt, err := d.Text(ctx, "#status"); err != nil || txt != "popup said: signed-in:42" {
				t.Fatalf("opener status = %q, %v", txt, err)
			}
		}
	}

	// A popup opened by a popup is adopted; closing it returns to the first popup.
	if err := d.Click(ctx, "#open"); err != nil {
		t.Fatal(err)
	}
	waitPage(t, d, "Popup")
	if err := d.Click(ctx, "#nested"); err != nil {
		t.Fatal(err)
	}
	waitPage(t, d, "Nested")
	if err := d.Click(ctx, "#close"); err != nil {
		t.Fatalf("close nested: %v", err)
	}
	waitPage(t, d, "Popup")
	if err := d.Click(ctx, "#ok"); err != nil {
		t.Fatal(err)
	}
	waitPage(t, d, "Opener")

	// Operator takeover input reaches the popup too.
	if err := d.Click(ctx, "#open"); err != nil {
		t.Fatal(err)
	}
	waitPage(t, d, "Popup")
	if _, err := d.Eval(ctx, "document.getElementById('code').focus()"); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []protocol.BrowserInput{
		{Type: "keyDown", Key: "z", Code: "KeyZ", Text: "z"},
		{Type: "keyUp", Key: "z", Code: "KeyZ"},
	} {
		if err := d.Input(ctx, ev); err != nil {
			t.Fatalf("input %s: %v", ev.Type, err)
		}
	}
	if v, err := d.Eval(ctx, "document.getElementById('code').value"); err != nil || string(v) != `"z"` {
		t.Fatalf("popup value after takeover keys = %s, %v", v, err)
	}
}
