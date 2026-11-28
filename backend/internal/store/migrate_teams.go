package store

import "github.com/ayyshim/teef/backend/internal/domain"

// migrateTeamsToAllowedWorkspaces converts the legacy single-owner workspaceId into
// allowedWorkspaceIds: a team with workspaceId W and no allowed list becomes [W]. A team without a
// legacy owner keeps its (possibly empty, i.e. global) list. The legacy field is cleared, so the
// migration is idempotent and never deletes or copies teams. It returns how many teams changed.
func migrateTeamsToAllowedWorkspaces(snap *domain.WorkspaceSnapshot) int {
	changed := 0
	for i := range snap.Teams {
		t := &snap.Teams[i]
		if t.WorkspaceID == "" {
			continue
		}
		if len(t.AllowedWorkspaceIDs) == 0 {
			t.AllowedWorkspaceIDs = []string{t.WorkspaceID}
		}
		t.WorkspaceID = ""
		changed++
	}
	return changed
}
