package orchestrator

import (
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/store"
)

func TestParseAIDecisionAndApplyChatVsDispatch(t *testing.T) {
	// 1. Plain prose falls back safely to chat
	plain := ParseAIDecision("Hey! Ready whenever you want to plan the backend.")
	if plain.Action != "chat" || plain.Reply == "" {
		t.Fatalf("expected safe chat fallback, got %+v", plain)
	}

	// 2. Fenced JSON parses cleanly
	fenced := "```json\n{\"reply\":\"Let's discuss first.\",\"intentTag\":\"Plan\",\"action\":\"chat\"}\n```"
	d := ParseAIDecision(fenced)
	if d.Action != "chat" || d.IntentTag != "Plan" || d.Reply != "Let's discuss first." {
		t.Fatalf("unexpected parsed decision: %+v", d)
	}

	// 3. Apply chat decision does NOT mutate empty board
	board := store.CreateBlankBoard("Main Workspace", "team-1")
	teams := []domain.AgentTeam{{
		ID:     "team-1",
		Name:   "Core",
		Domain: "Engineering",
		Members: []domain.TeamMember{{
			ID: "mem-1", Name: "Ada", Role: "Go Backend Engineer", Monogram: "AD", AccentHex: "#E05A47",
			CliRuntime: "Claude Code", Model: "opus", EffortLevel: "high", Autonomy: "ask_risky",
		}},
	}}
	devices := []domain.ClientDevice{{
		ID: "dev-1", Name: "ashimmac.local", Status: "online", InstalledClis: []string{"Claude Code"},
		Directories: []domain.DeviceDirectory{{ID: "dir-1", Path: "/Users/odin/repo", RepoName: "repo"}},
	}}

	resChat := ApplyAIDecision(board, "hi", d, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{})
	if len(resChat.SpawnedPods) != 0 || len(resChat.Board.Nodes) != 0 {
		t.Fatalf("chat decision mutated board: pods=%d nodes=%d", len(resChat.SpawnedPods), len(resChat.Board.Nodes))
	}

	// 4. Apply dispatch_goal spawns tailored AI task for Ada
	dispatchDec := ParseAIDecision(`{
		"reply": "Dispatching Ada to implement rate limiting on /Users/odin/repo.",
		"intentTag": "Goal",
		"action": "dispatch_goal",
		"goal": {
			"title": "API Rate Limiting",
			"estimatedSeconds": 300,
			"tasks": [{
				"memberName": "Ada",
				"title": "Add token-bucket middleware",
				"prompt": "Implement per-IP token bucket rate limiting in server.go",
				"deviceHandle": "ashimmac.local",
				"workingDir": "/Users/odin/repo",
				"steps": ["Add limiter package", "Wire HTTP middleware", "Add unit tests"],
				"estimatedSeconds": 240
			}]
		}
	}`)
	resDispatch := ApplyAIDecision(board, "go ahead and implement rate limiting", dispatchDec, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{})
	if len(resDispatch.SpawnedPods) != 1 {
		t.Fatalf("expected 1 spawned pod, got %d", len(resDispatch.SpawnedPods))
	}
	pod := resDispatch.SpawnedPods[0]
	if pod.Persona != "Ada" || pod.Title != "Add token-bucket middleware" || len(pod.Steps) != 3 {
		t.Fatalf("unexpected tailored pod: %+v", pod)
	}
	if pod.EstimatedSeconds != 240 {
		t.Fatalf("expected pod EstimatedSeconds=240, got %d", pod.EstimatedSeconds)
	}
	if pod.DeviceID != "dev-1" || pod.WorkingDir != "/Users/odin/repo" {
		t.Fatalf("unexpected device routing: device=%q dir=%q", pod.DeviceID, pod.WorkingDir)
	}

	// 5. BuildOrchestratorPrompts includes elapsed time, estimates, progress %, and benchmarks
	resDispatch.Board.Nodes = append(resDispatch.Board.Nodes, domain.CanvasNode{
		ID: "agent-done", Type: "agent", Persona: "David", RoleLabel: "QA", Title: "Audit",
		Status: "done", ElapsedSeconds: 135, EstimatedSeconds: 120,
		Steps: []domain.AgentStep{{ID: "s1", Label: "Done", Done: true}},
	})
	_, userPrompt := BuildOrchestratorPrompts(domain.OrchestratorConfig{}, ThinkInput{
		Board:    resDispatch.Board,
		UserText: "how long will it take?",
		Teams:    teams,
		Devices:  devices,
	})
	for _, want := range []string{"elapsed=2m 15s", "est=4m 00s", "Completed Pod Timing Benchmarks", "Remaining steps:"} {
		if !strings.Contains(userPrompt, want) {
			t.Fatalf("expected prompt to include %q; got:\n%s", want, userPrompt)
		}
	}
}
