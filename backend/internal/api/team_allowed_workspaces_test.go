package api

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func qaSaveTeam(t *testing.T, h http.Handler, method, path string, body map[string]any, wantCode int) domain.AgentTeam {
	t.Helper()
	rr := doReq(h, method, path, body)
	if rr.Code != wantCode {
		t.Fatalf("%s %s: want %d got %d %s", method, path, wantCode, rr.Code, rr.Body.String())
	}
	var tm domain.AgentTeam
	_ = json.Unmarshal(rr.Body.Bytes(), &tm)
	return tm
}

func TestAllowedWorkspacesListGetAndGlobal(t *testing.T) {
	_, h := qaServer(t)
	wsA, wsB, wsC := qaCreateWS(t, h, "A"), qaCreateWS(t, h, "B"), qaCreateWS(t, h, "C")

	shared := qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsA+"/teams",
		map[string]any{"name": "AB", "allowedWorkspaceIds": []string{wsA, wsB}}, http.StatusOK)
	global := qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsA+"/teams",
		map[string]any{"name": "Global", "allowedWorkspaceIds": []string{}}, http.StatusOK)
	onlyC := qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsC+"/teams",
		map[string]any{"name": "OnlyC"}, http.StatusOK) // omitted list defaults to the request workspace

	if !reflect.DeepEqual(shared.AllowedWorkspaceIDs, []string{wsA, wsB}) || len(global.AllowedWorkspaceIDs) != 0 ||
		!reflect.DeepEqual(onlyC.AllowedWorkspaceIDs, []string{wsC}) {
		t.Fatalf("saved lists: %v %v %v", shared.AllowedWorkspaceIDs, global.AllowedWorkspaceIDs, onlyC.AllowedWorkspaceIDs)
	}

	want := map[string][]string{
		wsA: {shared.ID, global.ID},
		wsB: {shared.ID, global.ID},
		wsC: {global.ID, onlyC.ID},
	}
	for ws, ids := range want {
		for _, path := range []string{"/api/workspaces/" + ws + "/teams", "/api/teams?workspaceId=" + ws} {
			got := qaListIDs(t, h, path)
			slices.Sort(got)
			exp := slices.Clone(ids)
			slices.Sort(exp)
			if !reflect.DeepEqual(got, exp) {
				t.Errorf("GET %s = %v, want %v", path, got, exp)
			}
		}
		// /api/state is scoped the same way.
		rr := doReq(h, http.MethodGet, "/api/state?workspaceId="+ws, nil)
		var snap domain.WorkspaceSnapshot
		_ = json.Unmarshal(rr.Body.Bytes(), &snap)
		if len(snap.Teams) != len(ids) {
			t.Errorf("state teams for %s = %d, want %d", ws, len(snap.Teams), len(ids))
		}
	}

	// Get by id: allowed or global -> 200, otherwise 404.
	for _, c := range []struct {
		ws, team string
		code     int
	}{
		{wsB, shared.ID, http.StatusOK}, {wsC, shared.ID, http.StatusNotFound},
		{wsB, global.ID, http.StatusOK}, {wsA, onlyC.ID, http.StatusNotFound},
	} {
		if rr := doReq(h, http.MethodGet, "/api/workspaces/"+c.ws+"/teams/"+c.team, nil); rr.Code != c.code {
			t.Errorf("GET team %s in %s: want %d got %d", c.team, c.ws, c.code, rr.Code)
		}
	}
}

func TestAllowedWorkspacesValidation(t *testing.T) {
	st, h := qaServer(t)
	wsA := qaCreateWS(t, h, "A")
	before := len(st.Snapshot().Teams)

	qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsA+"/teams",
		map[string]any{"name": "Bad", "allowedWorkspaceIds": []string{wsA, "no-such-ws"}}, http.StatusBadRequest)
	qaSaveTeam(t, h, http.MethodPost, "/api/teams",
		map[string]any{"name": "Bad", "allowedWorkspaceIds": []string{"no-such-ws"}}, http.StatusBadRequest)
	if got := len(st.Snapshot().Teams); got != before {
		t.Fatalf("invalid create stored a team: %d -> %d", before, got)
	}

	tm := qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsA+"/teams", map[string]any{"name": "Ok"}, http.StatusOK)
	qaSaveTeam(t, h, http.MethodPut, "/api/workspaces/"+wsA+"/teams/"+tm.ID,
		map[string]any{"name": "Ok", "allowedWorkspaceIds": []string{"no-such-ws"}}, http.StatusBadRequest)
	got, _ := st.GetTeamForWorkspace(wsA, tm.ID)
	if !reflect.DeepEqual(got.AllowedWorkspaceIDs, []string{wsA}) {
		t.Fatalf("invalid update changed the list: %v", got.AllowedWorkspaceIDs)
	}
}

