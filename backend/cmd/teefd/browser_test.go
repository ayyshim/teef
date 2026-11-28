package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/browser"
)

func TestBrowserSummary(t *testing.T) {
	t.Setenv("TEEF_CHROMIUM_PATH", "")
	dataDir := t.TempDir()
	inst := browser.NewInstaller(dataDir)
	if got := browserSummary(inst); !strings.Contains(got, "not downloaded yet") {
		t.Fatalf("empty cache summary = %q", got)
	}

	if err := os.MkdirAll(inst.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	partial := filepath.Join(inst.Dir, "download-123.zip")
	if err := os.WriteFile(partial, make([]byte, 3<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := browserSummary(inst); got != "downloading Chromium now (3 MB so far)" {
		t.Fatalf("in-progress summary = %q", got)
	}
	old := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(partial, old, old); err != nil {
		t.Fatal(err)
	}
	if got := browserSummary(inst); !strings.Contains(got, "not downloaded yet") {
		t.Fatalf("stale partial download treated as in progress: %q", got)
	}

	bin := filepath.Join(inst.Dir, "9.9.9-mac-arm64", "chrome-headless-shell")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	meta := `{"version":"9.9.9","platform":"mac-arm64","binary":"9.9.9-mac-arm64/chrome-headless-shell","installedAt":"2026-11-28T12:00:00Z"}`
	if err := os.WriteFile(filepath.Join(inst.Dir, "current.json"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := browserSummary(inst); !strings.HasPrefix(got, "Chromium 9.9.9 ready") {
		t.Fatalf("installed summary = %q", got)
	}

	t.Setenv("TEEF_CHROMIUM_PATH", "/opt/chromium")
	if got := browserSummary(browser.NewInstaller(dataDir)); got != "using TEEF_CHROMIUM_PATH (/opt/chromium)" {
		t.Fatalf("override summary = %q", got)
	}
}

func TestBrowserStateLabel(t *testing.T) {
	cases := map[string]browser.SessionInfo{
		"starting (downloading or launching Chromium)": {State: "starting"},
		"agent in control":    {State: "agent"},
		"needs you: 2FA code": {State: "awaiting_operator", Reason: "2FA code"},
		"you are in control":  {State: "operator"},
		"error: no network":   {State: "error", Error: "no network"},
	}
	for want, s := range cases {
		if got := browserStateLabel(s); got != want {
			t.Fatalf("label(%+v) = %q, want %q", s, got, want)
		}
	}
}
