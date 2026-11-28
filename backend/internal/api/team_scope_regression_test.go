package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/orchestrator"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func TestWorkspaceTeamScopingRegression(t *testing.T) {
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	sched := scheduler.New(st, hub, true)
	srv := NewServer(Config{PublicURL: "http://localhost:8080", AuthRequired: false, SimMode: true}, st, hub, sched)
	h := srv.Handler()

	wsA := st.Snapshot().Boards[0].ID
	rrWSB := doReq(h, http.MethodPost, "/api/workspaces", map[string]any{"name": "Workspace B"})
	if rrWSB.Code != http.StatusCreated {
		t.Fatalf("create wsB: %d %s", rrWSB.Code, rrWSB.Body.String())
	}
	var boardB domain.Board
	_ = json.Unmarshal(rrWSB.Body.Bytes(), &boardB)
	wsB := boardB.ID

	// Save teams via store workspace-scoped storage API.
	teamA, err := st.SaveTeamForWorkspace(wsA, domain.AgentTeam{
		ID: "team-reg-a", Name: "Alpha Team", Domain: "Legal",
		Members: []domain.TeamMember{{ID: "m-a", Name: "Clara", Role: "Researcher"}},
	})
	if err != nil {
		t.Fatalf("SaveTeamForWorkspace wsA: %v", err)
	}
	teamB, err := st.SaveTeamForWorkspace(wsB, domain.AgentTeam{
		ID: "team-reg-b", Name: "Beta Team", Domain: "Engineering",
		Members: []domain.TeamMember{{ID: "m-b", Name: "Atlas", Role: "Backend"}},
	})
	if err != nil {
		t.Fatalf("SaveTeamForWorkspace wsB: %v", err)
	}

	// Store queries strictly scope by workspace ID.
	gotA, err := st.TeamsForWorkspace(wsA)
	if err != nil || len(gotA) != 1 || gotA[0].ID != teamA.ID {
		t.Fatalf("store TeamsForWorkspace(wsA) = %+v, err=%v", gotA, err)
	}
	gotB, err := st.TeamsForWorkspace(wsB)
	if err != nil || len(gotB) != 1 || gotB[0].ID != teamB.ID {
		t.Fatalf("store TeamsForWorkspace(wsB) = %+v, err=%v", gotB, err)
	}
	if _, err := st.SaveTeamForWorkspace(wsB, domain.AgentTeam{ID: teamA.ID, Name: "Hijack"}); err == nil {
		t.Fatalf("expected error overwriting wsA team from wsB")
	}
	if err := st.DeleteTeamForWorkspace(wsB, teamA.ID); err == nil {
		t.Fatalf("expected error deleting wsA team from wsB")
	}

	// GET /api/state?workspaceId=wsB returns only wsB's teams, never wsA's.
	rrStateB := doReq(h, http.MethodGet, "/api/state?workspaceId="+wsB, nil)
	if rrStateB.Code != http.StatusOK {
		t.Fatalf("GET /api/state?workspaceId=wsB: %d %s", rrStateB.Code, rrStateB.Body.String())
	}
	var snapB domain.WorkspaceSnapshot
	_ = json.Unmarshal(rrStateB.Body.Bytes(), &snapB)
	if len(snapB.Teams) != 1 || snapB.Teams[0].ID != teamB.ID {
		t.Fatalf("GET /api/state?workspaceId=wsB leaked foreign teams: %+v", snapB.Teams)
	}
	if rrBad := doReq(h, http.MethodGet, "/api/state?workspaceId=missing-ws", nil); rrBad.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown workspaceId on /api/state, got %d", rrBad.Code)
	}

	// GET /api/workspaces/{wsB}/teams/{teamA} must return 404; own team returns 200.
	if rr := doReq(h, http.MethodGet, "/api/workspaces/"+wsB+"/teams/"+teamA.ID, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 reading foreign team by ID, got %d %s", rr.Code, rr.Body.String())
	}
	if rr := doReq(h, http.MethodGet, "/api/workspaces/"+wsA+"/teams/"+teamA.ID, nil); rr.Code != http.StatusOK {
		t.Fatalf("expected 200 reading own team by ID, got %d %s", rr.Code, rr.Body.String())
	}

	// Orchestrator helpers given unfiltered snap.Teams must never leak or switch to another workspace's team.
	allSnap := st.Snapshot()
	bB, _ := st.GetBoard(wsB)
	bB.ActiveTeamID = "" // even with empty activeTeamId, wsB must not fall back to wsA's team
	_, userPrompt := orchestrator.BuildOrchestratorPrompts(domain.OrchestratorConfig{}, orchestrator.ThinkInput{
		Board: bB, Teams: allSnap.Teams, Personas: allSnap.Personas,
	})
	if strings.Contains(userPrompt, "Alpha Team") {
		t.Fatalf("BuildOrchestratorPrompts leaked wsA team into wsB prompt:\n%s", userPrompt)
	}
	resSwitch := orchestrator.ProcessMessage(bB, "switch team to Alpha Team", allSnap.Teams, allSnap.Personas, allSnap.Skills, allSnap.Devices, orchestrator.Options{SimMode: true})
	if resSwitch.Board.ActiveTeamID == teamA.ID {
		t.Fatalf("ProcessMessage switched wsB to foreign team %q", teamA.ID)
	}
	resAISwitch := orchestrator.ApplyAIDecision(bB, "switch team", orchestrator.AIDecision{
		Action: "switch_team", TargetID: "Alpha Team", Reply: "Switched.",
	}, allSnap.Teams, allSnap.Personas, allSnap.Skills, allSnap.Devices, orchestrator.Options{})
	if resAISwitch.Board.ActiveTeamID == teamA.ID {
		t.Fatalf("ApplyAIDecision switched wsB to foreign team %q", teamA.ID)
	}

	// Persisted state where wsB's ActiveTeamID points to wsA's already-scoped team is repaired on reload.
	statePath := filepath.Join(t.TempDir(), "hub-state.json")
	fp := store.NewFilePersistence(statePath)
	stFile, err := store.New(context.Background(), fp, false)
	if err != nil {
		t.Fatalf("store.New file: %v", err)
	}
	_ = stFile.Mutate(func(s *domain.WorkspaceSnapshot) error {
		s.Boards = []domain.Board{
			{ID: "ws-1", Name: "One", ActiveTeamID: "t-1"},
			{ID: "ws-2", Name: "Two", ActiveTeamID: "t-1"}, // cross-workspace reference!
		}
		s.Teams = []domain.AgentTeam{
			{ID: "t-1", AllowedWorkspaceIDs: []string{"ws-1"}, Name: "Shared Leak", Members: []domain.TeamMember{{ID: "m1", Name: "Ada"}}},
		}
		return nil
	})
	reloaded, err := store.New(context.Background(), fp, false)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	rSnap := reloaded.Snapshot()
	if t1 := rSnap.TeamsForWorkspace("ws-1"); len(t1) != 1 || t1[0].ID != "t-1" {
		t.Fatalf("ws-1 should see its team: %+v", t1)
	}
	if t2 := rSnap.TeamsForWorkspace("ws-2"); len(t2) != 0 {
		t.Fatalf("ws-2 must not see ws-1's team: %+v", t2)
	}
	b2, _ := reloaded.GetBoard("ws-2")
	if b2.ActiveTeamID != "" {
		t.Fatalf("expected ws-2 foreign ActiveTeamID cleared, got %q", b2.ActiveTeamID)
	}
	if b2s := rSnap.Boards[1]; b2s.ActiveTeamID != "" {
		t.Fatalf("expected persisted ws-2 ActiveTeamID cleared, got %q", b2s.ActiveTeamID)
	}
}
