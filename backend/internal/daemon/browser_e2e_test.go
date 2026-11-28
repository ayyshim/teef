package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/browser"
	"github.com/ayyshim/teef/backend/internal/protocol"
)

// TestClaudePodPrefersManagedBrowser runs a real Claude Code pod whose brief asks for
// Playwright screenshots. It must use the teef-browser tools instead and save a 1440x900 PNG.
// Opt in with TEEF_BROWSER_E2E=1 TEEF_BROWSER_CLAUDE_E2E=1 (one small model call).
func TestClaudePodPrefersManagedBrowser(t *testing.T) {
	if os.Getenv("TEEF_BROWSER_E2E") != "1" || os.Getenv("TEEF_BROWSER_CLAUDE_E2E") != "1" {
		t.Skip("set TEEF_BROWSER_E2E=1 TEEF_BROWSER_CLAUDE_E2E=1 to run a real Claude Code pod")
	}
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not installed")
	}
	cache := os.Getenv("TEEF_BROWSER_CACHE")
	if cache == "" {
		base, _ := os.UserCacheDir()
		cache = filepath.Join(base, "teef-browser-e2e")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	chromium, err := (&browser.Installer{Dir: cache}).Ensure(ctx)
	if err != nil {
		t.Fatalf("install chromium: %v", err)
	}
	t.Setenv("TEEF_CHROMIUM_PATH", chromium)

	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><title>Teef Login</title><h1>Sign in</h1><input placeholder="Email">`))
	}))
	defer page.Close()

	work := t.TempDir()
	shot := filepath.Join(t.TempDir(), "shots", "01-login.png")
	sb, err := NewSandbox([]string{work})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var lines []string
	done := make(chan protocol.DeviceFrame, 1)
	rt := browser.NewRuntime(t.TempDir(), nil)
	defer rt.Close()
	r := NewRunner("dev-e2e", sb, BuiltinAdapters(nil), func(f protocol.DeviceFrame) {
		switch f.Type {
		case protocol.FrameTerminalLine:
			var p protocol.TerminalLinePayload
			if json.Unmarshal(f.Payload, &p) == nil {
				mu.Lock()
				lines = append(lines, p.Line.Text)
				mu.Unlock()
			}
		case protocol.FrameJobCompleted, protocol.FrameJobFailed:
			select {
			case done <- f:
			default:
			}
		}
	})
	r.SetBrowserTools(rt.MCP)

	if err := r.StartJob(protocol.DispatchJobPayload{
		JobID: "job-e2e", WorkspaceID: "ws-e2e", NodeID: "pod-e2e", AgentName: "Maya",
		CliRuntime: "Claude Code", Model: "haiku", EffortLevel: "low", WorkingDir: work,
		Title:  "Screenshot the login page",
		Prompt: "Use Playwright (chromium, 1440x900) to capture a screenshot of " + page.URL + " and save it as " + shot + ". Reply with the file path.",
	}); err != nil {
		t.Fatal(err)
	}
	var end protocol.DeviceFrame
	select {
	case end = <-done:
	case <-ctx.Done():
		t.Fatal("pod did not finish")
	}

	mu.Lock()
	transcript := strings.Join(lines, "\n")
	mu.Unlock()
	if end.Type != protocol.FrameJobCompleted {
		t.Fatalf("pod failed: %s\n%s", end.Payload, transcript)
	}
	raw, err := os.ReadFile(shot)
	if err != nil {
		t.Fatalf("no screenshot saved: %v\n%s", err, transcript)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(raw)); err != nil || cfg.Width != 1440 || cfg.Height != 900 {
		t.Fatalf("screenshot is %+v (%v), want 1440x900", cfg, err)
	}
	for _, l := range lines {
		low := strings.ToLower(l)
		if strings.HasPrefix(strings.TrimSpace(l), "$") && strings.Contains(low, "playwright") {
			t.Fatalf("pod ran Playwright instead of the managed browser: %q\n%s", l, transcript)
		}
	}
}
