package browser

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func fakeArchive(t *testing.T, platform string, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		hdr.SetMode(0o755)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newTestManager(t *testing.T, archive []byte, sum string) (*Manager, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(archive)
	}))
	t.Cleanup(srv.Close)
	platform, err := Platform()
	if err != nil {
		t.Skip("unsupported platform")
	}
	m := &Manager{
		Dir:     t.TempDir(),
		Version: "1.2.3",
		Downloads: map[string]Download{
			platform: {URL: srv.URL + "/chrome.zip", SHA256: sum},
		},
		Client: srv.Client(),
	}
	return m, &hits
}

func TestEnsureDownloadsVerifiesAndCaches(t *testing.T) {
	platform, err := Platform()
	if err != nil {
		t.Skip("unsupported platform")
	}
	bin := "chrome-headless-shell-" + platform + "/" + execName()
	archive := fakeArchive(t, platform, map[string]string{bin: "#!/bin/sh\n"})
	sum := sha256.Sum256(archive)
	m, hits := newTestManager(t, archive, hex.EncodeToString(sum[:]))

	path, err := m.Ensure(context.Background())
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("binary missing: %v", err)
	}
	if !strings.HasPrefix(path, m.Dir) {
		t.Fatalf("binary %q not under cache dir %q", path, m.Dir)
	}
	if _, err := m.Ensure(context.Background()); err != nil {
		t.Fatalf("second Ensure: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected one download, got %d", hits.Load())
	}
}

func TestEnsureRejectsChecksumMismatch(t *testing.T) {
	platform, err := Platform()
	if err != nil {
		t.Skip("unsupported platform")
	}
	archive := fakeArchive(t, platform, map[string]string{"x/" + execName(): "x"})
	m, _ := newTestManager(t, archive, strings.Repeat("0", 64))
	m.retries = 1

	if _, err := m.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("expected checksum error, got %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(m.Dir, "chromium"))
	for _, e := range entries {
		t.Fatalf("mismatched download left artifact %q", e.Name())
	}
}

func TestEnsureRejectsZipSlip(t *testing.T) {
	platform, err := Platform()
	if err != nil {
		t.Skip("unsupported platform")
	}
	archive := fakeArchive(t, platform, map[string]string{"../evil": "x"})
	sum := sha256.Sum256(archive)
	m, _ := newTestManager(t, archive, hex.EncodeToString(sum[:]))
	m.retries = 1

	if _, err := m.Ensure(context.Background()); err == nil {
		t.Fatal("expected error for path traversal entry")
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "chromium", "evil")); err == nil {
		t.Fatal("traversal entry was extracted")
	}
}

func TestEnsureHonorsPathOverride(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "my-chrome")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEEF_CHROMIUM_PATH", bin)
	m := &Manager{Dir: t.TempDir()}
	got, err := m.Ensure(context.Background())
	if err != nil || got != bin {
		t.Fatalf("got %q, %v", got, err)
	}
}

// TestEnsureRealDownload fetches the pinned build from Google. Opt-in only.
func TestEnsureRealDownload(t *testing.T) {
	if os.Getenv("TEEF_BROWSER_E2E") == "" {
		t.Skip("set TEEF_BROWSER_E2E=1 to download the real Chromium build")
	}
	m := NewManager(t.TempDir())
	path, err := m.Ensure(context.Background())
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("binary not executable: %v", err)
	}
}
