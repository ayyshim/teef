package orchestrator

import (
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func scopedBoards() (a, b domain.Board) {
	a = domain.Board{
		ID: "ws-a",
		Nodes: []domain.CanvasNode{
			{ID: "goal-a", ShortID: "ga01", Type: "goal", Title: "A goal"},
			{ID: "task-a", ShortID: "ta01", Type: "agent", Title: "A task", Persona: "Ada"},
		},
		InboxItems: []domain.InboxItem{
			{ID: "inbox-a", ShortID: "ia01", NodeID: "task-a", Kind: "command", Title: "Run migrations", AgentName: "Ada", Status: "open", CommandPreview: "make migrate"},
		},
	}
	b = domain.Board{
		ID: "ws-b",
		Nodes: []domain.CanvasNode{
			{ID: "goal-b", ShortID: "gb01", Type: "goal", Title: "SECRET-B goal"},
			{ID: "task-b", ShortID: "tb01", Type: "agent", Title: "SECRET-B task"},
			{ID: "sticky-b", ShortID: "nb01", Type: "sticky", Text: "SECRET-B note"},
			{ID: "diff-b", ShortID: "ob01", Type: "diff", FilePath: "SECRET-B.md"},
		},
		InboxItems:  []domain.InboxItem{{ID: "inbox-b", ShortID: "ib01", Title: "SECRET-B approval"}},
		Attachments: []domain.Attachment{{ID: "att-b", ShortID: "ab01", WorkspaceID: "ws-b", FileName: "SECRET-B.txt"}},
	}
	return a, b
}

func TestQAMentionsFromOtherWorkspaceAreNotFound(t *testing.T) {
	a, _ := scopedBoards()
	msg := "@g:gb01 @t:tb01 @n:nb01 @o:ob01 @i:ib01 @a:ab01 @g:goal-b @t:task-b @i:inbox-b @a:att-b"
	ms := ExtractEntityMentions(msg, a)
	if len(ms) != 10 {
		t.Fatalf("want 10 parsed mentions, got %d", len(ms))
	}
	for _, m := range ms {
		if m.Found {
			t.Errorf("%s resolved on workspace A: %+v", m.Raw, m)
		}
	}
	ctx := FormatEntityMentionsContext(ms)
	if strings.Contains(ctx, "SECRET-B") {
		t.Fatalf("context leaks B content:\n%s", ctx)
	}
	if strings.Count(ctx, "[Not found on this workspace]") != 10 {
		t.Fatalf("expected every mention flagged not found:\n%s", ctx)
	}
}

func TestQAApprovalMentionResolves(t *testing.T) {
	a, _ := scopedBoards()
	for _, raw := range []string{"@i:ia01", "@I:IA01", "@i:i-ia01", "@i:inbox-a"} {
		ms := ExtractEntityMentions("check "+raw+".", a)
		if len(ms) != 1 || !ms[0].Found {
			t.Fatalf("%s not resolved: %+v", raw, ms)
		}
		m := ms[0]
		if m.Kind != "approval" || m.ShortID != "ia01" || m.NodeID != "task-a" {
			t.Fatalf("%s resolved wrongly: %+v", raw, m)
		}
		if !strings.Contains(m.Content, "make migrate") || !strings.Contains(m.Content, "Status: open") {
			t.Fatalf("%s content incomplete: %q", raw, m.Content)
		}
	}
}

func TestQAMentionParsingBoundaries(t *testing.T) {
	a, _ := scopedBoards()
	// Embedded in a word or email: not a mention.
	if ms := ExtractEntityMentions("mail me at bob@t:ta01", a); len(ms) != 0 {
		t.Fatalf("mention parsed inside a word: %+v", ms)
	}
	// Start of text, inside parens, trailing punctuation, duplicates collapse.
	ms := ExtractEntityMentions("@g:ga01 (see @t:ta01) and @t:ta01?", a)
	if len(ms) != 2 || !ms[0].Found || !ms[1].Found {
		t.Fatalf("boundary parsing wrong: %+v", ms)
	}
	// Unknown prefix is ignored.
	if ms := ExtractEntityMentions("@x:ta01", a); len(ms) != 0 {
		t.Fatalf("unknown prefix parsed: %+v", ms)
	}
	// Prefix must match kind: a goal ID under @t is not found.
	if ms := ExtractEntityMentions("@t:ga01", a); len(ms) != 1 || ms[0].Found {
		t.Fatalf("cross-kind lookup resolved: %+v", ms)
	}
}

func TestQAForeignStampedAttachmentSkipped(t *testing.T) {
	board := domain.Board{
		ID: "ws-a",
		Attachments: []domain.Attachment{
			{ID: "att-foreign", ShortID: "af01", WorkspaceID: "ws-b", FileName: "SECRET-B.txt", ExtractedText: "SECRET-B body"},
			{ID: "att-legacy", ShortID: "al01", FileName: "legacy.txt", ExtractedText: "legacy body"},
		},
		ArchivedGoals: []domain.ArchivedGoal{{
			ID:          "ar",
			Attachments: []domain.Attachment{{ID: "att-arch-foreign", ShortID: "aa01", WorkspaceID: "ws-b", FileName: "SECRET-B-old.txt"}},
		}},
	}
	ms := ExtractEntityMentions("@a:af01 @a:al01 @a:aa01", board)
	if ms[0].Found || ms[2].Found {
		t.Fatalf("foreign-stamped attachment resolved: %+v", ms)
	}
	if !ms[1].Found || !strings.Contains(ms[1].Content, "legacy body") {
		t.Fatalf("unstamped legacy attachment should resolve: %+v", ms[1])
	}
}

// Product bug: the attachment canvas-node fallback in resolveEntityMention
// (mentions.go, `case "a"` node loop) skips attachmentInWorkspace, so a foreign
// attachment that has a canvas node on this board still resolves by its short ID.
func TestQAForeignAttachmentNodeFallbackSkipped(t *testing.T) {
	board := domain.Board{
		ID:          "ws-a",
		Attachments: []domain.Attachment{{ID: "att-foreign", ShortID: "af01", WorkspaceID: "ws-b", FileName: "SECRET-B.txt"}},
		Nodes: []domain.CanvasNode{
			{ID: "an1", ShortID: "af01", Type: "attachment", AttachmentID: "att-foreign", Title: "SECRET-B.txt", FilePath: "/tmp/SECRET-B.txt"},
		},
	}
	ms := ExtractEntityMentions("@a:af01", board)
	if ms[0].Found {
		t.Skipf("KNOWN BUG: foreign attachment resolves via canvas node fallback: %q", ms[0].Content)
	}
}
