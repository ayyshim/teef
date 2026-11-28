package daemon

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

func TestClaudeBuildCommandUsesStreamJSONStdinAndFlags(t *testing.T) {
	tmpBin := t.TempDir()
	claudePath := filepath.Join(tmpBin, "claude")
	if err := os.WriteFile(claudePath, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tmpBin)

	adapter := FindAdapter(BuiltinAdapters(nil), "Claude Code")
	if adapter == nil {
		t.Fatal("Claude Code adapter not found")
	}

	// 1. Fresh job: stream-json, effort, permission-mode, allowedTools, append-system-prompt, prompt on stdin
	cmd, err := adapter.BuildCommand(context.Background(), tmpBin, protocol.DispatchJobPayload{
		JobID:               "job-1",
		AgentName:           "Ada",
		Role:                "Backend Engineer",
		CliRuntime:          "Claude Code",
		Model:               "opus",
		EffortLevel:         "high",
		Autonomy:            "ask_risky",
		GoalTitle:           "Sync Spec",
		Title:               "Audit API",
		Prompt:              "Inspect all routes in server.go",
		PersonaInstructions: "Be concise.",
		TeamGuardrails:      []string{"Run go test"},
		AllowedTools:        []string{"read_files", "edit_drafts", "run_shell"},
		Steps:               []string{"Read server.go", "Write audit"},
		OwnedPaths:          []string{"docs/api.md"},
		SiblingTasks:        []string{"Maya (Frontend): Audit React views"},
		UpstreamHandoffs:    []string{"David: Auth looks clean"},
	})
	if err != nil {
		t.Fatalf("BuildCommand: %v", err)
	}
	for _, want := range []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages", "--strict-mcp-config", "--no-chrome", "--effort", "high", "--permission-mode", "bypassPermissions", "--append-system-prompt"} {
		if !slices.Contains(cmd.Args, want) {
			t.Fatalf("expected flag %q in args: %v", want, cmd.Args)
		}
	}
	if cmd.Stdin == nil {
		t.Fatal("expected Claude task prompt to be passed on stdin")
	}
	stdinBytes, _ := io.ReadAll(cmd.Stdin)
	stdinText := string(stdinBytes)
	for _, want := range []string{"Parent Goal: Sync Spec", "Owned File Scope", "docs/api.md", "Sibling Agents", "Maya", "Completed Upstream Handoffs", "David: Auth looks clean"} {
		if !strings.Contains(stdinText, want) {
			t.Fatalf("expected stdin prompt to contain %q, got:\n%s", want, stdinText)
		}
	}

	// 2. Resumed job (steering): uses --resume and keeps the session's pinned system prompt
	resumed, err := adapter.BuildCommand(context.Background(), tmpBin, protocol.DispatchJobPayload{
		JobID:              "job-1",
		CliRuntime:         "Claude Code",
		Autonomy:           "full_auto",
		SessionID:          "879c2d0c-42ea-4489-bed1-92814ba3fcda",
		Prompt:             "Also check WebSocket auth.",
		PinnedSystemPrompt: "You are Ada (Frontend Engineer).",
	})
	if err != nil {
		t.Fatalf("BuildCommand resume: %v", err)
	}
	if !slices.Contains(resumed.Args, "--resume") || !slices.Contains(resumed.Args, "879c2d0c-42ea-4489-bed1-92814ba3fcda") {
		t.Fatalf("expected --resume in args: %v", resumed.Args)
	}
	if !slices.Contains(resumed.Args, "bypassPermissions") {
		t.Fatalf("expected bypassPermissions for full_auto: %v", resumed.Args)
	}
	if !hasFlagValues(resumed.Args, "--append-system-prompt", "You are Ada (Frontend Engineer).") {
		t.Fatalf("resumed session must keep its pinned system prompt: %v", resumed.Args)
	}
}

