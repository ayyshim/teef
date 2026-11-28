package daemon

import (
	"slices"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

// A resumed session keeps its first system prompt and is only sent memory and attachments it
// has not seen; a resume the daemon has no record of falls back to the full context.
func TestResumeKeepsPinnedPromptAndSendsOnlyNewContext(t *testing.T) {
	r := NewRunner("dev-test", nil, nil, func(protocol.DeviceFrame) {})
	att := func(id string) protocol.AttachmentContext {
		return protocol.AttachmentContext{ID: id, FileName: id + ".txt", ExtractedText: "text of " + id}
	}
	first := protocol.DispatchJobPayload{
		JobID: "job-p1", AgentName: "Ada", Role: "Frontend Engineer",
		SharedMemory: []string{"use pnpm"}, Attachments: []protocol.AttachmentContext{att("a1")},
	}
	r.pinContext(&first)
	pin := first.PinnedSystemPrompt
	if !strings.Contains(pin, "You are Ada") || !strings.Contains(pin, "use pnpm") {
		t.Fatalf("first run should pin the full system prompt, got %q", pin)
	}

	resume := protocol.DispatchJobPayload{
		JobID: "job-p1", AgentName: "Ada", Role: "Frontend Engineer", SessionID: "s1", Prompt: "also fix the header",
		SharedMemory: []string{"use pnpm", " no inline styles "},
		Attachments:  []protocol.AttachmentContext{att("a1"), att("a2")},
	}
	r.pinContext(&resume)
	if resume.PinnedSystemPrompt != pin {
		t.Fatalf("resume changed the system prompt:\n%q\nwant\n%q", resume.PinnedSystemPrompt, pin)
	}
	if !slices.Equal(resume.SharedMemory, []string{" no inline styles "}) {
		t.Fatalf("resume should only carry new memory, got %v", resume.SharedMemory)
	}
	if len(resume.Attachments) != 1 || resume.Attachments[0].ID != "a2" {
		t.Fatalf("resume should only carry new attachments, got %+v", resume.Attachments)
	}
	prompt := AssembleTaskPrompt(resume)
	for _, want := range []string{"also fix the header", "New Shared Team Memory", "no inline styles", "text of a2"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("follow-up prompt missing %q:\n%s", want, prompt)
		}
	}
	for _, stale := range []string{"use pnpm", "text of a1"} {
		if strings.Contains(prompt, stale) {
			t.Fatalf("follow-up prompt re-sends %q:\n%s", stale, prompt)
		}
	}

	again := protocol.DispatchJobPayload{JobID: "job-p1", SessionID: "s1", Prompt: "thanks",
		SharedMemory: []string{"use pnpm", "no inline styles"}, Attachments: []protocol.AttachmentContext{att("a1"), att("a2")}}
	r.pinContext(&again)
	if len(again.SharedMemory) != 0 || len(again.Attachments) != 0 || again.PinnedSystemPrompt != pin {
		t.Fatalf("second resume should add nothing: %+v", again)
	}

	unknown := protocol.DispatchJobPayload{JobID: "job-p2", AgentName: "David", SessionID: "s2", Prompt: "go on",
		SharedMemory: []string{"use pnpm"}, Attachments: []protocol.AttachmentContext{att("a1")}}
	r.pinContext(&unknown)
	if !strings.Contains(unknown.PinnedSystemPrompt, "You are David") || len(unknown.SharedMemory) != 1 || len(unknown.Attachments) != 1 {
		t.Fatalf("unknown resume should fall back to the full context: %+v", unknown)
	}
}
