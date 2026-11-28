package domain

// AllowedIn reports whether the team is available in workspaceID: global teams
// (no AllowedWorkspaceIDs) are available everywhere, others only where listed.
func (t AgentTeam) AllowedIn(workspaceID string) bool {
	if workspaceID == "" {
		return false
	}
	if len(t.AllowedWorkspaceIDs) == 0 {
		return true
	}
	for _, id := range t.AllowedWorkspaceIDs {
		if id == workspaceID {
			return true
		}
	}
	return false
}

// TeamAllowedIn reports whether teamID exists and is allowed in workspaceID.
func (s WorkspaceSnapshot) TeamAllowedIn(teamID, workspaceID string) bool {
	for _, t := range s.Teams {
		if t.ID == teamID {
			return t.AllowedIn(workspaceID)
		}
	}
	return false
}

// TeamsForWorkspace returns a new slice of the teams allowed in workspaceID (including global
// teams), in snapshot order. It never returns every team: an empty workspaceID yields none.
// Nested slices are shared with the snapshot, so callers must treat the returned elements as read-only.
func (s WorkspaceSnapshot) TeamsForWorkspace(workspaceID string) []AgentTeam {
	out := make([]AgentTeam, 0)
	for _, t := range s.Teams {
		if t.AllowedIn(workspaceID) {
			out = append(out, t)
		}
	}
	return out
}

// PersonasForWorkspace returns global preset personas (WorkspaceID == "") plus personas owned by workspaceID.
func (s WorkspaceSnapshot) PersonasForWorkspace(workspaceID string) []PersonaProfile {
	out := make([]PersonaProfile, 0, len(s.Personas))
	for _, p := range s.Personas {
		if p.WorkspaceID == "" || (workspaceID != "" && p.WorkspaceID == workspaceID) {
			out = append(out, p)
		}
	}
	return out
}

// SkillsForWorkspace returns global preset skills (WorkspaceID == "") plus skills owned by workspaceID.
func (s WorkspaceSnapshot) SkillsForWorkspace(workspaceID string) []Skill {
	out := make([]Skill, 0, len(s.Skills))
	for _, sk := range s.Skills {
		if sk.WorkspaceID == "" || (workspaceID != "" && sk.WorkspaceID == workspaceID) {
			out = append(out, sk)
		}
	}
	return out
}

// WorkspaceSummary strips all workspace-private content (nodes, edges, chat, attachments,
// inbox, activities, archived goals, mounts, active team) and preserves only navigation metadata.
func WorkspaceSummary(b Board) Board {
	zoom := b.Viewport.Zoom
	if zoom <= 0 {
		zoom = 0.85
	}
	return Board{
		ID:                 b.ID,
		Name:               b.Name,
		Subtitle:           b.Subtitle,
		Logo:               b.Logo,
		Archived:           b.Archived,
		Viewport:           ViewportState{X: 0, Y: 0, Zoom: zoom},
		MountedDirectories: []MountedDirectory{},
		Nodes:              []CanvasNode{},
		Edges:              []CanvasEdge{},
		InboxItems:         []InboxItem{},
		Activities:         []ActivityItem{},
		ChatMessages:       []ChatMessage{},
		Attachments:        []Attachment{},
		ArchivedGoals:      []ArchivedGoal{},
		UpdatedAt:          b.UpdatedAt,
	}
}

// ClonePersona returns a deep copy of p.
func ClonePersona(p PersonaProfile) PersonaProfile {
	cp := p
	if p.RecommendedSkillIDs != nil {
		cp.RecommendedSkillIDs = make([]string, len(p.RecommendedSkillIDs))
		copy(cp.RecommendedSkillIDs, p.RecommendedSkillIDs)
	} else {
		cp.RecommendedSkillIDs = []string{}
	}
	return cp
}

// CloneSkill returns a deep copy of sk.
func CloneSkill(sk Skill) Skill {
	cp := sk
	if sk.Triggers != nil {
		cp.Triggers = make([]string, len(sk.Triggers))
		copy(cp.Triggers, sk.Triggers)
	} else {
		cp.Triggers = []string{}
	}
	if sk.ChecklistSteps != nil {
		cp.ChecklistSteps = make([]string, len(sk.ChecklistSteps))
		copy(cp.ChecklistSteps, sk.ChecklistSteps)
	} else {
		cp.ChecklistSteps = []string{}
	}
	if sk.AllowedTools != nil {
		cp.AllowedTools = make([]string, len(sk.AllowedTools))
		copy(cp.AllowedTools, sk.AllowedTools)
	} else {
		cp.AllowedTools = []string{}
	}
	return cp
}

// ReplaceTeams overwrites existing teams in the snapshot by ID while preserving each stored AllowedWorkspaceIDs.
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
			next.AllowedWorkspaceIDs = s.Teams[i].AllowedWorkspaceIDs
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
	cp.AllowedWorkspaceIDs = append([]string{}, t.AllowedWorkspaceIDs...)
	return cp
}
