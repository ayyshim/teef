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

// A re-dispatch of a job that is still running (the hub resumes paused pods after a tunnel
// reconnect) must not start a second copy; once the job ends the same ID can run again.
func TestDuplicateDispatchOfLiveJobIsIgnored(t *testing.T) {
	dir := t.TempDir()
	sb, err := NewSandbox([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var frames []protocol.DeviceFrame
	r := NewRunner("dev-test", sb, []CLIAdapter{&rawShellAdapter{}}, func(f protocol.DeviceFrame) {
		mu.Lock()
		frames = append(frames, f)
		mu.Unlock()
	})
	runs := filepath.Join(dir, "runs.txt")
	job := protocol.DispatchJobPayload{
		JobID: "job-dup", WorkspaceID: "ws-1", NodeID: "agent-dup", CliRuntime: "raw-shell",
		WorkingDir: dir, Prompt: "echo run >> runs.txt; sleep 30",
	}
	launches := func() int {
		raw, _ := os.ReadFile(runs)
		return strings.Count(string(raw), "run")
	}

	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := r.StartJob(job); err != nil {
				t.Errorf("StartJob: %v", err)
			}
		}()
	}
	wg.Wait()
	time.Sleep(400 * time.Millisecond)
	if n := launches(); n != 1 {
		t.Fatalf("expected one process for the job, got %d", n)
	}
	mu.Lock()
	ignored := 0
	for _, f := range frames {
		if f.Type == protocol.FrameJobStarted && strings.Contains(string(f.Payload), "duplicate dispatch ignored") {
			ignored++
		}
	}
	mu.Unlock()
	if ignored != 2 {
		t.Fatalf("expected 2 duplicate notices, got %d", ignored)
	}

	if !r.Cancel("job-dup", "test") {
		t.Fatal("expected the live job to cancel")
	}
	if err := r.StartJob(job); err != nil {
		t.Fatalf("StartJob after cancel: %v", err)
	}
	time.Sleep(400 * time.Millisecond)
	if n := launches(); n != 2 {
		t.Fatalf("expected the job to run again after it ended, got %d launches", n)
	}
	r.Cancel("job-dup", "cleanup")
}
