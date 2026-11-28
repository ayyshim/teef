package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/orchestrator"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func qaServer(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	hub := ws.NewHub()
	srv := NewServer(Config{PublicURL: "http://localhost:8080", SimMode: true}, st, hub, scheduler.New(st, hub, true))
	return st, srv.Handler()
}

func qaCreateWS(t *testing.T, h http.Handler, name string) string {
	t.Helper()
	rr := doReq(h, http.MethodPost, "/api/workspaces", map[string]any{"name": name})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create ws %s: %d %s", name, rr.Code, rr.Body.String())
	}
	var b domain.Board
	_ = json.Unmarshal(rr.Body.Bytes(), &b)
	return b.ID
}

func qaCreateTeam(t *testing.T, h http.Handler, wsID, name string) domain.AgentTeam {
	t.Helper()
	rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/teams", map[string]any{
		"name": name, "domain": "QA",
		"members": []map[string]any{{"name": name + "-m", "role": "Dev"}},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("create team %s: %d %s", name, rr.Code, rr.Body.String())
	}
	var tm domain.AgentTeam
	_ = json.Unmarshal(rr.Body.Bytes(), &tm)
	return tm
}

func qaListIDs(t *testing.T, h http.Handler, path string) []string {
	t.Helper()
	rr := doReq(h, http.MethodGet, path, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, rr.Code, rr.Body.String())
	}
	var teams []domain.AgentTeam
	_ = json.Unmarshal(rr.Body.Bytes(), &teams)
	ids := make([]string, 0, len(teams))
	for _, tm := range teams {
		ids = append(ids, tm.ID)
	}
	return ids
}

func qaActive(st *store.Store, wsID string) string {
	for _, b := range st.Snapshot().Boards {
		if b.ID == wsID {
			return b.ActiveTeamID
		}
	}
	return "<missing>"
}

// Active team is per workspace: switching A must not touch B, and the
// orchestrator prompt roster built from B's scoped teams never names A's teams.
func TestQAActiveTeamIsPerWorkspaceAndRosterScoped(t *testing.T) {
	st, h := qaServer(t)
	wsA := st.Snapshot().Boards[0].ID
	wsB := qaCreateWS(t, h, "B")

	a1 := qaCreateTeam(t, h, wsA, "Alpha One")
	a2 := qaCreateTeam(t, h, wsA, "Alpha Two")
	b1 := qaCreateTeam(t, h, wsB, "Bravo One")

	set := func(ws, team string) int {
		return doReq(h, http.MethodPost, "/api/workspaces/"+ws+"/active-team", map[string]string{"teamId": team}).Code
	}
	if c := set(wsA, a1.ID); c != http.StatusOK {
		t.Fatalf("set A=a1: %d", c)
	}
	if c := set(wsB, b1.ID); c != http.StatusOK {
		t.Fatalf("set B=b1: %d", c)
	}
	for i, team := range []string{a2.ID, a1.ID, a2.ID} {
		if c := set(wsA, team); c != http.StatusOK {
			t.Fatalf("switch %d: %d", i, c)
		}
		if got := qaActive(st, wsB); got != b1.ID {
			t.Fatalf("after switching A, B active=%q want %q", got, b1.ID)
		}
	}
	if got := qaActive(st, wsA); got != a2.ID {
		t.Fatalf("A active=%q want %q", got, a2.ID)
	}
	if c := set(wsB, a1.ID); c != http.StatusNotFound {
		t.Fatalf("B<-A's team: want 404 got %d", c)
	}

	snap := st.Snapshot()
	for _, tc := range []struct {
		ws, want string
		forbid   []string
	}{
		{wsA, "Alpha Two", []string{"Bravo One"}},
		{wsB, "Bravo One", []string{"Alpha One", "Alpha Two"}},
	} {
		var board domain.Board
		for _, b := range snap.Boards {
			if b.ID == tc.ws {
				board = b
			}
		}
		_, user := orchestrator.BuildOrchestratorPrompts(domain.OrchestratorConfig{}, orchestrator.ThinkInput{
			Board: board, Teams: snap.TeamsForWorkspace(tc.ws), Personas: snap.Personas,
		})
		if !strings.Contains(user, "ACTIVE TEAM: "+tc.want) {
			t.Errorf("ws %s prompt missing ACTIVE TEAM %q", tc.ws, tc.want)
		}
		for _, f := range tc.forbid {
			if strings.Contains(user, f) {
				t.Errorf("ws %s prompt leaks foreign team %q", tc.ws, f)
			}
		}
	}
}

