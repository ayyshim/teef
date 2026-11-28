package daemon

import (
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

// A resumed session keeps its first system prompt; a resume the daemon has no record of
// gets a freshly assembled one.
func TestResumeKeepsPinnedSystemPrompt(t *testing.T) {
	r := NewRunner("dev-test", nil, nil, func(protocol.DeviceFrame) {})
	first := protocol.DispatchJobPayload{JobID: "job-p1", AgentName: "Ada", Role: "Frontend Engineer", SharedMemory: []string{"use pnpm"}}
	r.pinContext(&first)
	pin := first.PinnedSystemPrompt
	if !strings.Contains(pin, "You are Ada") || !strings.Contains(pin, "use pnpm") {
		t.Fatalf("first run should pin the full system prompt, got %q", pin)
	}

	resume := protocol.DispatchJobPayload{JobID: "job-p1", SessionID: "s1", Prompt: "also fix the header", SharedMemory: []string{"use pnpm", "no inline styles"}}
	r.pinContext(&resume)
	if resume.PinnedSystemPrompt != pin {
		t.Fatalf("resume changed the system prompt:\n%q\nwant\n%q", resume.PinnedSystemPrompt, pin)
	}

	unknown := protocol.DispatchJobPayload{JobID: "job-p2", AgentName: "David", SessionID: "s2", Prompt: "go on"}
	r.pinContext(&unknown)
	if !strings.Contains(unknown.PinnedSystemPrompt, "You are David") {
		t.Fatalf("unknown resume should get a fresh system prompt: %q", unknown.PinnedSystemPrompt)
	}
}
