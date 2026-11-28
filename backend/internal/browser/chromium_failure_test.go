package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// flakyCfT serves the manifest, then answers the archive with failStatus until fail is cleared.
func flakyCfT(t *testing.T, archive []byte, manifestStatus int, fail *atomic.Bool) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest.json":
			if manifestStatus != http.StatusOK {
				w.WriteHeader(manifestStatus)
				return
			}
			_, _ = w.Write([]byte(`{"channels":{"Stable":{"version":"1.2.3.4","downloads":{"chrome-headless-shell":[{"platform":"linux64","url":"` + srv.URL + `/hs.zip"}]}}}}`))
		case "/hs.zip":
			if fail.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func assertDirEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("leftover after failed install: %s", e.Name())
	}
}

func TestInstallerDownloadFailureIsCleanAndRetryable(t *testing.T) {
	archive := buildZip(t, map[string]string{"chrome-headless-shell-linux64/" + binName(): "bin"})
	var fail atomic.Bool
	fail.Store(true)
	srv := flakyCfT(t, archive, http.StatusOK, &fail)
	dir := t.TempDir()
	inst := newTestInstaller(dir, srv)

	_, err := inst.Ensure(context.Background())
	if err == nil || !strings.Contains(err.Error(), "download chromium: HTTP 500") {
		t.Fatalf("err = %v, want download HTTP 500", err)
	}
	assertDirEmpty(t, dir)

	// The same installer recovers once the server does; no poisoned cache.
	fail.Store(false)
	if _, err := inst.Ensure(context.Background()); err != nil {
		t.Fatalf("retry: %v", err)
	}
}

func TestInstallerManifestFailure(t *testing.T) {
	var fail atomic.Bool
	srv := flakyCfT(t, nil, http.StatusServiceUnavailable, &fail)
	dir := t.TempDir()
	_, err := newTestInstaller(dir, srv).Ensure(context.Background())
	if err == nil || !strings.Contains(err.Error(), "manifest: HTTP 503") {
		t.Fatalf("err = %v, want manifest HTTP 503", err)
	}
	assertDirEmpty(t, dir)
}

func TestInstallerUnreachableServer(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	inst := &Installer{Dir: t.TempDir(), ManifestURL: url + "/manifest.json", Platform: "linux64"}
	if _, err := inst.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "fetch chrome-for-testing manifest") {
		t.Fatalf("err = %v, want manifest fetch error", err)
	}
}

func TestInstallerCorruptArchive(t *testing.T) {
	var fail atomic.Bool
	srv := flakyCfT(t, []byte("not a zip"), http.StatusOK, &fail)
	dir := t.TempDir()
	_, err := newTestInstaller(dir, srv).Ensure(context.Background())
	if err == nil || !strings.Contains(err.Error(), "extract chromium") {
		t.Fatalf("err = %v, want extract error", err)
	}
	assertDirEmpty(t, dir)
}

func TestInstallerChecksumMismatchLeavesNoCache(t *testing.T) {
	archive := buildZip(t, map[string]string{"chrome-headless-shell-linux64/" + binName(): "bin"})
	var fail atomic.Bool
	srv := flakyCfT(t, archive, http.StatusOK, &fail)
	dir := t.TempDir()
	inst := newTestInstaller(dir, srv)
	inst.ExpectedSHA256 = strings.Repeat("0", 64)
	if _, err := inst.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err = %v, want checksum mismatch", err)
	}
	assertDirEmpty(t, dir)
}

func TestInstallerCanceledContext(t *testing.T) {
	archive := buildZip(t, map[string]string{"chrome-headless-shell-linux64/" + binName(): "bin"})
	var fail atomic.Bool
	srv := flakyCfT(t, archive, http.StatusOK, &fail)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newTestInstaller(t.TempDir(), srv).Ensure(ctx); err == nil {
		t.Fatal("want error for canceled context")
	}
}