// Isolation by ID: every read/write path in B rejects A's team and mutates nothing.
func TestQAForeignTeamIDInaccessible(t *testing.T) {
	st, h := qaServer(t)
	wsA := st.Snapshot().Boards[0].ID
	wsB := qaCreateWS(t, h, "B")
	a := qaCreateTeam(t, h, wsA, "Alpha")

	if ids := qaListIDs(t, h, "/api/workspaces/"+wsB+"/teams"); len(ids) != 0 {
		t.Fatalf("B lists %v", ids)
	}
	cases := []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/workspaces/" + wsB + "/teams/" + a.ID, map[string]any{"name": "Hijack"}},
		{http.MethodPut, "/api/workspaces/" + wsB + "/teams/" + a.ID, map[string]any{"name": ""}},
		{http.MethodPost, "/api/workspaces/" + wsB + "/teams", map[string]any{"id": a.ID, "name": "Hijack"}},
		{http.MethodDelete, "/api/workspaces/" + wsB + "/teams/" + a.ID, nil},
		{http.MethodPost, "/api/workspaces/" + wsB + "/active-team", map[string]string{"teamId": a.ID}},
	}
	for _, c := range cases {
		rr := doReq(h, c.method, c.path, c.body)
		if rr.Code != http.StatusNotFound {
			t.Errorf("%s %s: want 404 got %d %s", c.method, c.path, rr.Code, rr.Body.String())
		}
	}
	var after *domain.AgentTeam
	for _, tm := range st.Snapshot().Teams {
		if tm.ID == a.ID {
			tm := tm
			after = &tm
		}
	}
	if after == nil || after.Name != "Alpha" || after.WorkspaceID != wsA {
		t.Fatalf("A's team mutated: %+v", after)
	}
	// Unknown workspace on scoped routes -> 404.
	if rr := doReq(h, http.MethodGet, "/api/workspaces/nope/teams", nil); rr.Code != http.StatusNotFound {
		t.Errorf("GET unknown ws: %d", rr.Code)
	}
}

