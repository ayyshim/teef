package scheduler

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func newTestStore(t *testing.T, snap domain.WorkspaceSnapshot) *store.Store {
	t.Helper()
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	if err := st.Mutate(func(s *domain.WorkspaceSnapshot) error {
		*s = snap
		return nil
	}); err != nil {
		t.Fatalf("store.Mutate: %v", err)
	}
	return st
}

func TestBuildDispatchPayloadIncludesGoalSiblingsGuardrailsAndHandoffs(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{
		Teams: []domain.AgentTeam{{
			ID:          "team-1",
			WorkspaceID: "ws-1",
			Name:        "Core",
			Guardrails:  []string{"Always run go test before finishing"},
			Members: []domain.TeamMember{
				{ID: "m-1", Name: "Ada", Role: "Backend", Autonomy: "full_auto", CustomInstructions: "Prefer stdlib."},
				{ID: "m-2", Name: "Mateo", Role: "Tech Lead", Autonomy: "ask_risky"},
			},
		}},
		Boards: []domain.Board{{
			ID:           "ws-1",
			Name:         "Main",
			ActiveTeamID: "team-1",
			Nodes: []domain.CanvasNode{
				{
					ID: "goal-1", Type: "goal", Title: "Sync System Design", Prompt: "Audit and update system_design.md",
					Status: "orchestrating", TargetBranch: "workstream/sync-system-design",
					SpawnedTaskIDs: []string{"pod-ada", "pod-mateo"},
				},
				{
					ID: "pod-ada", Type: "agent", MemberID: "m-1", Persona: "Ada", RoleLabel: "Backend",
					Title: "Audit backend", Status: "done", OwnedPaths: []string{"docs/backend.md"},
					ResultSummary: "Documented 12 new HTTP routes and WS frames in docs/backend.md.",
				},
				{
					ID: "diff-ada", Type: "diff", SourceAgentID: "pod-ada", FilePath: "docs/backend.md",
					AuthorAgent: "Ada", ReviewStatus: "pending",
				},
				{
					ID: "pod-mateo", Type: "agent", MemberID: "m-2", Persona: "Mateo", RoleLabel: "Tech Lead",
					Title: "Update system_design.md", Summary: "Merge audit notes into system_design.md",
					Status: "queued", DeviceID: "dev-1", WorkingDir: "/repo",
					CliRuntime: "Claude Code", Model: "opus", EffortLevel: "high",
					OwnedPaths: []string{"system_design.md"},
					SessionID:  "sess-1234",
					Steps: []domain.AgentStep{
						{ID: "s1", Label: "Read audit reports"},
						{ID: "s2", Label: "Update spec sections"},
					},
				},
				{
					ID: "mem-1", Type: "memory", Title: "Shared Memory",
					Entries: []domain.MemoryEntry{{ID: "e1", Category: "Constraint", Text: "Keep docs concise"}},
				},
			},
			Edges: []domain.CanvasEdge{
				{ID: "e-goal-1", SourceID: "goal-1", TargetID: "pod-ada", Kind: "dependency"},
				{ID: "e-goal-2", SourceID: "goal-1", TargetID: "pod-mateo", Kind: "dependency"},
				{ID: "e-handoff", SourceID: "pod-ada", TargetID: "pod-mateo", Kind: "dependency", Label: "Handoff"},
			},
		}},
	})
	hub := ws.NewHub()
	sc := New(st, hub, false)

	snap := st.Snapshot()
	var mateo domain.CanvasNode
	for _, n := range snap.Boards[0].Nodes {
		if n.ID == "pod-mateo" {
			mateo = n
		}
	}

	p := sc.buildDispatchPayload("ws-1", mateo)
	if p.GoalTitle != "Sync System Design" || p.TargetBranch != "workstream/sync-system-design" {
		t.Fatalf("missing parent goal metadata: %+v", p)
	}
	if len(p.TeamGuardrails) != 1 || p.TeamGuardrails[0] != "Always run go test before finishing" {
		t.Fatalf("missing team guardrails: %+v", p.TeamGuardrails)
	}
	if len(p.Steps) != 2 || p.Steps[0] != "Read audit reports" {
		t.Fatalf("missing steps: %+v", p.Steps)
	}
	if len(p.OwnedPaths) != 1 || p.OwnedPaths[0] != "system_design.md" {
		t.Fatalf("missing ownedPaths: %+v", p.OwnedPaths)
	}
	if len(p.SiblingTasks) != 1 || !strings.Contains(p.SiblingTasks[0], "Ada") {
		t.Fatalf("missing sibling tasks: %+v", p.SiblingTasks)
	}
	if len(p.UpstreamHandoffs) != 1 || !strings.Contains(p.UpstreamHandoffs[0], "Documented 12 new HTTP routes") || !strings.Contains(p.UpstreamHandoffs[0], "docs/backend.md") {
		t.Fatalf("missing upstream handoffs: %+v", p.UpstreamHandoffs)
	}
	if p.SessionID != "sess-1234" {
		t.Fatalf("expected SessionID=sess-1234, got %q", p.SessionID)
	}
}

