package domain

import "testing"

func TestAssignShortIDsStableAndUnique(t *testing.T) {
	b := Board{
		ID: "ws-1",
		Nodes: []CanvasNode{
			{ID: "goal-1", Type: "goal", Title: "Ship feature"},
			{ID: "agent-1", Type: "agent", Persona: "Ada", Title: "Build API"},
			{ID: "sticky-1", Type: "sticky", Text: "Keep latency < 50ms"},
			{ID: "diff-1", Type: "diff", FilePath: "docs/spec.md"},
			{ID: "mem-1", Type: "memory", Title: "Memory", Entries: []MemoryEntry{{ID: "me-1", Text: "Use Go"}}},
			{ID: "att-node-1", Type: "attachment", AttachmentID: "att-1", Title: "diagram.png"},
		},
		Attachments: []Attachment{
			{ID: "att-1", WorkspaceID: "ws-1", FileName: "diagram.png", MimeType: "image/png"},
		},
	}

	b.Normalize()

	seen := make(map[string]string)
	for _, n := range b.Nodes {
		if n.ShortID == "" {
			t.Fatalf("node %s (%s) missing ShortID", n.ID, n.Type)
		}
		if prev, dup := seen[n.ShortID]; dup && n.Type != "attachment" {
			t.Fatalf("duplicate ShortID %q on %s and %s", n.ShortID, prev, n.ID)
		}
		seen[n.ShortID] = n.ID
	}
	if b.Nodes[4].Entries[0].ShortID == "" {
		t.Fatalf("memory entry missing ShortID")
	}
	if b.Attachments[0].ShortID == "" {
		t.Fatalf("attachment missing ShortID")
	}
	if b.Attachments[0].ShortID != b.Nodes[5].ShortID {
		t.Fatalf("attachment and its canvas node should share ShortID: att=%q node=%q", b.Attachments[0].ShortID, b.Nodes[5].ShortID)
	}

	// Re-normalizing must keep every ShortID identical (stability).
	before := make(map[string]string)
	for _, n := range b.Nodes {
		before[n.ID] = n.ShortID
	}
	attBefore := b.Attachments[0].ShortID

	b.Normalize()
	for _, n := range b.Nodes {
		if n.ShortID != before[n.ID] {
			t.Fatalf("node %s ShortID drifted: %q -> %q", n.ID, before[n.ID], n.ShortID)
		}
	}
	if b.Attachments[0].ShortID != attBefore {
		t.Fatalf("attachment ShortID drifted: %q -> %q", attBefore, b.Attachments[0].ShortID)
	}
}
