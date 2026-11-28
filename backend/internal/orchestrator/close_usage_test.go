package orchestrator

import (
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// The close review totals the token use and cost its pods reported.
func TestCloseReviewTotalsAgentUsage(t *testing.T) {
	board := &domain.Board{ID: "ws-1", Nodes: []domain.CanvasNode{
		{ID: "goal-1", Type: "goal", Title: "Ship it", Status: "orchestrating", SpawnedTaskIDs: []string{"pod-1", "pod-2"}},
		{ID: "pod-1", Type: "agent", Persona: "Ada", Title: "UI", Status: "done", Usage: &domain.PodUsage{Runs: 2, Turns: 30, CostUSD: 1.5, OutputTokens: 20000, CacheReadTokens: 900000, CacheWriteTokens: 80000}},
		{ID: "pod-2", Type: "agent", Persona: "David", Title: "API", Status: "done", Usage: &domain.PodUsage{Runs: 1, Turns: 10, CostUSD: 0.25, OutputTokens: 5000, CacheReadTokens: 150000}},
	}}
	BuildCloseReview(board, "goal-1")
	var doc string
	for _, n := range board.Nodes {
		if n.Type == "diff" {
			for _, l := range n.Lines {
				doc += l.Content + "\n"
			}
		}
	}
	if !strings.Contains(doc, "**Agent usage:** $1.75 at API rates · 40 turns · 1.2M tokens over 3 run(s)") {
		t.Fatalf("close review missing agent usage line:\n%s", doc)
	}
}
