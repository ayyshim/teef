package store

import (
	"fmt"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// migrateTeamsToWorkspaces assigns every unscoped or orphaned team to an owning workspace.
// Teams referenced as activeTeamId by multiple workspaces stay on the first referencing board
// and are deep-copied (keeping member IDs) with deterministic unique IDs "<teamId>--<boardId>"
// (or "<teamId>--<boardId>--N" if that ID is already taken) for each subsequent referencing
// board. Never deletes any team and is idempotent.
func migrateTeamsToWorkspaces(snap *domain.WorkspaceSnapshot) bool {
	scoped, copies := migrateTeamsToWorkspacesStats(snap)
	return scoped > 0 || copies > 0
}

func migrateTeamsToWorkspacesStats(snap *domain.WorkspaceSnapshot) (scoped, copies int) {
	if len(snap.Boards) == 0 {
		return 0, 0
	}
	boardExists := make(map[string]bool, len(snap.Boards))
	for _, b := range snap.Boards {
		boardExists[b.ID] = true
	}
	usedIDs := make(map[string]bool, len(snap.Teams))
	for _, t := range snap.Teams {
		usedIDs[t.ID] = true
	}
	defaultWS := snap.DefaultWorkspaceID()

	origLen := len(snap.Teams)
	for i := 0; i < origLen; i++ {
		if boardExists[snap.Teams[i].WorkspaceID] {
			continue
		}
		teamID := snap.Teams[i].ID
		var refIdx []int
		for bi := range snap.Boards {
			if snap.Boards[bi].ActiveTeamID == teamID {
				refIdx = append(refIdx, bi)
			}
		}
		if len(refIdx) == 0 {
			snap.Teams[i].WorkspaceID = defaultWS
			scoped++
			continue
		}
		snap.Teams[i].WorkspaceID = snap.Boards[refIdx[0]].ID
		scoped++
		baseTeam := snap.Teams[i]
		for _, bi := range refIdx[1:] {
			cp := domain.CloneTeam(baseTeam)
			cp.ID = nextUniqueTeamID(usedIDs, teamID+"--"+snap.Boards[bi].ID)
			cp.WorkspaceID = snap.Boards[bi].ID
			snap.Teams = append(snap.Teams, cp)
			snap.Boards[bi].ActiveTeamID = cp.ID
			copies++
		}
	}
	return scoped, copies
}

func nextUniqueTeamID(used map[string]bool, base string) string {
	if !used[base] {
		used[base] = true
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s--%d", base, n)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}