func TestAllowedWorkspacesUpdateAndSwitch(t *testing.T) {
	st, h := qaServer(t)
	wsA, wsB := qaCreateWS(t, h, "A"), qaCreateWS(t, h, "B")
	tm := qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsA+"/teams", map[string]any{"name": "T"}, http.StatusOK)

	// Not allowed in B: switching is rejected.
	if rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsB+"/active-team", map[string]string{"teamId": tm.ID}); rr.Code != http.StatusNotFound {
		t.Fatalf("switch to disallowed team: want 404 got %d", rr.Code)
	}
	if qaActive(st, wsB) != "" {
		t.Fatalf("disallowed switch changed active team: %q", qaActive(st, wsB))
	}

	// Updating without the field keeps the list; with it, B gains the team.
	up := qaSaveTeam(t, h, http.MethodPut, "/api/workspaces/"+wsA+"/teams/"+tm.ID, map[string]any{"name": "T2"}, http.StatusOK)
	if !reflect.DeepEqual(up.AllowedWorkspaceIDs, []string{wsA}) {
		t.Fatalf("update without field changed list: %v", up.AllowedWorkspaceIDs)
	}
	qaSaveTeam(t, h, http.MethodPut, "/api/workspaces/"+wsA+"/teams/"+tm.ID,
		map[string]any{"name": "T2", "allowedWorkspaceIds": []string{wsA, wsB}}, http.StatusOK)
	for _, ws := range []string{wsA, wsB} {
		if rr := doReq(h, http.MethodPost, "/api/workspaces/"+ws+"/active-team", map[string]string{"teamId": tm.ID}); rr.Code != http.StatusOK {
			t.Fatalf("switch in %s: %d %s", ws, rr.Code, rr.Body.String())
		}
	}

	// Removing B from the list resets B's active team but keeps A's.
	qaSaveTeam(t, h, http.MethodPut, "/api/workspaces/"+wsA+"/teams/"+tm.ID,
		map[string]any{"name": "T2", "allowedWorkspaceIds": []string{wsA}}, http.StatusOK)
	if qaActive(st, wsA) != tm.ID || qaActive(st, wsB) != "" {
		t.Fatalf("active teams after narrowing: A=%q B=%q", qaActive(st, wsA), qaActive(st, wsB))
	}

	// A global team can be switched to anywhere.
	g := qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsA+"/teams",
		map[string]any{"name": "G", "allowedWorkspaceIds": []string{}}, http.StatusOK)
	if rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsB+"/active-team", map[string]string{"teamId": g.ID}); rr.Code != http.StatusOK {
		t.Fatalf("switch to global team: %d", rr.Code)
	}
}

func TestDeleteWorkspaceNeverTurnsTeamsGlobal(t *testing.T) {
	st, h := qaServer(t)
	wsA, wsB := qaCreateWS(t, h, "A"), qaCreateWS(t, h, "B")
	only := qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsA+"/teams", map[string]any{"name": "OnlyA"}, http.StatusOK)
	both := qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsA+"/teams",
		map[string]any{"name": "Both", "allowedWorkspaceIds": []string{wsA, wsB}}, http.StatusOK)

	if rr := doReq(h, http.MethodDelete, "/api/workspaces/"+wsA, nil); rr.Code != http.StatusOK {
		t.Fatalf("delete ws A: %d %s", rr.Code, rr.Body.String())
	}
	ids := qaListIDs(t, h, "/api/workspaces/"+wsB+"/teams")
	if slices.Contains(ids, only.ID) {
		t.Fatalf("team restricted to deleted workspace became visible in B: %v", ids)
	}
	if !slices.Contains(ids, both.ID) {
		t.Fatalf("shared team lost from B: %v", ids)
	}
	for _, tm := range st.Snapshot().Teams {
		if tm.ID == both.ID && !reflect.DeepEqual(tm.AllowedWorkspaceIDs, []string{wsB}) {
			t.Fatalf("shared team allowed list = %v, want [%s]", tm.AllowedWorkspaceIDs, wsB)
		}
	}
}