func TestHandleJobCompletedPersistsSummarySessionAndUnblocksDownstream(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{
		Boards: []domain.Board{{
			ID:   "ws-1",
			Name: "Main",
			Nodes: []domain.CanvasNode{
				{ID: "goal-1", Type: "goal", Title: "Sync", Status: "orchestrating", SpawnedTaskIDs: []string{"pod-1", "pod-2"}},
				{ID: "pod-1", Type: "agent", Persona: "Ada", Title: "Audit", Status: "running", Steps: []domain.AgentStep{{ID: "s1", Label: "Audit"}}},
				{ID: "pod-2", Type: "agent", Persona: "Mateo", Title: "Merge", Status: "queued", WaitingOn: "Waiting on Ada (running)"},
			},
			Edges: []domain.CanvasEdge{
				{ID: "e1", SourceID: "goal-1", TargetID: "pod-1", Kind: "dependency"},
				{ID: "e2", SourceID: "goal-1", TargetID: "pod-2", Kind: "dependency"},
				{ID: "e3", SourceID: "pod-1", TargetID: "pod-2", Kind: "dependency"},
			},
		}},
	})
	hub := ws.NewHub()
	sc := New(st, hub, false)

	// 1. JOB_STARTED binds SessionID
	startRaw, _ := json.Marshal(protocol.JobStatusPayload{SessionID: "sess-ada-1"})
	sc.HandleDeviceFrame("dev-1", protocol.DeviceFrame{
		Type: protocol.FrameJobStarted, WorkspaceID: "ws-1", NodeID: "pod-1", Payload: startRaw,
	})

	// 2. JOB_COMPLETED persists ResultSummary and unblocks pod-2
	doneRaw, _ := json.Marshal(protocol.JobStatusPayload{
		SessionID:     "sess-ada-1",
		ResultSummary: "Finished backend audit cleanly.",
	})
	sc.HandleDeviceFrame("dev-1", protocol.DeviceFrame{
		Type: protocol.FrameJobCompleted, WorkspaceID: "ws-1", NodeID: "pod-1", Payload: doneRaw,
	})

	board, ok := st.GetBoard("ws-1")
	if !ok {
		t.Fatal("board not found")
	}
	var pod1, pod2 domain.CanvasNode
	for _, n := range board.Nodes {
		if n.ID == "pod-1" {
			pod1 = n
		}
		if n.ID == "pod-2" {
			pod2 = n
		}
	}
	if pod1.SessionID != "sess-ada-1" || pod1.ResultSummary != "Finished backend audit cleanly." || pod1.Status != "done" {
		t.Fatalf("unexpected pod1 state: %+v", pod1)
	}
	if pod2.Status != "running" || pod2.WaitingOn != "" {
		t.Fatalf("expected pod2 unblocked to running, got status=%q waitingOn=%q", pod2.Status, pod2.WaitingOn)
	}
	if len(board.ChatMessages) != 1 || !strings.Contains(board.ChatMessages[0].Text, "Finished backend audit cleanly.") || !strings.Contains(board.ChatMessages[0].Text, "Handoff triggered") {
		t.Fatalf("expected proactive Orchestrator completion + handoff chat update, got %+v", board.ChatMessages)
	}

	// 3. Completing pod-2 finishes the parent goal and emits Goal Complete wrap-up in Orchestrator chat
	done2Raw, _ := json.Marshal(protocol.JobStatusPayload{ResultSummary: "Merged audit into system_design.md."})
	sc.HandleDeviceFrame("dev-1", protocol.DeviceFrame{
		Type: protocol.FrameJobCompleted, WorkspaceID: "ws-1", NodeID: "pod-2", Payload: done2Raw,
	})
	board, _ = st.GetBoard("ws-1")
	if len(board.ChatMessages) != 3 || !strings.Contains(board.ChatMessages[2].Text, "Goal complete") {
		t.Fatalf("expected pod-2 completion + Goal complete wrap-up messages, got %d messages: %+v", len(board.ChatMessages), board.ChatMessages)
	}
}

