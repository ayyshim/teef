package domain

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrTeamNotFound      = errors.New("team not found")
	ErrWorkspaceNotFound = errors.New("workspace not found")
)

// UnknownWorkspaceError reports an allowedWorkspaceIds entry that is not an existing workspace.
type UnknownWorkspaceError struct{ ID string }

func (e *UnknownWorkspaceError) Error() string {
	return fmt.Sprintf("allowed workspace %q not found", e.ID)
}

// HasBoard reports whether a workspace with the given ID exists.
func (s WorkspaceSnapshot) HasBoard(id string) bool {
	if id == "" {
		return false
	}
	for _, b := range s.Boards {
		if b.ID == id {
			return true
		}
	}
	return false
}

// cleanAllowed trims, drops blanks and de-duplicates ids, keeping order.
func cleanAllowed(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// UpsertTeam creates or updates a team on behalf of workspaceID (the workspace the request is made
// from; "" for the legacy unscoped routes).
//
// A nil team.AllowedWorkspaceIDs means "not provided": updates keep the stored list and creates
// default to [workspaceID] (or the default workspace when workspaceID is ""). A non-nil list,
// including an empty one (global), replaces it, and every entry must be an existing workspace.
// An existing team that is not allowed in workspaceID is reported as ErrTeamNotFound. Boards
// whose active team is no longer allowed in them are reset.
func (s *WorkspaceSnapshot) UpsertTeam(workspaceID string, team AgentTeam) (AgentTeam, error) {
	if workspaceID != "" && !s.HasBoard(workspaceID) {
		return AgentTeam{}, ErrWorkspaceNotFound
	}
	if team.AllowedWorkspaceIDs != nil {
		team.AllowedWorkspaceIDs = cleanAllowed(team.AllowedWorkspaceIDs)
		for _, id := range team.AllowedWorkspaceIDs {
			if !s.HasBoard(id) {
				return AgentTeam{}, &UnknownWorkspaceError{ID: id}
			}
		}
	}
	team.WorkspaceID = ""

	idx := -1
	for i := range s.Teams {
		if s.Teams[i].ID == team.ID {
			idx = i
			break
		}
	}
	if idx >= 0 {
		existing := s.Teams[idx]
		if workspaceID != "" && !existing.AllowedIn(workspaceID) {
			return AgentTeam{}, ErrTeamNotFound
		}
		if team.AllowedWorkspaceIDs == nil {
			team.AllowedWorkspaceIDs = existing.AllowedWorkspaceIDs
		}
		if team.ShortID == "" {
			team.ShortID = existing.ShortID
		}
		s.Teams[idx] = CloneTeam(team)
	} else {
		if team.AllowedWorkspaceIDs == nil {
			target := workspaceID
			if target == "" {
				target = s.DefaultWorkspaceID()
			}
			if target == "" {
				return AgentTeam{}, ErrWorkspaceNotFound
			}
			team.AllowedWorkspaceIDs = []string{target}
		}
		s.Teams = append([]AgentTeam{CloneTeam(team)}, s.Teams...)
		idx = 0
	}
	s.BackfillShortIDs()
	s.resetDisallowedActiveTeams(s.Teams[idx])
	return CloneTeam(s.Teams[idx]), nil
}

// DeleteTeam removes a team visible in workspaceID ("" skips the visibility check) and clears it as
// the active team of every board.
func (s *WorkspaceSnapshot) DeleteTeam(workspaceID, teamID string) error {
	if workspaceID != "" && !s.HasBoard(workspaceID) {
		return ErrWorkspaceNotFound
	}
	for i, t := range s.Teams {
		if t.ID != teamID {
			continue
		}
		if workspaceID != "" && !t.AllowedIn(workspaceID) {
			return ErrTeamNotFound
		}
		s.Teams = append(s.Teams[:i:i], s.Teams[i+1:]...)
		for bi := range s.Boards {
			if s.Boards[bi].ActiveTeamID == teamID {
				s.Boards[bi].ActiveTeamID = ""
			}
		}
		return nil
	}
	return ErrTeamNotFound
}

// RemoveWorkspaceFromTeams drops workspaceID from every team's allowed list. A team that was
// restricted to only that workspace is deleted rather than silently turned global.
func (s *WorkspaceSnapshot) RemoveWorkspaceFromTeams(workspaceID string) {
	next := make([]AgentTeam, 0, len(s.Teams))
	for _, t := range s.Teams {
		if len(t.AllowedWorkspaceIDs) == 0 {
			next = append(next, t)
			continue
		}
		kept := make([]string, 0, len(t.AllowedWorkspaceIDs))
		for _, id := range t.AllowedWorkspaceIDs {
			if id != workspaceID {
				kept = append(kept, id)
			}
		}
		if len(kept) == 0 {
			continue
		}
		t.AllowedWorkspaceIDs = kept
		next = append(next, t)
	}
	s.Teams = next
}

func (s *WorkspaceSnapshot) resetDisallowedActiveTeams(t AgentTeam) {
	for i := range s.Boards {
		if s.Boards[i].ActiveTeamID == t.ID && !t.AllowedIn(s.Boards[i].ID) {
			s.Boards[i].ActiveTeamID = ""
		}
	}
}
