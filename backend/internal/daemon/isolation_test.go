package daemon

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

func hasFlagValues(args []string, flag string, values ...string) bool {
	i := slices.Index(args, flag)
	return i >= 0 && i+len(values) < len(args) && slices.Equal(args[i+1:i+1+len(values)], values)
}

// Pods and orchestrator prompts must not join Claude Code's cross-session messaging:
// no listing or messaging other sessions, and no messages pushed into them.
func TestClaudeSessionsAreIsolated(t *testing.T) {
	bin := t.TempDir()
	argsFile := filepath.Join(bin, "args.txt")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\necho '{\"reply\":\"ok\",\"action\":\"chat\"}'\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	adapter := FindAdapter(BuiltinAdapters(nil), "Claude Code")
	cmd, err := adapter.BuildCommand(context.Background(), bin, protocol.DispatchJobPayload{JobID: "job-1", CliRuntime: "Claude Code", Prompt: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasFlagValues(cmd.Args, "--disallowedTools", "ListAgents", "SendMessage") {
		t.Fatalf("pod can still list or message other sessions: %v", cmd.Args)
	}
	if !hasFlagValues(cmd.Args, "--settings", claudeRefuseInbound) {
		t.Fatalf("pod still accepts cross-session messages: %v", cmd.Args)
	}

	res := RunOrchestratorPrompt(context.Background(), BuiltinAdapters(nil), protocol.OrchestratorAskReqPayload{
		CliRuntime: "Claude Code", SystemPrompt: "sys", UserPrompt: "hi",
	})
	if res.Error != "" {
		t.Fatalf("orchestrator prompt: %s", res.Error)
	}
	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	orchArgs := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if !hasFlagValues(orchArgs, "--settings", claudeRefuseInbound) || !hasFlagValues(orchArgs, "--tools", "") {
		t.Fatalf("orchestrator session not isolated: %v", orchArgs)
	}
}

// Claude pods skip Claude Code's skill listing and the Operator's auto-memory, use the
// 5-minute prompt cache and compact early; other CLIs are left alone.
func TestClaudePodsRunLean(t *testing.T) {
	bin := t.TempDir()
	for _, name := range []string{"claude", "gemini"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	job := protocol.DispatchJobPayload{JobID: "job-1", CliRuntime: "Claude Code", Prompt: "hi"}
	cmd, err := FindAdapter(BuiltinAdapters(nil), "Claude Code").BuildCommand(context.Background(), bin, job)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(cmd.Args, "--disable-slash-commands") {
		t.Fatalf("pod still loads the skill listing: %v", cmd.Args)
	}
	for _, kv := range claudePodEnv {
		if !slices.Contains(cmd.Env, kv) {
			t.Fatalf("pod env missing %s", kv)
		}
	}

	job.CliRuntime = "Gemini CLI"
	gem, err := FindAdapter(BuiltinAdapters(nil), "Gemini CLI").BuildCommand(context.Background(), bin, job)
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range claudePodEnv {
		if slices.Contains(gem.Env, kv) {
			t.Fatalf("non-claude CLI got Claude env %s", kv)
		}
	}
}
