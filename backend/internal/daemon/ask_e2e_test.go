package daemon

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

// TestClaudePodAsksTheOperator runs a real Claude Code pod that must ask the Operator through
// ask_operator; the test answers the Inbox gate and checks the pod used the answer.
// Opt in with TEEF_CLAUDE_ASK_E2E=1 (one small Haiku session).
func TestClaudePodAsksTheOperator(t *testing.T) {
	if os.Getenv("TEEF_CLAUDE_ASK_E2E") != "1" {
		t.Skip("set TEEF_CLAUDE_ASK_E2E=1 to run a real Claude Code pod")
	}
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not installed")
	}
	dir := t.TempDir()
	sb, err := NewSandbox([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	gates := make(chan protocol.GateRequestedPayload, 4)
	done := make(chan protocol.JobStatusPayload, 1)
	var r *Runner
	r = NewRunner("dev-e2e", sb, BuiltinAdapters(nil), func(f protocol.DeviceFrame) {
		switch f.Type {
		case protocol.FrameGateRequested:
			var g protocol.GateRequestedPayload
			_ = json.Unmarshal(f.Payload, &g)
			gates <- g
			// The Operator answers from the Inbox.
			go r.ResolveGate(f.JobID, protocol.GateResolvedPayload{GateID: g.GateID, Action: "answer", Resolution: "teal"})
		case protocol.FrameJobCompleted, protocol.FrameJobFailed:
			var p protocol.JobStatusPayload
			_ = json.Unmarshal(f.Payload, &p)
			if f.Type == protocol.FrameJobFailed && p.Error == "" {
				p.Error = "failed"
			}
			done <- p
		}
	})
	defer r.ask.Close()

	if err := r.StartJob(protocol.DispatchJobPayload{
		JobID: "job-ask", WorkspaceID: "ws-e2e", NodeID: "pod-ask", CliRuntime: "Claude Code", WorkingDir: dir,
		Model: "haiku", EffortLevel: "low", Autonomy: "full_auto", AgentName: "Ada", Role: "Designer",
		Title: "Pick the brand color",
		Prompt: "The brand color is the Operator's decision. Ask the Operator which brand color to use, offering the options red and blue. " +
			"Then reply with only the color they chose, in lowercase, and nothing else.",
	}); err != nil {
		t.Fatal(err)
	}
	var res protocol.JobStatusPayload
	select {
	case res = <-done:
	case <-time.After(4 * time.Minute):
		t.Fatal("pod timed out")
	}
	if res.Error != "" {
		t.Fatalf("pod failed: %s", res.Error)
	}
	select {
	case g := <-gates:
		t.Logf("asked: %q options=%q", g.Title, g.Options)
		if g.Kind != "question" || len(g.Options) == 0 {
			t.Fatalf("unexpected gate %+v", g)
		}
	default:
		t.Fatalf("the pod never asked the Operator; it replied %q", res.ResultSummary)
	}
	if !strings.Contains(strings.ToLower(res.ResultSummary), "teal") {
		t.Fatalf("pod did not use the Operator's answer: %q", res.ResultSummary)
	}
}