// Legacy unscoped routes fall back gracefully.
func TestQALegacyTeamRoutesFallback(t *testing.T) {
	st, h := qaServer(t)
	wsA := st.Snapshot().Boards[0].ID
	wsB := qaCreateWS(t, h, "B")

	// POST without scope -> default workspace (A).
	rr := doReq(h, http.MethodPost, "/api/teams", map[string]any{"name": "Legacy Default"})
	var def domain.AgentTeam
	_ = json.Unmarshal(rr.Body.Bytes(), &def)
	if rr.Code != http.StatusOK || def.WorkspaceID != wsA {
		t.Fatalf("legacy POST default: %d ws=%q", rr.Code, def.WorkspaceID)
	}
	// Body workspaceId honoured.
	rr = doReq(h, http.MethodPost, "/api/teams", map[string]any{"name": "Legacy Body", "workspaceId": wsB})
	var body domain.AgentTeam
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	if body.WorkspaceID != wsB {
		t.Fatalf("legacy POST body ws: got %q want %q", body.WorkspaceID, wsB)
	}
	// Query wins over body.
	rr = doReq(h, http.MethodPost, "/api/teams?workspaceId="+wsA, map[string]any{"name": "Legacy Query", "workspaceId": wsB})
	var q domain.AgentTeam
	_ = json.Unmarshal(rr.Body.Bytes(), &q)
	if q.WorkspaceID != wsA {
		t.Fatalf("legacy POST query precedence: got %q want %q", q.WorkspaceID, wsA)
	}
	// Unknown scope -> 400 for GET/POST/DELETE.
	for _, c := range []struct{ m, p string }{
		{http.MethodGet, "/api/teams?workspaceId=nope"},
		{http.MethodPost, "/api/teams?workspaceId=nope"},
		{http.MethodDelete, "/api/teams/" + def.ID + "?workspaceId=nope"},
	} {
		if rr := doReq(h, c.m, c.p, map[string]any{"name": "x"}); rr.Code != http.StatusBadRequest {
			t.Errorf("%s %s: want 400 got %d", c.m, c.p, rr.Code)
		}
	}
	// GET without scope lists only default workspace.
	ids := strings.Join(qaListIDs(t, h, "/api/teams"), ",")
	if !strings.Contains(ids, def.ID) || strings.Contains(ids, body.ID) {
		t.Fatalf("legacy GET default leaked/missed: %s", ids)
	}
	// Legacy PUT with foreign body workspaceId keeps owner.
	rr = doReq(h, http.MethodPut, "/api/teams/"+body.ID, map[string]any{"name": "Renamed", "workspaceId": wsA})
	var put domain.AgentTeam
	_ = json.Unmarshal(rr.Body.Bytes(), &put)
	if rr.Code != http.StatusOK || put.WorkspaceID != wsB {
		t.Fatalf("legacy PUT moved team: %d ws=%q", rr.Code, put.WorkspaceID)
	}
	// Legacy DELETE scoped to wrong workspace -> 404, team survives.
	if rr := doReq(h, http.MethodDelete, "/api/teams/"+body.ID+"?workspaceId="+wsA, nil); rr.Code != http.StatusNotFound {
		t.Errorf("legacy DELETE wrong scope: %d", rr.Code)
	}
	if ids := qaListIDs(t, h, "/api/workspaces/"+wsB+"/teams"); len(ids) != 1 {
		t.Fatalf("B teams after legacy delete attempt: %v", ids)
	}

	// Default workspace skips archived boards.
	if rr := doReq(h, http.MethodPatch, "/api/workspaces/"+wsA, map[string]any{"archived": true}); rr.Code != http.StatusOK {
		t.Fatalf("archive A: %d", rr.Code)
	}
	ids = strings.Join(qaListIDs(t, h, "/api/teams"), ",")
	if strings.Contains(ids, def.ID) || !strings.Contains(ids, body.ID) {
		t.Fatalf("legacy GET after archiving A should list B's teams: %s", ids)
	}
	// Legacy create workspace with deprecated activeTeamId alias clones the team.
	rr = doReq(h, http.MethodPost, "/api/workspaces", map[string]any{"name": "C", "activeTeamId": body.ID})
	var c domain.Board
	_ = json.Unmarshal(rr.Body.Bytes(), &c)
	if c.ActiveTeamID == "" || c.ActiveTeamID == body.ID {
		t.Fatalf("alias activeTeamId should clone into new ws, got active=%q", c.ActiveTeamID)
	}
}

// Personas stay global: identical in every workspace's export and editable once.
func TestQAPersonasStayGlobal(t *testing.T) {
	st, h := qaServer(t)
	wsA := st.Snapshot().Boards[0].ID
	wsB := qaCreateWS(t, h, "B")
	personas := func(ws string) string {
		rr := doReq(h, http.MethodGet, "/api/workspaces/"+ws+"/export", nil)
		var out struct {
			Personas json.RawMessage `json:"personas"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		return string(out.Personas)
	}
	if personas(wsA) != personas(wsB) || personas(wsA) == "null" {
		t.Fatal("persona library differs between workspaces")
	}
	rr := doReq(h, http.MethodGet, "/api/library/personas", nil)
	if rr.Code != http.StatusOK || len(st.Snapshot().Personas) == 0 {
		t.Fatalf("library personas: %d", rr.Code)
	}
}
