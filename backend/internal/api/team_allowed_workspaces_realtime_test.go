package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// nextSnapshotTeams returns the team IDs of the last (SNAPSHOT) event in raw.
func nextSnapshotTeams(t *testing.T, raw []string) []string {
	t.Helper()
	var env struct {
		Payload domain.WorkspaceSnapshot `json:"payload"`
	}
	if err := json.Unmarshal([]byte(raw[len(raw)-1]), &env); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	ids := make([]string, 0, len(env.Payload.Teams))
	for _, tm := range env.Payload.Teams {
		ids = append(ids, tm.ID)
	}
	return ids
}

func isSnapshot(raw string) bool { return strings.Contains(raw, `"SNAPSHOT"`) }

// Editing allowedWorkspaceIds pushes a re-scoped snapshot to other workspaces right away.
func TestAllowedWorkspacesEditUpdatesOtherWorkspaceRealtime(t *testing.T) {
	_, h := qaServer(t)
	wsA, wsB := qaCreateWS(t, h, "A"), qaCreateWS(t, h, "B")
	srv := httptest.NewServer(h)
	defer srv.Close()

	connB := dialWorkspace(t, srv.URL, wsB)
	readUntil(t, connB, isSnapshot)

	tm := qaSaveTeam(t, h, http.MethodPost, "/api/workspaces/"+wsA+"/teams", map[string]any{"name": "Scoped"}, http.StatusOK)
	if ids := nextSnapshotTeams(t, readUntil(t, connB, isSnapshot)); slices.Contains(ids, tm.ID) {
		t.Fatalf("A-only team pushed to B: %v", ids)
	}

	qaSaveTeam(t, h, http.MethodPut, "/api/workspaces/"+wsA+"/teams/"+tm.ID,
		map[string]any{"name": "Scoped", "allowedWorkspaceIds": []string{wsA, wsB}}, http.StatusOK)
	if ids := nextSnapshotTeams(t, readUntil(t, connB, isSnapshot)); !slices.Contains(ids, tm.ID) {
		t.Fatalf("widened team not pushed to B: %v", ids)
	}

	qaSaveTeam(t, h, http.MethodPut, "/api/workspaces/"+wsA+"/teams/"+tm.ID,
		map[string]any{"name": "Scoped", "allowedWorkspaceIds": []string{wsA}}, http.StatusOK)
	if ids := nextSnapshotTeams(t, readUntil(t, connB, isSnapshot)); slices.Contains(ids, tm.ID) {
		t.Fatalf("narrowed team still pushed to B: %v", ids)
	}
}

// A global team serializes its list as [] (never null) so clients read it as "all workspaces".
func TestGlobalTeamSerializesEmptyAllowedList(t *testing.T) {
	_, h := qaServer(t)
	wsA := qaCreateWS(t, h, "A")
	rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsA+"/teams", map[string]any{"name": "G", "allowedWorkspaceIds": []string{}})
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"allowedWorkspaceIds":[]`) {
		t.Fatalf("global team body: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(h, http.MethodGet, "/api/workspaces/"+wsA+"/teams", nil)
	if strings.Contains(rr.Body.String(), `"allowedWorkspaceIds":null`) {
		t.Fatalf("list contains null allowedWorkspaceIds: %s", rr.Body.String())
	}
}
