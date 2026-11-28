package daemon

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

// TestClaudePodCostSettings runs a real Claude Code pod and a resume of it, then reads the
// session transcript: every cache write uses the 5-minute TTL, the resume reads the first
// run's transcript from cache instead of writing it again, and both runs report usage.
// Opt in with TEEF_CLAUDE_COST_E2E=1 (two small Haiku calls).
func TestClaudePodCostSettings(t *testing.T) {
	if os.Getenv("TEEF_CLAUDE_COST_E2E") != "1" {
		t.Skip("set TEEF_CLAUDE_COST_E2E=1 to run a real Claude Code pod")
	}
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not installed")
	}
	dir := t.TempDir()
	sb, err := NewSandbox([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	done := make(chan protocol.JobStatusPayload, 4)
	r := NewRunner("dev-e2e", sb, BuiltinAdapters(nil), func(f protocol.DeviceFrame) {
		if f.Type != protocol.FrameJobCompleted && f.Type != protocol.FrameJobFailed {
			return
		}
		var p protocol.JobStatusPayload
		_ = json.Unmarshal(f.Payload, &p)
		mu.Lock()
		defer mu.Unlock()
		done <- p
	})
	wait := func(step string) protocol.JobStatusPayload {
		select {
		case p := <-done:
			if p.Error != "" {
				t.Fatalf("%s failed: %s", step, p.Error)
			}
			return p
		case <-time.After(4 * time.Minute):
			t.Fatalf("%s timed out", step)
		}
		return protocol.JobStatusPayload{}
	}

	job := protocol.DispatchJobPayload{
		JobID: "job-cost", WorkspaceID: "ws-e2e", CliRuntime: "Claude Code", WorkingDir: dir,
		Model: "haiku", EffortLevel: "low", Autonomy: "full_auto",
		AgentName: "Ada", Role: "Frontend Engineer", SharedMemory: []string{"Answer in one word."},
		Title: "Say ready", Prompt: "Reply with the single word READY. Do not use any tools.",
	}
	if err := r.StartJob(job); err != nil {
		t.Fatal(err)
	}
	first := wait("first run")
	if first.SessionID == "" || first.Usage == nil || first.Usage.Turns == 0 {
		t.Fatalf("first run reported no session or usage: %+v", first)
	}

	resume := job
	resume.SharedMemory = []string{"Answer in one word.", "Use capital letters."}
	r.Steer(job.JobID, protocol.SteerPodPayload{Directive: "Now reply with the single word DONE.", ResumeJob: &resume})
	second := wait("resumed run")
	if second.Usage == nil {
		t.Fatalf("resumed run reported no usage: %+v", second)
	}

	matches, _ := filepath.Glob(filepath.Join(os.Getenv("HOME"), ".claude", "projects", "*", first.SessionID+".jsonl"))
	if len(matches) == 0 {
		t.Fatalf("no transcript for session %s", first.SessionID)
	}
	type usage struct {
		Input         int64 `json:"input_tokens"`
		CacheRead     int64 `json:"cache_read_input_tokens"`
		CacheCreation int64 `json:"cache_creation_input_tokens"`
		Split         struct {
			FiveMin int64 `json:"ephemeral_5m_input_tokens"`
			OneHour int64 `json:"ephemeral_1h_input_tokens"`
		} `json:"cache_creation"`
	}
	var reqs []usage
	seen := map[string]bool{}
	f, err := os.Open(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		var line struct {
			Type    string `json:"type"`
			Message struct {
				ID    string `json:"id"`
				Usage *usage `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil || line.Type != "assistant" || line.Message.Usage == nil || seen[line.Message.ID] {
			continue
		}
		seen[line.Message.ID] = true
		reqs = append(reqs, *line.Message.Usage)
	}
	if len(reqs) < 2 {
		t.Fatalf("expected requests from both runs in the transcript, got %d", len(reqs))
	}
	for i, u := range reqs {
		t.Logf("request %d: context=%d cache_read=%d cache_write=%d (5m=%d 1h=%d)", i+1, u.Input+u.CacheRead+u.CacheCreation, u.CacheRead, u.CacheCreation, u.Split.FiveMin, u.Split.OneHour)
		if u.Split.OneHour != 0 {
			t.Errorf("request %d wrote %d tokens with the 1-hour TTL", i+1, u.Split.OneHour)
		}
	}
	res := reqs[len(reqs)-1]
	prior := reqs[len(reqs)-2]
	if float64(res.CacheRead) < 0.9*float64(prior.Input+prior.CacheRead+prior.CacheCreation) {
		t.Errorf("resume missed the cache: read %d of the %d-token prior context", res.CacheRead, prior.Input+prior.CacheRead+prior.CacheCreation)
	}
	t.Logf("first run usage %+v; resumed run usage %+v", *first.Usage, *second.Usage)
}