func TestParseClaudeAndAgyStreamJSON(t *testing.T) {
	// Claude Code stream-json sequence
	cst := &StreamParserState{}
	u1 := ParseCLILine("claude", `{"type":"system","subtype":"init","session_id":"sess-claude-1","model":"claude-opus-4","permissionMode":"acceptEdits"}`, cst, nil)
	if u1.SessionID != "sess-claude-1" || len(u1.Events) != 1 {
		t.Fatalf("unexpected claude init parse: %+v", u1)
	}
	u2 := ParseCLILine("claude", `{"type":"assistant","session_id":"sess-claude-1","message":{"content":[{"type":"tool_use","name":"Edit","input":{"file_path":"/repo/backend/server.go"}},{"type":"text","text":"Updated routes [STEP 2 DONE]"}]}}`, cst, nil)
	if len(u2.TouchedPaths) != 1 || u2.TouchedPaths[0] != "/repo/backend/server.go" {
		t.Fatalf("expected touched path from Edit tool, got %+v", u2.TouchedPaths)
	}
	if !slices.Equal(u2.CompletedSteps, []int{1}) {
		t.Fatalf("expected step index 1 from [STEP 2 DONE], got %v", u2.CompletedSteps)
	}
	u3 := ParseCLILine("claude", `{"type":"result","subtype":"success","session_id":"sess-claude-1","is_error":false,"num_turns":3,"duration_ms":4200,"total_cost_usd":0.012,"result":"All routes audited and updated.","permission_denials":[]}`, cst, nil)
	if u3.ResultSummary != "All routes audited and updated." || u3.ResultIsError {
		t.Fatalf("unexpected claude result parse: %+v", u3)
	}

	// Claude partial stream_event thinking_delta marks live Activity without spamming events
	uThink := ParseCLILine("claude", `{"type":"stream_event","session_id":"sess-claude-1","event":{"type":"content_block_delta","delta":{"type":"thinking_delta"}}}`, cst, nil)
	if !uThink.Activity || uThink.ActivityHint == "" || len(uThink.Events) != 0 {
		t.Fatalf("expected silent thinking activity heartbeat, got %+v", uThink)
	}

	// Antigravity CLI stream-json sequence (including nested tool_info.parameters!)
	ast := &StreamParserState{}
	a1 := ParseCLILine("agy", `{"event":"init","conversation_id":"conv-agy-1","init":{"cwd":"/repo","permission_mode":"always-proceed"}}`, ast, nil)
	if a1.SessionID != "conv-agy-1" || !a1.Activity {
		t.Fatalf("expected agy conversation_id + Activity, got %+v", a1)
	}
	aTool := ParseCLILine("agy", `{"event":"step_update","step_update":{"conversation_id":"conv-agy-1","step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"write_file","tool_info":{"name":"write_file","parameters":{"Path":"/repo/frontend/src/lib/tidy/layout.ts"}}}}`, ast, nil)
	if len(aTool.Events) != 1 || !strings.Contains(aTool.Events[0].Text, "layout.ts") || len(aTool.TouchedPaths) != 1 {
		t.Fatalf("expected agy nested tool_info.parameters parsed, got %+v", aTool)
	}
	a2 := ParseCLILine("agy", `{"event":"step_update","step_update":{"conversation_id":"conv-agy-1","step_index":1,"state":"ACTIVE","step_type":"agent_response","text_delta":"Working on spec [STEP 1 DONE]"}}`, ast, nil)
	if len(a2.Events) != 0 {
		t.Fatalf("expected partial delta buffered until newline/DONE, got %+v", a2.Events)
	}
	a3 := ParseCLILine("agy", `{"event":"step_update","step_update":{"conversation_id":"conv-agy-1","step_index":1,"state":"DONE","step_type":"agent_response","text_delta":"\n"}}`, ast, nil)
	if !slices.Equal(a3.CompletedSteps, []int{0}) || len(a3.Events) != 1 {
		t.Fatalf("expected flushed line & step 0 done, got %+v", a3)
	}
	a4 := ParseCLILine("agy", `{"event":"result","result":{"conversation_id":"conv-agy-1","status":"SUCCESS","response":"Spec synced cleanly.","duration_seconds":5.5,"num_turns":2}}`, ast, nil)
	if a4.ResultSummary != "Spec synced cleanly." || a4.ResultIsError {
		t.Fatalf("unexpected agy result parse: %+v", a4)
	}
}

func TestRunnerSessionCaptureAndPostCompletionSteerResume(t *testing.T) {
	dir := t.TempDir()
	binDir := t.TempDir()
	argsLog := filepath.Join(dir, "claude-args.log")

	// Fake claude binary that logs argv + stdin and emits real stream-json init + result lines
	script := `#!/bin/sh
echo "ARGS:$*" >> "` + argsLog + `"
cat > /dev/null
echo '{"type":"system","subtype":"init","session_id":"sess-live-99","model":"opus","permissionMode":"acceptEdits"}'
echo '{"type":"result","subtype":"success","session_id":"sess-live-99","is_error":false,"num_turns":1,"duration_ms":250,"result":"First pass done."}'
`
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))

	sb, err := NewSandbox([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	doneCh := make(chan protocol.DeviceFrame, 4)
	runner := NewRunner("dev-1", sb, BuiltinAdapters(nil), func(f protocol.DeviceFrame) {
		if f.Type == protocol.FrameJobCompleted {
			doneCh <- f
		}
	})

	job := protocol.DispatchJobPayload{
		JobID:       "job-steer-1",
		WorkspaceID: "ws-1",
		NodeID:      "pod-1",
		AgentName:   "Ada",
		CliRuntime:  "Claude Code",
		WorkingDir:  dir,
		Title:       "Initial task",
		Prompt:      "Inspect repo",
		Steps:       []string{"Inspect", "Report"},
	}
	if err := runner.StartJob(job); err != nil {
		t.Fatalf("StartJob: %v", err)
	}
	<-doneCh

	// Now steer after completion (e.g. diff revision) -> must invoke claude with --resume sess-live-99!
	runner.Steer("job-steer-1", protocol.SteerPodPayload{
		Directive: "Add error handling for empty payload",
	})
	<-doneCh

	rawLog, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	var invocations []string
	for _, line := range strings.Split(string(rawLog), "\n") {
		if strings.HasPrefix(line, "ARGS:") {
			invocations = append(invocations, line)
		}
	}
	if len(invocations) != 2 {
		t.Fatalf("expected 2 claude invocations, got %d:\n%s", len(invocations), string(rawLog))
	}
	if !strings.Contains(invocations[1], "--resume sess-live-99") {
		t.Fatalf("expected second invocation to pass --resume sess-live-99, got: %s", invocations[1])
	}
}

