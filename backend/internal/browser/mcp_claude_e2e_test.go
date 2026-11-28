package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

// TestClaudeUsesBrowserTools runs a real Claude Code CLI against the MCP server and a real
// Chromium. Opt in with TEEF_BROWSER_E2E=1 TEEF_BROWSER_CLAUDE_E2E=1 (makes one small model call).
func TestClaudeUsesBrowserTools(t *testing.T) {
	if os.Getenv("TEEF_BROWSER_CLAUDE_E2E") != "1" {
		t.Skip("set TEEF_BROWSER_CLAUDE_E2E=1 (and TEEF_BROWSER_E2E=1) to run a real Claude Code session")
	}
	bin := realChromium(t)
	claude, err := exec.LookPath("claude")
	if err != nil {
		t.Skip("claude CLI not installed")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><title>Teef MCP E2E</title><p id="out">secret-4271</p>`))
	}))
	defer srv.Close()

	var mu sync.Mutex
	var states []protocol.BrowserStatus
	profiles := t.TempDir()
	mgr := NewManager(ManagerConfig{
		NewDriver: func(ctx context.Context, id string) (Driver, error) {
			return NewChromeDriver(ctx, bin, filepath.Join(profiles, id))
		},
		Emit: func(frameType, _, _ string, payload any) {
			if st, ok := payload.(protocol.BrowserStatus); ok && frameType == protocol.FrameBrowserState {
				mu.Lock()
				states = append(states, st)
				mu.Unlock()
			}
		},
	})
	mcp := NewMCPServer(mgr)
	defer mcp.Close()
	defer mgr.CloseAll()
	cfg, err := mcp.Attach("job-e2e", "ws-e2e", "pod-e2e")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, claude, "-p", "--output-format", "text", "--model", "haiku",
		"--strict-mcp-config", "--no-chrome", "--permission-mode", "bypassPermissions", "--mcp-config", cfg)
	cmd.Stdin = strings.NewReader("Use the teef-browser navigate tool to open " + srv.URL +
		" and then its read tool with selector #out. Reply with exactly the text you read and nothing else.")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("claude: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "secret-4271") {
		t.Fatalf("claude did not read the page through the browser tools:\n%s", out)
	}
	mu.Lock()
	defer mu.Unlock()
	sawPage := false
	for _, st := range states {
		if st.State == protocol.BrowserStateAgent && strings.HasPrefix(st.URL, srv.URL) {
			sawPage = true
		}
	}
	if !sawPage {
		t.Fatalf("no agent state with the page URL was reported: %+v", states)
	}
}
