package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

type fakeBrowserTools struct {
	mu       sync.Mutex
	attached []string
	detached []string
}

func (f *fakeBrowserTools) Attach(jobID, workspaceID, nodeID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attached = append(f.attached, jobID+"|"+workspaceID+"|"+nodeID)
	return `{"mcpServers":{"teef-browser":{"type":"http","url":"http://127.0.0.1:1/mcp"}}}`, nil
}

func (f *fakeBrowserTools) Detach(jobID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.detached = append(f.detached, jobID)
}

// A Claude Code job gets the browser tools via --mcp-config and loses them when it exits.
func TestRunnerAttachesBrowserToolsToClaudeJobs(t *testing.T) {
	work := t.TempDir()
	binDir := t.TempDir()
	argsFile := filepath.Join(binDir, "args.txt")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\necho \"MCP_TOOL_TIMEOUT=$MCP_TOOL_TIMEOUT\" >> " + argsFile + "\ncat >/dev/null\n"
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	sb, err := NewSandbox([]string{work})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var frames []protocol.DeviceFrame
	r := NewRunner("dev-test", sb, BuiltinAdapters(nil), func(f protocol.DeviceFrame) {
		mu.Lock()
		frames = append(frames, f)
		mu.Unlock()
	})
	tools := &fakeBrowserTools{}
	r.SetBrowserTools(tools)

	if err := r.StartJob(protocol.DispatchJobPayload{
		JobID: "job-b1", WorkspaceID: "ws-1", NodeID: "pod-b1", AgentName: "Maya",
		CliRuntime: "Claude Code", WorkingDir: work, Title: "Check the site", Prompt: "Check the site",
	}); err != nil {
		t.Fatalf("start: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		tools.mu.Lock()
		done := len(tools.detached) == 1
		tools.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("job never detached from the browser tools")
		}
		time.Sleep(10 * time.Millisecond)
	}
	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSpace(string(raw)), "\n")
	idx := -1
	for i, a := range args {
		if a == "--mcp-config" {
			idx = i
		}
	}
	// --mcp-config is last: the ask_operator server, then the browser (the env line follows).
	if idx < 0 || idx+3 != len(args)-1 || !strings.Contains(args[idx+1], `"`+AskServerName+`"`) || !strings.Contains(args[idx+2], "teef-browser") {
		t.Fatalf("--mcp-config missing or not last: %q", args)
	}
	if args[len(args)-1] != "MCP_TOOL_TIMEOUT="+podToolTimeout {
		t.Fatalf("MCP_TOOL_TIMEOUT not set: %q", args[len(args)-1])
	}
	if !strings.Contains(string(raw), "ask_operator tool") {
		t.Fatal("Claude Code system prompt does not mention ask_operator")
	}
	if !strings.Contains(string(raw), "use the teef-browser tools") || !strings.Contains(string(raw), "even when the task names Playwright") {
		t.Fatal("Claude Code system prompt lacks the browser-first rule")
	}
	if tools.attached[0] != "job-b1|ws-1|pod-b1" || tools.detached[0] != "job-b1" {
		t.Fatalf("attach=%v detach=%v", tools.attached, tools.detached)
	}
}

func TestSystemPromptBrowserRuleOnlyWithTools(t *testing.T) {
	with := AssembleSystemPrompt(protocol.DispatchJobPayload{AgentName: "Maya", BrowserTools: true})
	without := AssembleSystemPrompt(protocol.DispatchJobPayload{AgentName: "Maya"})
	if !strings.Contains(with, "teef-browser") || strings.Contains(without, "teef-browser") {
		t.Fatalf("browser rule: with=%v without=%v", strings.Contains(with, "teef-browser"), strings.Contains(without, "teef-browser"))
	}
}
