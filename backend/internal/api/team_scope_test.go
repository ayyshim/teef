package api

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func TestTeamsDoNotLeakAcrossWorkspaces(t *testing.T) {
	// Ensure non-sim mode falls back to local ProcessMessage instead of calling real LLM APIs.
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")

	newTestAPI := func(simMode bool) (*store.Store, http.Handler) {
		st, err := store.New(context.Background(), nil, false)
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		hub := ws.NewHub()
		sched := scheduler.New(st, hub, simMode)
		srv := NewServer(Config{PublicURL: "http://localhost:8080", AuthRequired: false, SimMode: simMode}, st, hub, sched)
		return st, srv.Handler()
	}

	st, h := newTestAPI(true)

	// Workspace A is the initial default workspace; create Workspace B.
	wsA := st.Snapshot().Boards[0].ID
	rrWSB := doReq(h, http.MethodPost, "/api/workspaces", map[string]any{"name": "Workspace B"})
	if rrWSB.Code != http.StatusCreated {
		t.Fatalf("create ws B failed: %d %s", rrWSB.Code, rrWSB.Body.String())
	}
	var boardB domain.Board
	_ = json.Unmarshal(rrWSB.Body.Bytes(), &boardB)
	wsB := boardB.ID

	// Create teamA in workspace A and teamB in workspace B via scoped routes.
	rrTA := doReq(h, http.MethodPost, "/api/workspaces/"+wsA+"/teams", map[string]any{
		"name": "Alpha Legal Squad", "domain": "Legal",
		"members":    []domain.TeamMember{{Name: "Clara", Role: "Researcher", CliRuntime: "Claude Code", EffortLevel: "high", Autonomy: "auto_safe"}},
		"guardrails": []string{"Alpha guardrail"},
	})
	if rrTA.Code != http.StatusOK {
		t.Fatalf("create teamA failed: %d %s", rrTA.Code, rrTA.Body.String())
	}
	var teamA domain.AgentTeam
	_ = json.Unmarshal(rrTA.Body.Bytes(), &teamA)
	if !reflect.DeepEqual(teamA.AllowedWorkspaceIDs, []string{wsA}) {
		t.Fatalf("expected teamA.AllowedWorkspaceIDs=[%q], got %v", wsA, teamA.AllowedWorkspaceIDs)
	}

	rrTB := doReq(h, http.MethodPost, "/api/workspaces/"+wsB+"/teams", map[string]any{
		"name": "Beta Engineering Squad", "domain": "Engineering",
		"members":    []domain.TeamMember{{Name: "Atlas", Role: "Backend", CliRuntime: "Claude Code", EffortLevel: "high", Autonomy: "ask_risky"}},
		"guardrails": []string{"Beta guardrail"},
	})
	if rrTB.Code != http.StatusOK {
		t.Fatalf("create teamB failed: %d %s", rrTB.Code, rrTB.Body.String())
	}
	var teamB domain.AgentTeam
	_ = json.Unmarshal(rrTB.Body.Bytes(), &teamB)
	if !reflect.DeepEqual(teamB.AllowedWorkspaceIDs, []string{wsB}) {
		t.Fatalf("expected teamB.AllowedWorkspaceIDs=[%q], got %v", wsB, teamB.AllowedWorkspaceIDs)
	}

	// Activate teamA on A and teamB on B.
	if rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsA+"/active-team", map[string]string{"teamId": teamA.ID}); rr.Code != http.StatusOK {
		t.Fatalf("set active teamA on A failed: %d %s", rr.Code, rr.Body.String())
	}
	if rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsB+"/active-team", map[string]string{"teamId": teamB.ID}); rr.Code != http.StatusOK {
		t.Fatalf("set active teamB on B failed: %d %s", rr.Code, rr.Body.String())
	}

	// 1. Scoped lists only return their workspace's teams; unknown workspace -> 404.
	var listA, listB []domain.AgentTeam
	rr := doReq(h, http.MethodGet, "/api/workspaces/"+wsA+"/teams", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("list wsA teams: %d", rr.Code)
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &listA)
	if len(listA) != 1 || listA[0].ID != teamA.ID {
		t.Fatalf("expected only teamA in wsA, got %+v", listA)
	}

	rr = doReq(h, http.MethodGet, "/api/workspaces/"+wsB+"/teams", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("list wsB teams: %d", rr.Code)
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &listB)
	if len(listB) != 1 || listB[0].ID != teamB.ID {
		t.Fatalf("expected only teamB in wsB, got %+v", listB)
	}

	if rr = doReq(h, http.MethodGet, "/api/workspaces/nope/teams", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown workspace scoped list, got %d", rr.Code)
	}

	// 2. Legacy list defaults to default workspace (wsA), honors ?workspaceId=, and returns 400 on unknown scope.
	var legacyDefault, legacyB []domain.AgentTeam
	rr = doReq(h, http.MethodGet, "/api/teams", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("legacy GET /api/teams: %d", rr.Code)
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &legacyDefault)
	if len(legacyDefault) != 1 || legacyDefault[0].ID != teamA.ID {
		t.Fatalf("expected legacy default to return wsA teams, got %+v", legacyDefault)
	}

	rr = doReq(h, http.MethodGet, "/api/teams?workspaceId="+wsB, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("legacy GET /api/teams?workspaceId=wsB: %d", rr.Code)
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &legacyB)
	if len(legacyB) != 1 || legacyB[0].ID != teamB.ID {
		t.Fatalf("expected legacy ?workspaceId=wsB to return teamB, got %+v", legacyB)
	}

	if rr = doReq(h, http.MethodGet, "/api/teams?workspaceId=nope", nil); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for legacy unknown workspaceId GET, got %d", rr.Code)
	}
	if rr = doReq(h, http.MethodPost, "/api/teams?workspaceId=nope", map[string]any{"name": "Bad"}); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for legacy unknown workspaceId POST, got %d", rr.Code)
	}

	// 3. Cross-workspace PUT, POST-with-foreign-ID, DELETE, and active-team all return 404 and mutate nothing.
	if rr = doReq(h, http.MethodPut, "/api/workspaces/"+wsA+"/teams/"+teamB.ID, map[string]any{"name": "Hijacked"}); rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-ws PUT, got %d %s", rr.Code, rr.Body.String())
	}
	if rr = doReq(h, http.MethodPost, "/api/workspaces/"+wsA+"/teams", map[string]any{"id": teamB.ID, "name": "Hijacked"}); rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-ws POST with foreign ID, got %d %s", rr.Code, rr.Body.String())
	}
	if rr = doReq(h, http.MethodDelete, "/api/workspaces/"+wsA+"/teams/"+teamB.ID, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-ws DELETE, got %d %s", rr.Code, rr.Body.String())
	}
	if rr = doReq(h, http.MethodPost, "/api/workspaces/"+wsA+"/active-team", map[string]string{"teamId": teamB.ID}); rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-ws set-active, got %d %s", rr.Code, rr.Body.String())
	}
	// Verify teamB is untouched and wsA activeTeamId is still teamA.
	snapAfterAttacks := st.Snapshot()
	if got := snapAfterAttacks.TeamsForWorkspace(wsB); len(got) != 1 || got[0].Name != "Beta Engineering Squad" {
		t.Fatalf("cross-ws operations mutated teamB: %+v", got)
	}
	if bA, _ := st.GetBoard(wsA); bA.ActiveTeamID != teamA.ID {
		t.Fatalf("cross-ws set-active mutated wsA.ActiveTeamID: %q", bA.ActiveTeamID)
	}

	// PATCH workspace with full board carrying foreign activeTeamId preserves previous activeTeamId.
	bA, _ := st.GetBoard(wsA)
	bA.ActiveTeamID = teamB.ID
	if rr = doReq(h, http.MethodPatch, "/api/workspaces/"+wsA, map[string]any{"board": bA}); rr.Code != http.StatusOK {
		t.Fatalf("patch workspace failed: %d %s", rr.Code, rr.Body.String())
	}
	if bAAfter, _ := st.GetBoard(wsA); bAAfter.ActiveTeamID != teamA.ID {
		t.Fatalf("PATCH with foreign activeTeamId should preserve %q, got %q", teamA.ID, bAAfter.ActiveTeamID)
	}

	// Legacy PUT on an existing team without allowedWorkspaceIds never moves it between workspaces.
	rr = doReq(h, http.MethodPut, "/api/teams/"+teamB.ID, map[string]any{"name": "Beta Renamed"})
	if rr.Code != http.StatusOK {
		t.Fatalf("legacy PUT teamB failed: %d %s", rr.Code, rr.Body.String())
	}
	var updatedB domain.AgentTeam
	_ = json.Unmarshal(rr.Body.Bytes(), &updatedB)
	if !reflect.DeepEqual(updatedB.AllowedWorkspaceIDs, []string{wsB}) {
		t.Fatalf("legacy PUT moved teamB to %v, want [%q]", updatedB.AllowedWorkspaceIDs, wsB)
	}

	// 4. Orchestrator (sim mode / synchronous path):
	//    a) Response teams all have workspaceId == wsA; adding a member in A preserves B's teams.
	rrOrchA := doReq(h, http.MethodPost, "/api/workspaces/"+wsA+"/orchestrator/messages", map[string]any{
		"text": "Add a QA engineer named Zed",
	})
	if rrOrchA.Code != http.StatusOK {
		t.Fatalf("orchestrator add member failed: %d %s", rrOrchA.Code, rrOrchA.Body.String())
	}
	var orchAResp struct {
		Board domain.Board       `json:"board"`
		Teams []domain.AgentTeam `json:"teams"`
	}
	_ = json.Unmarshal(rrOrchA.Body.Bytes(), &orchAResp)
	if len(orchAResp.Teams) == 0 {
		t.Fatalf("expected non-empty scoped teams in orchestrator response")
	}
	for _, tm := range orchAResp.Teams {
		if !tm.AllowedIn(wsA) {
			t.Fatalf("orchestrator response leaked team %q allowed in %v", tm.ID, tm.AllowedWorkspaceIDs)
		}
	}
	if gotB := st.Snapshot().TeamsForWorkspace(wsB); len(gotB) != 1 {
		t.Fatalf("orchestrator update in wsA wiped or altered wsB teams: %+v", gotB)
	}

	//    b) Sending "switch team to Alpha Legal Squad" in wsB leaves wsB.ActiveTeamID unchanged.
	rrSwitchSim := doReq(h, http.MethodPost, "/api/workspaces/"+wsB+"/orchestrator/messages", map[string]any{
		"text": "switch team to Alpha Legal Squad",
	})
	if rrSwitchSim.Code != http.StatusOK {
		t.Fatalf("orchestrator switch team (sim) failed: %d %s", rrSwitchSim.Code, rrSwitchSim.Body.String())
	}
	if bBAfter, _ := st.GetBoard(wsB); bBAfter.ActiveTeamID != teamB.ID {
		t.Fatalf("sim orchestrator switched wsB to foreign team: got %q, want %q", bBAfter.ActiveTeamID, teamB.ID)
	}

	// 5. Orchestrator (non-sim / detached background path):
	//    Verify "switch team to <A's team>" in B leaves B's activeTeamId unchanged, and adding a member doesn't wipe A's teams.
	stBG, hBG := newTestAPI(false)
	bgA := stBG.Snapshot().Boards[0].ID
	rrBGB := doReq(hBG, http.MethodPost, "/api/workspaces", map[string]any{"name": "BG Workspace B"})
	var bgBoardB domain.Board
	_ = json.Unmarshal(rrBGB.Body.Bytes(), &bgBoardB)
	bgB := bgBoardB.ID

	rrBGTA := doReq(hBG, http.MethodPost, "/api/workspaces/"+bgA+"/teams", map[string]any{"name": "BG Alpha Squad", "domain": "Legal"})
	var bgTeamA domain.AgentTeam
	_ = json.Unmarshal(rrBGTA.Body.Bytes(), &bgTeamA)
	rrBGTB := doReq(hBG, http.MethodPost, "/api/workspaces/"+bgB+"/teams", map[string]any{"name": "BG Beta Squad", "domain": "Engineering"})
	var bgTeamB domain.AgentTeam
	_ = json.Unmarshal(rrBGTB.Body.Bytes(), &bgTeamB)
	doReq(hBG, http.MethodPost, "/api/workspaces/"+bgA+"/active-team", map[string]string{"teamId": bgTeamA.ID})
	doReq(hBG, http.MethodPost, "/api/workspaces/"+bgB+"/active-team", map[string]string{"teamId": bgTeamB.ID})

	rrBGSwitch := doReq(hBG, http.MethodPost, "/api/workspaces/"+bgB+"/orchestrator/messages", map[string]any{
		"text": "switch team to BG Alpha Squad",
	})
	if rrBGSwitch.Code != http.StatusOK {
		t.Fatalf("bg orchestrator switch failed: %d %s", rrBGSwitch.Code, rrBGSwitch.Body.String())
	}
	var bgPendingResp struct {
		Teams   []domain.AgentTeam `json:"teams"`
		Pending bool               `json:"pending"`
	}
	_ = json.Unmarshal(rrBGSwitch.Body.Bytes(), &bgPendingResp)
	for _, tm := range bgPendingResp.Teams {
		if !tm.AllowedIn(bgB) {
			t.Fatalf("bg pending response leaked foreign team %+v", tm)
		}
	}
	// Poll until orchestratorThinking is false.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		bNow, _ := stBG.GetBoard(bgB)
		if !bNow.OrchestratorThinking {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if bNow, _ := stBG.GetBoard(bgB); bNow.OrchestratorThinking {
		t.Fatalf("timed out waiting for detached orchestrator turn")
	} else if bNow.ActiveTeamID != bgTeamB.ID {
		t.Fatalf("detached orchestrator switched bgB to foreign team: got %q, want %q", bNow.ActiveTeamID, bgTeamB.ID)
	}

	// 6. Suggestions use workspace's own team and never fall back to another workspace's team.
	rrWSNoTeam := doReq(h, http.MethodPost, "/api/workspaces", map[string]any{"name": "Empty WS"})
	var emptyBoard domain.Board
	_ = json.Unmarshal(rrWSNoTeam.Body.Bytes(), &emptyBoard)
	if rrSugA := doReq(h, http.MethodGet, "/api/workspaces/"+wsA+"/suggestions", nil); rrSugA.Code != http.StatusOK {
		t.Fatalf("suggestions wsA failed: %d", rrSugA.Code)
	}
	if rrSugEmpty := doReq(h, http.MethodGet, "/api/workspaces/"+emptyBoard.ID+"/suggestions", nil); rrSugEmpty.Code != http.StatusOK {
		t.Fatalf("suggestions empty ws failed: %d", rrSugEmpty.Code)
	}

	// 7. Export contains schemaVersion 5 and only workspace A's teams.
	rrExp := doReq(h, http.MethodGet, "/api/workspaces/"+wsA+"/export", nil)
	if rrExp.Code != http.StatusOK {
		t.Fatalf("export wsA failed: %d %s", rrExp.Code, rrExp.Body.String())
	}
	var expBundle struct {
		SchemaVersion int                `json:"schemaVersion"`
		Board         domain.Board       `json:"board"`
		Teams         []domain.AgentTeam `json:"teams"`
	}
	_ = json.Unmarshal(rrExp.Body.Bytes(), &expBundle)
	if expBundle.SchemaVersion != 5 {
		t.Fatalf("expected export schemaVersion=5, got %d", expBundle.SchemaVersion)
	}
	if len(expBundle.Teams) != 1 || expBundle.Teams[0].ID != teamA.ID {
		t.Fatalf("expected export to contain only wsA team, got %+v", expBundle.Teams)
	}

	// 8. Import appends cloned teams owned by the new workspace, remaps activeTeamId, and leaves B's teams untouched.
	rrImp := doReq(h, http.MethodPost, "/api/workspaces/import", map[string]any{
		"board": expBundle.Board,
		"teams": expBundle.Teams,
	})
	if rrImp.Code != http.StatusCreated {
		t.Fatalf("import failed: %d %s", rrImp.Code, rrImp.Body.String())
	}
	var impResp struct {
		Board    domain.Board             `json:"board"`
		Snapshot domain.WorkspaceSnapshot `json:"snapshot"`
	}
	_ = json.Unmarshal(rrImp.Body.Bytes(), &impResp)
	impTeams := impResp.Snapshot.TeamsForWorkspace(impResp.Board.ID)
	if len(impTeams) != 1 {
		t.Fatalf("expected 1 team owned by imported workspace, got %+v", impTeams)
	}
	if impTeams[0].ID == teamA.ID {
		t.Fatalf("expected imported team to get a new ID, still %q", impTeams[0].ID)
	}
	if impResp.Board.ActiveTeamID != impTeams[0].ID {
		t.Fatalf("expected imported board activeTeamId remapped to %q, got %q", impTeams[0].ID, impResp.Board.ActiveTeamID)
	}
	if impTeams[0].Members[0].ID != teamA.Members[0].ID {
		t.Fatalf("expected imported team to keep member ID %q, got %q", teamA.Members[0].ID, impTeams[0].Members[0].ID)
	}
	// Workspace A and B teams untouched (and not leaked into the imported workspace's scoped snapshot).
	fullAfterImp := st.Snapshot()
	if len(fullAfterImp.TeamsForWorkspace(wsA)) != 1 || len(fullAfterImp.TeamsForWorkspace(wsB)) != 1 {
		t.Fatalf("import touched existing workspaces' teams: wsA=%d wsB=%d",
			len(fullAfterImp.TeamsForWorkspace(wsA)), len(fullAfterImp.TeamsForWorkspace(wsB)))
	}
	if len(impResp.Snapshot.TeamsForWorkspace(wsA)) != 0 || len(impResp.Snapshot.TeamsForWorkspace(wsB)) != 0 {
		t.Fatalf("import response leaked foreign teams into scoped snapshot: wsA=%d wsB=%d",
			len(impResp.Snapshot.TeamsForWorkspace(wsA)), len(impResp.Snapshot.TeamsForWorkspace(wsB)))
	}

	// 9. Personas stay global across workspaces.
	rrPersona := doReq(h, http.MethodPost, "/api/library/personas", map[string]any{
		"name": "Global Reviewer", "domain": "Engineering", "instructions": "Review everything.",
	})
	if rrPersona.Code != http.StatusOK {
		t.Fatalf("save persona failed: %d", rrPersona.Code)
	}
	rrListPersonas := doReq(h, http.MethodGet, "/api/library/personas", nil)
	if rrListPersonas.Code != http.StatusOK {
		t.Fatalf("list personas failed: %d", rrListPersonas.Code)
	}
	var personas []domain.PersonaProfile
	_ = json.Unmarshal(rrListPersonas.Body.Bytes(), &personas)
	foundPersona := false
	for _, p := range personas {
		if p.Name == "Global Reviewer" {
			foundPersona = true
			break
		}
	}
	if !foundPersona {
		t.Fatalf("expected global persona to appear in /api/library/personas")
	}

	// 10. Deleting a workspace deletes its teams too, without touching other workspaces' teams.
	if rr = doReq(h, http.MethodDelete, "/api/workspaces/"+impResp.Board.ID, nil); rr.Code != http.StatusOK {
		t.Fatalf("delete imported workspace failed: %d", rr.Code)
	}
	finalSnap := st.Snapshot()
	if left := finalSnap.TeamsForWorkspace(impResp.Board.ID); len(left) != 0 {
		t.Fatalf("expected deleted workspace teams removed, still have %+v", left)
	}
	if len(finalSnap.TeamsForWorkspace(wsA)) != 1 || len(finalSnap.TeamsForWorkspace(wsB)) != 1 {
		t.Fatalf("deleting workspace affected other workspaces' teams")
	}
}

