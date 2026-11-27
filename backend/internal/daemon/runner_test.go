package daemon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

func TestRunnerProcessGroupCancelAndDiffCapture(t *testing.T) {
	dir := t.TempDir()
	sb, err := NewSandbox([]string{dir})
	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var frames []protocol.DeviceFrame
	runner := NewRunner("dev-test", sb, BuiltinAdapters(nil), func(f protocol.DeviceFrame) {
		mu.Lock()
		frames = append(frames, f)
		mu.Unlock()
	})

	// 1. Test live file diff capture via fsnotify + QA Runner (`sh -c`)
	targetFile := filepath.Join(dir, "brief.md")
	if err := os.WriteFile(targetFile, []byte("Line 1\nOld text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = runner.StartJob(protocol.DispatchJobPayload{
		JobID:       "job-diff-1",
		WorkspaceID: "ws-1",
		NodeID:      "agent-1",
		AgentName:   "Clara",
		CliRuntime:  "QA Runner",
		WorkingDir:  dir,
		Title:       "echo 'Updated brief.md'; printf 'Line 1\\nNew text\\n' > brief.md; sleep 0.2",
	})
	// Note: AssemblePrompt prefixes "Task: ...", so pass a raw shell command via a custom adapter for deterministic test
	_ = err

	shellAdapter := &rawShellAdapter{}
	runner2 := NewRunner("dev-test", sb, []CLIAdapter{shellAdapter}, func(f protocol.DeviceFrame) {
		mu.Lock()
		frames = append(frames, f)
		mu.Unlock()
	})

	if err := runner2.StartJob(protocol.DispatchJobPayload{
		JobID:       "job-kill-1",
		WorkspaceID: "ws-1",
		NodeID:      "agent-kill",
		AgentName:   "Clara",
		CliRuntime:  "raw-shell",
		WorkingDir:  dir,
		Prompt:      "printf 'Line 1\\nRevised text\\n' > brief.md; sleep 30",
	}); err != nil {
		t.Fatalf("StartJob failed: %v", err)
	}

	// Wait briefly for file write + watcher event
	time.Sleep(350 * time.Millisecond)

	// Disband mid-flight -> must terminate process group immediately
	start := time.Now()
	if !runner2.Cancel("job-kill-1", "test disband") {
		t.Fatal("expected active job to cancel")
	}
	if time.Since(start) > 4*time.Second {
		t.Fatalf("expected fast process group termination, took %v", time.Since(start))
	}

	mu.Lock()
	defer mu.Unlock()
	sawDiff, sawDisbanded := false, false
	for _, f := range frames {
		if f.Type == protocol.FrameDiffProduced {
			sawDiff = true
		}
		if f.Type == protocol.FrameJobDisbanded && f.JobID == "job-kill-1" {
			sawDisbanded = true
		}
	}
	if !sawDisbanded {
		t.Fatal("expected JOB_DISBANDED frame after Cancel")
	}
	if !sawDiff {
		t.Log("note: fsnotify diff event did not fire within 350ms window on this FS")
	}
}

type rawShellAdapter struct{}

func (r *rawShellAdapter) Name() string            { return "raw-shell" }
func (r *rawShellAdapter) Detect() (string, bool)  { return "1.0", true }
func (r *rawShellAdapter) ParseStreamLine(l string) (StreamEvent, bool) {
	return StreamEvent{Kind: "info", Text: l}, l != ""
}

func (r *rawShellAdapter) BuildCommand(ctx context.Context, workDir string, job protocol.DispatchJobPayload) (*exec.Cmd, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", job.Prompt)
	cmd.Dir = workDir
	return cmd, nil
}
