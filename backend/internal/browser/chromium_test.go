package browser

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func binName() string {
	if runtime.GOOS == "windows" {
		return headlessShellKey + ".exe"
	}
	return headlessShellKey
}

func buildZip(t *testing.T, entries map[string]string) []byte {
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

// fakeCfT serves a manifest and a zip; it never touches the real network.
func fakeCfT(t *testing.T, archive []byte, downloads *atomic.Int32) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest.json":
			fmt.Fprintf(w, `{"channels":{"Stable":{"version":"1.2.3.4","downloads":{"chrome-headless-shell":[{"platform":"linux64","url":%q},{"platform":"mac-arm64","url":%q}]}}}}`,
				srv.URL+"/hs.zip", srv.URL+"/hs.zip")
		case "/hs.zip":
			downloads.Add(1)
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestInstaller(dir string, srv *httptest.Server) *Installer {
	return &Installer{Dir: dir, ManifestURL: srv.URL + "/manifest.json", Platform: "linux64", Client: srv.Client()}
}

func TestInstallerDownloadsVerifiesAndCaches(t *testing.T) {
	archive := buildZip(t, map[string]string{"chrome-headless-shell-linux64/" + binName(): "#!/bin/sh\necho fake\n"})
	var downloads atomic.Int32
	srv := fakeCfT(t, archive, &downloads)
	dir := t.TempDir()

	inst := newTestInstaller(dir, srv)
	bin, err := inst.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(bin) != binName() {
		t.Fatalf("unexpected binary %s", bin)
	}
	if info, err := os.Stat(bin); err != nil || (runtime.GOOS != "windows" && info.Mode()&0o111 == 0) {
		t.Fatalf("binary missing or not executable: %v", err)
	}

	// A fresh installer (new process) reuses the cache without downloading again.
	bin2, err := newTestInstaller(dir, srv).Ensure(context.Background())
	if err != nil || bin2 != bin {
		t.Fatalf("cache miss: %v %s", err, bin2)
	}
	if n := downloads.Load(); n != 1 {
		t.Fatalf("downloads = %d, want 1", n)
	}
}

func TestInstallerRedownloadsWhenBinaryTampered(t *testing.T) {
	archive := buildZip(t, map[string]string{"chrome-headless-shell-linux64/" + binName(): "original"})
	var downloads atomic.Int32
	srv := fakeCfT(t, archive, &downloads)
	dir := t.TempDir()

	bin, err := newTestInstaller(dir, srv).Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("tampered"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := newTestInstaller(dir, srv).Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := downloads.Load(); n != 2 {
		t.Fatalf("downloads = %d, want 2 (tamper must force re-download)", n)
	}
	got, _ := os.ReadFile(bin)
	if string(got) != "original" {
		t.Fatalf("binary not restored: %q", got)
	}
}

func TestInstallerPinnedChecksum(t *testing.T) {
	archive := buildZip(t, map[string]string{"chrome-headless-shell-linux64/" + binName(): "x"})
	var downloads atomic.Int32
	srv := fakeCfT(t, archive, &downloads)

	bad := newTestInstaller(t.TempDir(), srv)
	bad.ExpectedSHA256 = strings.Repeat("0", 64)
	if _, err := bad.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("want checksum mismatch, got %v", err)
	}

	sum := sha256.Sum256(archive)
	good := newTestInstaller(t.TempDir(), srv)
	good.ExpectedSHA256 = strings.ToUpper(hex.EncodeToString(sum[:]))
	if _, err := good.Ensure(context.Background()); err != nil {
		t.Fatalf("pinned checksum should pass: %v", err)
	}
}

func TestInstallerRejectsZipSlipAndMissingPlatform(t *testing.T) {
	var downloads atomic.Int32
	evil := buildZip(t, map[string]string{"../escape.txt": "x"})
	srv := fakeCfT(t, evil, &downloads)
	dir := t.TempDir()
	if _, err := newTestInstaller(filepath.Join(dir, "cache"), srv).Ensure(context.Background()); err == nil {
		t.Fatal("zip-slip archive must be rejected")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); err == nil {
		t.Fatal("zip-slip wrote outside the cache")
	}

	inst := newTestInstaller(t.TempDir(), srv)
	inst.Platform = "win64"
	if _, err := inst.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "win64") {
		t.Fatalf("want missing platform error, got %v", err)
	}
}

func TestInstallerRejectsUnsafeManifest(t *testing.T) {
	archive := buildZip(t, map[string]string{"chrome-headless-shell-linux64/" + binName(): "bin"})
	cases := []struct{ name, version, url, wantErr string }{
		{"version escapes cache", "../escape", "", "invalid version"},
		{"plain http download", "1.2.3.4", "http://127.0.0.1:1/hs.zip", "non-https"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var srv *httptest.Server
			srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/hs.zip" {
					_, _ = w.Write(archive)
					return
				}
				u := tc.url
				if u == "" {
					u = srv.URL + "/hs.zip"
				}
				fmt.Fprintf(w, `{"channels":{"Stable":{"version":%q,"downloads":{"chrome-headless-shell":[{"platform":"linux64","url":%q}]}}}}`, tc.version, u)
			}))
			defer srv.Close()
			root := t.TempDir()
			_, err := newTestInstaller(filepath.Join(root, "cache"), srv).Ensure(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
			if _, err := os.Stat(filepath.Join(root, "escape-linux64")); err == nil {
				t.Fatal("install escaped the cache dir")
			}
		})
	}
}

func TestInstallerExecPathOverride(t *testing.T) {
	inst := &Installer{ExecPath: "/opt/chromium"}
	if got, err := inst.Ensure(context.Background()); err != nil || got != "/opt/chromium" {
		t.Fatalf("got %q %v", got, err)
	}
}
