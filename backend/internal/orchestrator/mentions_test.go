package orchestrator

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func TestEntityMentionParsingAndOrchestratorContextInjection(t *testing.T) {
	board := domain.Board{
		ID:   "ws-1",
		Name: "Canvas Polish",
		Nodes: []domain.CanvasNode{
			{ID: "goal-1", ShortID: "g101", Type: "goal", Title: "Auth Hardening", Prompt: "Harden auth tokens", Status: "orchestrating"},
			{
				ID: "agent-1", ShortID: "t202", Type: "agent", Persona: "Ada", RoleLabel: "Backend",
				Title: "Fix token expiry", Status: "running", Summary: "Audit JWT expiry checks",
				ResultSummary: "Found 2 missing expiry checks in auth.go",
				Steps:         []domain.AgentStep{{ID: "s1", Label: "Audit auth.go", Done: true}, {ID: "s2", Label: "Add tests", Done: false}},
			},
			{ID: "sticky-1", ShortID: "n303", Type: "sticky", Author: "Operator", Text: "Remember to preserve legacy cookie name"},
			{
				ID: "diff-1", ShortID: "o404", Type: "diff", FilePath: "docs/auth-audit.md",
				AuthorAgent: "Ada", ReviewStatus: "pending", Summary: "Audit report",
				Lines: []domain.DiffLine{
					{ID: "l1", Type: "add", LineNumber: 1, Content: "# Auth Audit"},
					{ID: "l2", Type: "add", LineNumber: 2, Content: "Rotate signing keys every 30 days."},
				},
			},
		},
		Attachments: []domain.Attachment{
			{
				ID: "att-1", ShortID: "a505", WorkspaceID: "ws-1", GoalID: "goal-1",
				FileName: "spec.txt", MimeType: "text/plain", SizeBytes: 42,
				StoragePath:   "/tmp/teef/spec.txt",
				ExtractedText: "All session cookies must set HttpOnly and SameSite=Lax.",
			},
			{
				ID: "att-2", ShortID: "a606", WorkspaceID: "ws-1", GoalID: "goal-1",
				FileName: "wireframe.png", MimeType: "image/png", SizeBytes: 20480,
				StoragePath: "/tmp/teef/wireframe.png",
			},
		},
	}

	msg := "Compare @t:t202 with note @n:n303, output @o:o404, and attachments @a:a505 @a:a606 plus missing @t:zzzz."
	mentions := ExtractEntityMentions(msg, board)
	if len(mentions) != 6 {
		t.Fatalf("expected 6 entity mentions, got %d: %+v", len(mentions), mentions)
	}

	byRaw := make(map[string]EntityMention, len(mentions))
	for _, m := range mentions {
		byRaw[m.Raw] = m
	}
	if m := byRaw["@t:t202"]; !m.Found || m.Kind != "task" || !strings.Contains(m.Content, "Found 2 missing expiry checks") {
		t.Fatalf("unexpected task mention: %+v", m)
	}
	if m := byRaw["@n:n303"]; !m.Found || m.Kind != "note" || !strings.Contains(m.Content, "preserve legacy cookie name") {
		t.Fatalf("unexpected note mention: %+v", m)
	}
	if m := byRaw["@o:o404"]; !m.Found || m.Kind != "output" || !strings.Contains(m.Content, "Rotate signing keys every 30 days.") {
		t.Fatalf("unexpected output mention: %+v", m)
	}
	if m := byRaw["@a:a505"]; !m.Found || m.Kind != "attachment" || !strings.Contains(m.Content, "HttpOnly and SameSite=Lax") {
		t.Fatalf("unexpected text attachment mention: %+v", m)
	}
	if m := byRaw["@a:a606"]; !m.Found || m.Kind != "attachment" || !strings.Contains(m.Content, "/tmp/teef/wireframe.png") {
		t.Fatalf("unexpected binary attachment mention: %+v", m)
	}
	if m := byRaw["@t:zzzz"]; m.Found {
		t.Fatalf("expected missing mention to have Found=false, got %+v", m)
	}

	// Verify BuildOrchestratorPrompts injects full referenced entity content AND displays short IDs in canvas state.
	_, userPrompt := BuildOrchestratorPrompts(domain.OrchestratorConfig{}, ThinkInput{
		Board:    board,
		UserText: msg,
	})
	for _, want := range []string{
		"REFERENCED CANVAS ENTITIES",
		"Found 2 missing expiry checks in auth.go",
		"Remember to preserve legacy cookie name",
		"Rotate signing keys every 30 days.",
		"All session cookies must set HttpOnly and SameSite=Lax.",
		"/tmp/teef/wireframe.png",
		"@g:g101",
		"@t:t202",
		"@n:n303",
		"@o:o404",
		"@a:a505",
	} {
		if !strings.Contains(userPrompt, want) {
			t.Errorf("BuildOrchestratorPrompts missing %q;\ngot:\n%s", want, userPrompt)
		}
	}

	// Verify non-AI fallback inquiry resolves entity mentions cleanly.
	res := ProcessMessage(board, fmt.Sprintf("What does @n:n303 and @a:a505 say?"), nil, nil, nil, nil, Options{})
	last := res.Board.ChatMessages[len(res.Board.ChatMessages)-1]
	if !strings.Contains(last.Text, "preserve legacy cookie name") || !strings.Contains(last.Text, "HttpOnly and SameSite=Lax") {
		t.Fatalf("inquiry reply did not include resolved mention contents: %q", last.Text)
	}
}
