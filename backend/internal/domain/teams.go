package domain

// TeamsForWorkspace returns a new slice of teams owned by workspaceID, in snapshot order.
// Nested slices are shared with the snapshot, so callers must treat the returned elements as read-only.
func (s WorkspaceSnapshot) TeamsForWorkspace(workspaceID string) []AgentTeam {
	out := make([]AgentTeam, 0)
	if workspaceID == "" {
		return out
	}
	for _, t := range s.Teams {
		if t.WorkspaceID == workspaceID {
			out = append(out, t)
		}
	}
	return out
}

// ReplaceTeams overwrites existing teams in the snapshot by ID while preserving each stored WorkspaceID.
// Unknown team IDs are ignored. It never appends and never deletes.
func (s *WorkspaceSnapshot) ReplaceTeams(updated []AgentTeam) {
	if len(updated) == 0 {
		return
	}
	byID := make(map[string]AgentTeam, len(updated))
	for _, t := range updated {
		byID[t.ID] = t
	}
	for i := range s.Teams {
		if next, ok := byID[s.Teams[i].ID]; ok {
			next.WorkspaceID = s.Teams[i].WorkspaceID
			s.Teams[i] = next
		}
	}
}

// DefaultWorkspaceID returns the first non-archived board ID, else the first board ID, else "".
func (s WorkspaceSnapshot) DefaultWorkspaceID() string {
	for _, b := range s.Boards {
		if !b.Archived {
			return b.ID
		}
	}
	if len(s.Boards) > 0 {
		return s.Boards[0].ID
	}
	return ""
}

// CloneTeam returns a deep copy of t, copying Members, each member's SkillIDs, and Guardrails.
func CloneTeam(t AgentTeam) AgentTeam {
	cp := t
	if t.Members != nil {
		cp.Members = make([]TeamMember, len(t.Members))
		for i, m := range t.Members {
			mc := m
			if m.SkillIDs != nil {
				mc.SkillIDs = make([]string, len(m.SkillIDs))
				copy(mc.SkillIDs, m.SkillIDs)
			} else {
				mc.SkillIDs = []string{}
			}
			cp.Members[i] = mc
		}
	} else {
		cp.Members = []TeamMember{}
	}
	if t.Guardrails != nil {
		cp.Guardrails = make([]string, len(t.Guardrails))
		copy(cp.Guardrails, t.Guardrails)
	} else {
		cp.Guardrails = []string{}
	}
	return cp
}