func TestDiffProducedOnlyShowsArtifactsDocsPlansAndReviewsOnCanvas(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{
		Boards: []domain.Board{{
			ID:   "ws-1",
			Name: "Main",
			Nodes: []domain.CanvasNode{
				{ID: "pod-1", Type: "agent", Persona: "Ada", RoleLabel: "Backend", Title: "Refactor & Document", Status: "running"},
			},
		}},
	})
	sc := New(st, ws.NewHub(), false)

	// 1. Regular code file edit -> tracked on pod.ModifiedFiles, NO canvas diff card created
	codeDiff, _ := json.Marshal(protocol.DiffProducedPayload{
		FilePath: "backend/internal/api/server.go",
		Language: "go",
		Lines:    []domain.DiffLine{{ID: "l1", Type: "add", LineNumber: 10, Content: "// ok"}},
	})
	sc.HandleDeviceFrame("dev-1", protocol.DeviceFrame{
		Type: protocol.FrameDiffProduced, WorkspaceID: "ws-1", NodeID: "pod-1", Payload: codeDiff,
	})

	board, _ := st.GetBoard("ws-1")
	if len(board.Nodes) != 1 {
		t.Fatalf("expected no canvas card for code file server.go, got %d nodes", len(board.Nodes))
	}
	if board.Nodes[0].FilesTouched != 1 || len(board.Nodes[0].ModifiedFiles) != 1 || board.Nodes[0].ModifiedFiles[0] != "backend/internal/api/server.go" {
		t.Fatalf("expected server.go tracked on pod.ModifiedFiles, got %+v", board.Nodes[0])
	}

	// 2. Plan / documentation / review artifact -> shown on canvas as ready (approved, no mandatory gate)
	docDiff, _ := json.Marshal(protocol.DiffProducedPayload{
		FilePath: "docs/migration_plan.md",
		Language: "markdown",
		Lines:    []domain.DiffLine{{ID: "l2", Type: "add", LineNumber: 1, Content: "# Migration Plan"}},
	})
	sc.HandleDeviceFrame("dev-1", protocol.DeviceFrame{
		Type: protocol.FrameDiffProduced, WorkspaceID: "ws-1", NodeID: "pod-1", Payload: docDiff,
	})

	board, _ = st.GetBoard("ws-1")
	if len(board.Nodes) != 2 {
		t.Fatalf("expected artifact canvas card for docs/migration_plan.md, got %d nodes", len(board.Nodes))
	}
	card := board.Nodes[1]
	if card.Type != "diff" || card.ReviewStatus != "approved" || !strings.Contains(card.Summary, "Plan") {
		t.Fatalf("expected ready Plan artifact card (no mandatory approval), got %+v", card)
	}
	if board.Nodes[0].FilesTouched != 2 {
		t.Fatalf("expected pod.FilesTouched=2 unique files, got %d", board.Nodes[0].FilesTouched)
	}
}

func TestBuildDispatchPayloadUsesOwnWorkspaceTeam(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{
		Teams: []domain.AgentTeam{
			{
				ID:                  "team-shared",
				AllowedWorkspaceIDs: []string{"ws-a"},
				Name:                "Team A",
				Guardrails:          []string{"Guardrail A only"},
				Members: []domain.TeamMember{
					{ID: "mem-dup", Name: "Ada", Role: "Backend", Autonomy: "ask_always", CustomInstructions: "WS A instructions"},
				},
			},
			{
				ID:                  "team-shared--ws-b",
				AllowedWorkspaceIDs: []string{"ws-b"},
				Name:                "Team B",
				Guardrails:          []string{"Guardrail B only"},
				Members: []domain.TeamMember{
					{ID: "mem-dup", Name: "Ada", Role: "Backend", Autonomy: "full_auto", CustomInstructions: "WS B instructions"},
				},
			},
		},
		Boards: []domain.Board{
			{ID: "ws-a", Name: "A", ActiveTeamID: "team-shared"},
			{
				ID:           "ws-b",
				Name:         "B",
				ActiveTeamID: "team-shared--ws-b",
				Nodes: []domain.CanvasNode{
					{ID: "pod-b", Type: "agent", MemberID: "mem-dup", Persona: "Ada", RoleLabel: "Backend", Title: "Build B"},
				},
			},
		},
	})
	sc := New(st, ws.NewHub(), false)
	pod := st.Snapshot().Boards[1].Nodes[0]

	p := sc.buildDispatchPayload("ws-b", pod)
	if p.Autonomy != "full_auto" {
		t.Fatalf("expected ws-b autonomy full_auto, got %q", p.Autonomy)
	}
	if len(p.TeamGuardrails) != 1 || p.TeamGuardrails[0] != "Guardrail B only" {
		t.Fatalf("expected ws-b guardrails, got %+v", p.TeamGuardrails)
	}
	if !strings.Contains(p.PersonaInstructions, "WS B instructions") || strings.Contains(p.PersonaInstructions, "WS A instructions") {
		t.Fatalf("expected only ws-b custom instructions, got %q", p.PersonaInstructions)
	}
}
