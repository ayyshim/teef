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
	resPlan := ApplyAIDecision(board, "go ahead and implement rate limiting", dispatchDec, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{})
	if len(resPlan.SpawnedPods) != 0 {
		t.Fatalf("expected 0 pods started before plan approval, got %d", len(resPlan.SpawnedPods))
	}
	var goalID string
	for _, n := range resPlan.Board.Nodes {
		if n.Type == "goal" {
			goalID = n.ID
			if n.Status != "plan" || n.Plan == nil || len(n.Plan.Tasks) != 1 {
				t.Fatalf("expected persisted plan in 'plan' state, got %+v", n)
			}
		}
	}
	resDispatch, err := ApproveGoalPlan(resPlan.Board, goalID, nil, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, false)
	if err != nil {
		t.Fatalf("ApproveGoalPlan: %v", err)
	}
	if len(resDispatch.SpawnedPods) != 1 {
		t.Fatalf("expected 1 spawned pod after plan approval, got %d", len(resDispatch.SpawnedPods))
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

	// 5. BuildOrchestratorPrompts includes elapsed time, estimates, progress %, result summary, and benchmarks
	resDispatch.Board.Nodes = append(resDispatch.Board.Nodes, domain.CanvasNode{
		ID: "agent-done", Type: "agent", Persona: "David", RoleLabel: "QA", Title: "Audit",
		Status: "done", ElapsedSeconds: 135, EstimatedSeconds: 120,
		ResultSummary: "Audited 14 endpoints; zero auth regressions.",
		Steps:         []domain.AgentStep{{ID: "s1", Label: "Done", Done: true}},
	})
	_, userPrompt := BuildOrchestratorPrompts(domain.OrchestratorConfig{}, ThinkInput{
		Board:    resDispatch.Board,
		UserText: "how long will it take?",
		Teams:    teams,
		Devices:  devices,
	})
	for _, want := range []string{"elapsed=2m 15s", "est=4m 00s", "Completed Pod Timing Benchmarks", "Remaining steps:", "Result summary: Audited 14 endpoints"} {
		if !strings.Contains(userPrompt, want) {
			t.Fatalf("expected prompt to include %q; got:\n%s", want, userPrompt)
		}
	}

	// 6. DAG dependsOn queues downstream pods until upstream siblings finish
	teams[0].Members = append(teams[0].Members, domain.TeamMember{
		ID: "mem-2", Name: "Mateo", Role: "Tech Lead", Monogram: "MA", AccentHex: "#2563EB",
		CliRuntime: "Claude Code", Model: "opus", EffortLevel: "high", Autonomy: "ask_risky",
	})
	dagDec := ParseAIDecision(`{
		"reply": "Ada will audit first, then Mateo will synthesize.",
		"intentTag": "Goal",
		"action": "dispatch_goal",
		"goal": {
			"title": "Spec Sync",
			"tasks": [
				{
					"memberName": "Ada",
					"title": "Audit backend",
					"prompt": "Audit backend endpoints",
					"ownedPaths": ["docs/backend-audit.md"],
					"estimatedSeconds": 120
				},
				{
					"memberName": "Mateo",
					"title": "Update system design doc",
					"prompt": "Merge audits into system_design.md",
					"ownedPaths": ["system_design.md"],
					"dependsOn": ["Ada"],
					"estimatedSeconds": 180
				}
			]
		}
	}`)
	resDAGPlan := ApplyAIDecision(board, "sync spec", dagDec, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{})
	if len(resDAGPlan.SpawnedPods) != 0 {
		t.Fatalf("expected 0 pods started before DAG plan approval, got %+v", resDAGPlan.SpawnedPods)
	}
	var dagGoalID string
	for _, n := range resDAGPlan.Board.Nodes {
		if n.Type == "goal" {
			dagGoalID = n.ID
		}
	}
	resDAG, err := ApproveGoalPlan(resDAGPlan.Board, dagGoalID, nil, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, false)
	if err != nil {
		t.Fatalf("ApproveGoalPlan DAG: %v", err)
	}
	if len(resDAG.SpawnedPods) != 1 || resDAG.SpawnedPods[0].Persona != "Ada" {
		t.Fatalf("expected only Ada to dispatch immediately after plan approval, got %+v", resDAG.SpawnedPods)
	}
	var mateoNode *domain.CanvasNode
	for i := range resDAG.Board.Nodes {
		if resDAG.Board.Nodes[i].Type == "agent" && resDAG.Board.Nodes[i].Persona == "Mateo" {
			mateoNode = &resDAG.Board.Nodes[i]
		}
	}
	if mateoNode == nil || mateoNode.Status != "queued" || !strings.Contains(mateoNode.WaitingOn, "Ada") {
		t.Fatalf("expected Mateo queued waiting on Ada, got %+v", mateoNode)
	}
	if len(mateoNode.OwnedPaths) != 1 || mateoNode.OwnedPaths[0] != "system_design.md" {
		t.Fatalf("expected Mateo OwnedPaths=[system_design.md], got %+v", mateoNode.OwnedPaths)
	}

	// 7. clear_canvas removes independent finished task pods while preserving Shared Team Memory
	bWithTasks := store.CreateBlankBoard("Main", "team-1")
	bWithTasks.Nodes = []domain.CanvasNode{
		{ID: "agent-1", Type: "agent", Persona: "Ada", Title: "Standalone 1", Status: "done"},
		{ID: "agent-2", Type: "agent", Persona: "Mateo", Title: "Standalone 2", Status: "done"},
		{ID: "mem-1", Type: "memory", Title: "Shared Team Memory", Entries: []domain.MemoryEntry{{ID: "m1", Category: "Decision", Text: "Use Go"}}},
	}
	clearDec := ParseAIDecision(`{"reply":"Cleared both finished task pods from canvas.","intentTag":"Workspace","action":"clear_canvas"}`)
	resClear := ApplyAIDecision(bWithTasks, "clear canvas", clearDec, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{})
	if len(resClear.Board.Nodes) != 1 || resClear.Board.Nodes[0].Type != "memory" {
		t.Fatalf("expected only memory node preserved after clear_canvas, got %+v", resClear.Board.Nodes)
	}

	// 8. disband_task with targetId="done" clears all finished independent pods
	disbandDoneDec := ParseAIDecision(`{"reply":"Removed finished pods.","intentTag":"Disband","action":"disband_task","targetId":"done"}`)
	resDisbandDone := ApplyAIDecision(bWithTasks, "remove finished pods", disbandDoneDec, teams, store.DefaultPersonas(), store.DefaultSkills(), devices, Options{})
	if len(resDisbandDone.DisbandPods) != 2 {
		t.Fatalf("expected 2 finished pods removed, got %d", len(resDisbandDone.DisbandPods))
	}
}

func TestOrchestratorSendsBrowserWorkToManagedBrowser(t *testing.T) {
	sys, _ := BuildOrchestratorPrompts(domain.OrchestratorConfig{}, ThinkInput{Board: store.CreateBlankBoard("Main", "team-1")})
	for _, want := range []string{"teef-browser tools", `Never write "use Playwright"`} {
		if !strings.Contains(sys, want) {
			t.Fatalf("orchestrator prompt missing %q", want)
		}
	}
}

func TestOrchestratorPromptListsAllPresetPersonas(t *testing.T) {
	_, user := BuildOrchestratorPrompts(domain.OrchestratorConfig{}, ThinkInput{
		Board:    store.CreateBlankBoard("Main Workspace", ""),
		Personas: store.DefaultPersonas(),
	})
	if !strings.Contains(user, "Brand Voice Strategist") {
		t.Fatalf("LIBRARY PERSONAS is missing the last preset persona:\n%s", user)
	}
}