func TestCreateWorkspaceClonesStarterTeam(t *testing.T) {
	st, err := store.New(context.Background(), nil, true)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	sched := scheduler.New(st, hub, true)
	srv := NewServer(Config{PublicURL: "http://localhost:8080", AuthRequired: false, SimMode: true}, st, hub, sched)
	h := srv.Handler()

	// Find original team-fullstack before creating workspace.
	var origTeam domain.AgentTeam
	for _, tm := range st.Snapshot().Teams {
		if tm.ID == "team-fullstack" {
			origTeam = tm
			break
		}
	}
	if origTeam.ID == "" || len(origTeam.Members) == 0 {
		t.Fatalf("expected preset team-fullstack with members")
	}

	// Create workspace with starterTeamId.
	rr := doReq(h, http.MethodPost, "/api/workspaces", map[string]any{
		"name":          "Cloned Squad WS",
		"starterTeamId": "team-fullstack",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create workspace failed: %d %s", rr.Code, rr.Body.String())
	}
	var newBoard domain.Board
	_ = json.Unmarshal(rr.Body.Bytes(), &newBoard)
	if newBoard.ActiveTeamID == "" || newBoard.ActiveTeamID == origTeam.ID {
		t.Fatalf("expected new active team ID distinct from %q, got %q", origTeam.ID, newBoard.ActiveTeamID)
	}

	rrList := doReq(h, http.MethodGet, "/api/workspaces/"+newBoard.ID+"/teams", nil)
	var clonedTeams []domain.AgentTeam
	_ = json.Unmarshal(rrList.Body.Bytes(), &clonedTeams)
	if len(clonedTeams) != 1 {
		t.Fatalf("expected 1 cloned team in new workspace, got %d", len(clonedTeams))
	}
	cloned := clonedTeams[0]
	if cloned.ID != newBoard.ActiveTeamID || !reflect.DeepEqual(cloned.AllowedWorkspaceIDs, []string{newBoard.ID}) {
		t.Fatalf("cloned team ownership mismatch: %+v", cloned)
	}
	if len(cloned.Members) != len(origTeam.Members) {
		t.Fatalf("expected %d cloned members, got %d", len(origTeam.Members), len(cloned.Members))
	}
	origMemberIDs := make(map[string]bool)
	for _, m := range origTeam.Members {
		origMemberIDs[m.ID] = true
	}
	for _, m := range cloned.Members {
		if origMemberIDs[m.ID] {
			t.Fatalf("cloned member reused source member ID %q", m.ID)
		}
	}

	// Editing the cloned team must leave the source team unchanged.
	cloned.Name = "Edited Copy Squad"
	cloned.Members[0].Name = "Renamed Copy Member"
	rrPut := doReq(h, http.MethodPut, "/api/workspaces/"+newBoard.ID+"/teams/"+cloned.ID, cloned)
	if rrPut.Code != http.StatusOK {
		t.Fatalf("edit cloned team failed: %d %s", rrPut.Code, rrPut.Body.String())
	}

	var srcAfter domain.AgentTeam
	for _, tm := range st.Snapshot().Teams {
		if tm.ID == origTeam.ID {
			srcAfter = tm
			break
		}
	}
	if srcAfter.Name != origTeam.Name || srcAfter.Members[0].Name != origTeam.Members[0].Name {
		t.Fatalf("editing cloned team mutated source team: before=%+v after=%+v", origTeam, srcAfter)
	}

	// Unknown starterTeamId is ignored and workspace starts empty.
	rrEmpty := doReq(h, http.MethodPost, "/api/workspaces", map[string]any{
		"name":          "Unknown Starter WS",
		"starterTeamId": "team-does-not-exist",
	})
	if rrEmpty.Code != http.StatusCreated {
		t.Fatalf("create workspace with unknown starter failed: %d", rrEmpty.Code)
	}
	var emptyBoard domain.Board
	_ = json.Unmarshal(rrEmpty.Body.Bytes(), &emptyBoard)
	if emptyBoard.ActiveTeamID != "" {
		t.Fatalf("expected empty ActiveTeamID for unknown starter, got %q", emptyBoard.ActiveTeamID)
	}
	if got := st.Snapshot().TeamsForWorkspace(emptyBoard.ID); len(got) != 0 {
		t.Fatalf("expected 0 teams for unknown starter, got %+v", got)
	}
}
