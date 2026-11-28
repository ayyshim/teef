package orchestrator

import (
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/store"
)

func TestSuggestionsPrioritizePendingApprovalsAndLatestOrchestratorMessage(t *testing.T) {
	// 1. Pending plan approval is prioritized first with approve_plan actionType.
	planBoard := domain.Board{
		ID: "ws-1",
		Nodes: []domain.CanvasNode{
			{
				ID: "goal-plan-1", ShortID: "g111", Type: "goal", Title: "Migrate Sessions", Status: "plan",
				Plan: &domain.GoalPlan{EstimatedSeconds: 180, Tasks: []domain.PlannedTask{{ID: "pt1", Title: "Migrate", OwnerName: "Ada", EstimatedSeconds: 180}}},
			},
		},
	}
	resPlan := ComputeContextAwareSuggestions(planBoard, nil, nil, nil, nil, false)
	if len(resPlan.ActionSuggestions) < 2 {
		t.Fatalf("expected plan approval suggestions, got %+v", resPlan.ActionSuggestions)
	}
	if resPlan.ActionSuggestions[0].ActionType != "approve_plan" || resPlan.ActionSuggestions[0].TargetID != "goal-plan-1" {
		t.Fatalf("expected first suggestion to be approve_plan for goal-plan-1, got %+v", resPlan.ActionSuggestions[0])
	}

	// 2. Pending close review is prioritized first with approve_close actionType.
	closeBoard := domain.Board{
		ID: "ws-1",
		Nodes: []domain.CanvasNode{
			{
				ID: "goal-close-1", ShortID: "g222", Type: "goal", Title: "Canvas Polish", Status: "close_review",
				CloseReview: &domain.CloseReview{Status: "pending_approval", SummaryDocID: "diff-sum", FilePath: "summary/canvas-polish-what-was-done.md"},
			},
			{ID: "diff-sum", ShortID: "o999", Type: "diff", FilePath: "summary/canvas-polish-what-was-done.md", ReviewStatus: "pending"},
		},
	}
	resClose := ComputeContextAwareSuggestions(closeBoard, nil, nil, nil, nil, false)
	if len(resClose.ActionSuggestions) < 2 {
		t.Fatalf("expected close review suggestions, got %+v", resClose.ActionSuggestions)
	}
	if resClose.ActionSuggestions[0].ActionType != "approve_close" || resClose.ActionSuggestions[0].TargetID != "goal-close-1" {
		t.Fatalf("expected first suggestion to be approve_close, got %+v", resClose.ActionSuggestions[0])
	}
	if !strings.Contains(resClose.ActionSuggestions[1].Prompt, "@o:o999") {
		t.Fatalf("expected second suggestion to reference summary doc @o:o999, got %+v", resClose.ActionSuggestions[1])
	}

	// 3. Latest orchestrator message asking Operator to choose between two options surfaces those options.
	choiceBoard := domain.Board{
		ID: "ws-1",
		ChatMessages: []domain.ChatMessage{
			{ID: "c1", Sender: "operator", Text: "How should we store attachments?"},
			{
				ID: "c2", Sender: "orchestrator", IntentTag: "Chat",
				Text: "Which storage backend do you prefer?\n1. Local disk under ~/.teef/attachments (zero external deps)\n2. S3-compatible object storage with signed URLs",
			},
		},
	}
	resChoice := ComputeContextAwareSuggestions(choiceBoard, nil, nil, nil, nil, false)
	if len(resChoice.ActionSuggestions) < 3 {
		t.Fatalf("expected option decision suggestions, got %+v", resChoice.ActionSuggestions)
	}
	if !strings.Contains(strings.ToLower(resChoice.ActionSuggestions[0].Prompt), "local disk") ||
		!strings.Contains(strings.ToLower(resChoice.ActionSuggestions[1].Prompt), "s3-compatible") {
		t.Fatalf("expected extracted options in first two suggestions, got %+v", resChoice.ActionSuggestions)
	}
	if resChoice.ActionSuggestions[0].Kind != "decision" {
		t.Fatalf("expected kind=decision, got %+v", resChoice.ActionSuggestions[0])
	}

	// 4. Latest orchestrator message reporting an error suggests diagnosing root cause & retry (not unrelated actions).
	errBoard := domain.Board{
		ID: "ws-1",
		ChatMessages: []domain.ChatMessage{
			{
				ID: "c3", Sender: "orchestrator", IntentTag: "Error",
				Text: "Ada hit an error on 'Build API': go test failed with data race in hub.go.",
			},
		},
	}
	resErr := ComputeContextAwareSuggestions(errBoard, nil, nil, nil, nil, false)
	if len(resErr.ActionSuggestions) < 2 {
		t.Fatalf("expected error recovery suggestions, got %+v", resErr.ActionSuggestions)
	}
	if !strings.Contains(strings.ToLower(resErr.ActionSuggestions[0].Label), "diagnose") {
		t.Fatalf("expected diagnose root cause first on error message, got %+v", resErr.ActionSuggestions)
	}

	// 5. Latest orchestrator message proposing a plan suggests proceeding or adjusting scope.
	proposalBoard := domain.Board{
		ID: "ws-1",
		ChatMessages: []domain.ChatMessage{
			{
				ID: "c4", Sender: "orchestrator", IntentTag: "Plan",
				Text: "Here is my proposed breakdown for Ada and Mateo (~4 min). Shall I create this plan?",
			},
		},
	}
	resProp := ComputeContextAwareSuggestions(proposalBoard, nil, nil, nil, nil, false)
	if len(resProp.ActionSuggestions) < 2 || !strings.Contains(strings.ToLower(resProp.ActionSuggestions[0].Label), "go ahead") {
		t.Fatalf("expected proceed decision suggestion on plan proposal, got %+v", resProp.ActionSuggestions)
	}
}

func TestSuggestionsPreferPersonaDefaultCLI(t *testing.T) {
	devices := []domain.ClientDevice{{ID: "d1", Status: "online", InstalledClis: []string{"Claude Code", "Gemini CLI"}}}
	board := domain.Board{ID: "ws-1"}
	suggest := func(team domain.AgentTeam) map[string]string {
		res := ComputeContextAwareSuggestions(board, &team, store.DefaultPersonas(), store.DefaultSkills(), devices, false)
		got := map[string]string{}
		for _, a := range res.AgentSuggestions {
			got[a.PersonaID] = a.CliRuntime
		}
		return got
	}

	content := suggest(domain.AgentTeam{ID: "t1", Domain: "Content & Marketing"})
	if len(content) != 3 {
		t.Fatalf("expected 3 content suggestions, got %v", content)
	}
	for id, cli := range content {
		if cli != "Claude Code" {
			t.Errorf("content persona %s suggested %q, want Claude Code", id, cli)
		}
	}

	// A non-max Engineering persona has no default CLI and keeps today's Gemini preference.
	eng := suggest(domain.AgentTeam{ID: "t2", Domain: "Engineering"})
	for id, cli := range eng {
		for _, p := range store.DefaultPersonas() {
			if p.ID == id && p.DefaultEffort != "max" && cli != "Gemini CLI" {
				t.Errorf("engineering persona %s suggested %q, want Gemini CLI", id, cli)
			}
		}
	}
	if len(eng) == 0 {
		t.Fatal("expected engineering suggestions")
	}
}
