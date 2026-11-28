package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ayyshim/teef/backend/internal/daemon"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

type imageEnv struct {
	srv      *httptest.Server
	st       *store.Store
	deviceID string
	token    string
	root     string
	outside  string
}

// newImageEnv starts a hub and registers a paired device (not yet connected).
func newImageEnv(t *testing.T, authRequired bool) *imageEnv {
	t.Helper()
	st, err := store.New(context.Background(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	hub := ws.NewHub()
	srv := NewServer(Config{PublicURL: "http://localhost", AuthRequired: authRequired, SimMode: true}, st, hub, scheduler.New(st, hub, false))
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	pt, err := st.CreatePairingToken("user-1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	dev, token, err := st.ExchangePairingToken(pt.Code, domain.ClientDevice{Name: "mac"})
	if err != nil {
		t.Fatal(err)
	}
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	env := &imageEnv{srv: ts, st: st, deviceID: dev.ID, token: token, root: filepath.Join(tmp, "shared"), outside: filepath.Join(tmp, "secret")}
	for _, d := range []string{env.root, env.outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return env
}

// connectDevice dials /ws/device and answers READ_IMAGE_REQ with daemon.ReadImage.
func (e *imageEnv) connectDevice(t *testing.T) {
	t.Helper()
	sb, err := daemon.NewSandbox([]string{e.root})
	if err != nil {
		t.Fatal(err)
	}
	u := "ws" + strings.TrimPrefix(e.srv.URL, "http") + "/ws/device?token=" + url.QueryEscape(e.token)
	conn, _, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		for {
			var f protocol.DeviceFrame
			if err := conn.ReadJSON(&f); err != nil {
				return
			}
			if f.Type != protocol.FrameReadImageReq {
				continue
			}
			var req protocol.ReadImageReqPayload
			_ = json.Unmarshal(f.Payload, &req)
			reply, _ := protocol.NewDeviceFrame(protocol.FrameReadImageRes, e.deviceID, "", "", "", daemon.ReadImage(sb, req))
			reply.RequestID = f.RequestID
			_ = conn.WriteJSON(reply)
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for !hubConnected(e, t) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
}

// hubConnected probes the endpoint: anything but 503 means the hub sees the device.
func hubConnected(e *imageEnv, t *testing.T) bool {
	resp, err := http.Get(e.url("/nope.png"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode != http.StatusServiceUnavailable
}

func (e *imageEnv) url(p string) string {
	return e.srv.URL + "/api/devices/" + e.deviceID + "/files/raw?path=" + url.QueryEscape(p)
}

func testPNG(t *testing.T, pad int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return append(buf.Bytes(), make([]byte, pad)...) // trailing bytes keep the PNG signature valid
}

func get(t *testing.T, target string, hdr ...string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, target, nil)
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

func TestDeviceImageServesSharedFolderImage(t *testing.T) {
	e := newImageEnv(t, false)
	e.connectDevice(t)
	want := testPNG(t, 2*1024*1024+123) // spans three chunks
	p := filepath.Join(e.root, "shot.png")
	_ = os.WriteFile(p, want, 0o644)

	resp, body := get(t, e.url(p))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if !bytes.Equal(body, want) {
		t.Fatalf("body differs: got %d bytes, want %d", len(body), len(want))
	}
	for k, v := range map[string]string{
		"Content-Type":            "image/png",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "sandbox",
		"Cache-Control":           "private, no-cache",
	} {
		if got := resp.Header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Disposition"), `inline; filename=shot.png`) {
		t.Errorf("Content-Disposition = %q", resp.Header.Get("Content-Disposition"))
	}

	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	resp, body = get(t, e.url(p), "If-None-Match", etag)
	if resp.StatusCode != http.StatusNotModified || len(body) != 0 {
		t.Fatalf("conditional GET = %d with %d bytes", resp.StatusCode, len(body))
	}
}

func TestDeviceImageErrors(t *testing.T) {
	e := newImageEnv(t, false)
	e.connectDevice(t)
	data := testPNG(t, 0)
	_ = os.WriteFile(filepath.Join(e.outside, "secret.png"), data, 0o644)
	_ = os.WriteFile(filepath.Join(e.root, "fake.png"), []byte("plain text"), 0o644)
	_ = os.WriteFile(filepath.Join(e.root, "bin.txt"), append([]byte{0, 1, 2}, make([]byte, 64)...), 0o644)
	_ = os.WriteFile(filepath.Join(e.root, "big.png"), testPNG(t, 20<<20), 0o644)
	_ = os.Symlink(filepath.Join(e.outside, "secret.png"), filepath.Join(e.root, "link.png"))

	tests := []struct {
		name   string
		target string
		want   int
	}{
		{"missing path", e.srv.URL + "/api/devices/" + e.deviceID + "/files/raw", http.StatusBadRequest},
		{"nul byte", e.url("/a\x00.png"), http.StatusBadRequest},
		{"too long path", e.url("/" + strings.Repeat("a", 5000)), http.StatusBadRequest},
		{"unknown device", e.srv.URL + "/api/devices/nope/files/raw?path=/x.png", http.StatusNotFound},
		{"traversal", e.url(e.root + "/../secret/secret.png"), http.StatusForbidden},
		{"outside root", e.url(filepath.Join(e.outside, "secret.png")), http.StatusForbidden},
		{"symlink escape", e.url(filepath.Join(e.root, "link.png")), http.StatusForbidden},
		{"binary renamed txt", e.url(filepath.Join(e.root, "bin.txt")), http.StatusUnsupportedMediaType},
		{"text renamed png", e.url(filepath.Join(e.root, "fake.png")), http.StatusUnsupportedMediaType},
		{"oversize", e.url(filepath.Join(e.root, "big.png")), http.StatusRequestEntityTooLarge},
		{"missing file", e.url(filepath.Join(e.root, "gone.png")), http.StatusNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := get(t, tc.target)
			if resp.StatusCode != tc.want {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tc.want, body)
			}
			if resp.Header.Get("Content-Type") != "application/json" {
				t.Errorf("error Content-Type = %q", resp.Header.Get("Content-Type"))
			}
		})
	}
}

func TestDeviceImageOfflineAndTimeout(t *testing.T) {
	e := newImageEnv(t, false)
	resp, _ := get(t, e.url("/x.png"))
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("offline: status %d, want 503", resp.StatusCode)
	}

	// A device that connects but never answers yields 504.
	old := imageChunkTimeout
	imageChunkTimeout = 100 * time.Millisecond
	t.Cleanup(func() { imageChunkTimeout = old })
	u := "ws" + strings.TrimPrefix(e.srv.URL, "http") + "/ws/device?token=" + url.QueryEscape(e.token)
	conn, _, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		resp, _ = get(t, e.url("/x.png"))
		if resp.StatusCode == http.StatusGatewayTimeout || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("silent device: status %d, want 504", resp.StatusCode)
	}
}

func TestDeviceImageRequiresAuth(t *testing.T) {
	e := newImageEnv(t, true)
	resp, _ := get(t, e.url("/x.png"))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", resp.StatusCode)
	}
}
