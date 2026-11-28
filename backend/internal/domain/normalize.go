package domain

// Normalize ensures no slice field serializes to JSON null.
func (s *WorkspaceSnapshot) Normalize() {
	if s.Boards == nil {
		s.Boards = []Board{}
	}
	for i := range s.Boards {
		s.Boards[i].Normalize()
	}
	if s.Teams == nil {
		s.Teams = []AgentTeam{}
	}
	for i := range s.Teams {
		if s.Teams[i].Members == nil {
			s.Teams[i].Members = []TeamMember{}
		}
		for j := range s.Teams[i].Members {
			if s.Teams[i].Members[j].SkillIDs == nil {
				s.Teams[i].Members[j].SkillIDs = []string{}
			}
		}
		if s.Teams[i].Guardrails == nil {
			s.Teams[i].Guardrails = []string{}
		}
		if s.Teams[i].AllowedWorkspaceIDs == nil {
			s.Teams[i].AllowedWorkspaceIDs = []string{}
		}
	}
	if s.Personas == nil {
		s.Personas = []PersonaProfile{}
	}
	for i := range s.Personas {
		if s.Personas[i].RecommendedSkillIDs == nil {
			s.Personas[i].RecommendedSkillIDs = []string{}
		}
	}
	if s.Skills == nil {
		s.Skills = []Skill{}
	}
	for i := range s.Skills {
		if s.Skills[i].Triggers == nil {
			s.Skills[i].Triggers = []string{}
		}
		if s.Skills[i].ChecklistSteps == nil {
			s.Skills[i].ChecklistSteps = []string{}
		}
		if s.Skills[i].AllowedTools == nil {
			s.Skills[i].AllowedTools = []string{}
		}
	}
	if s.Devices == nil {
		s.Devices = []ClientDevice{}
	}
	for i := range s.Devices {
		if s.Devices[i].InstalledClis == nil {
			s.Devices[i].InstalledClis = []string{}
		}
		if s.Devices[i].Directories == nil {
			s.Devices[i].Directories = []DeviceDirectory{}
		}
	}

	// Prune orphaned or duplicate board mounts referencing removed/unshared device directories.
	validDirs := make(map[string]bool)
	for _, d := range s.Devices {
		for _, dir := range d.Directories {
			validDirs[d.ID+"\x00"+dir.ID] = true
		}
	}
	for i := range s.Boards {
		if len(s.Boards[i].MountedDirectories) == 0 {
			continue
		}
		seen := make(map[string]bool, len(s.Boards[i].MountedDirectories))
		cleaned := make([]MountedDirectory, 0, len(s.Boards[i].MountedDirectories))
		for _, m := range s.Boards[i].MountedDirectories {
			key := m.DeviceID + "\x00" + m.DirectoryID
			if validDirs[key] && !seen[key] {
				seen[key] = true
				cleaned = append(cleaned, m)
			}
		}
		s.Boards[i].MountedDirectories = cleaned
	}
	s.BackfillShortIDs()
}

func (b *Board) Normalize() {
	if b.MountedDirectories == nil {
		b.MountedDirectories = []MountedDirectory{}
	}
	if b.Nodes == nil {
		b.Nodes = []CanvasNode{}
	}
	for i := range b.Nodes {
		b.Nodes[i].Normalize()
	}
	if b.Edges == nil {
		b.Edges = []CanvasEdge{}
	}
	if b.InboxItems == nil {
		b.InboxItems = []InboxItem{}
	}
	if b.Activities == nil {
		b.Activities = []ActivityItem{}
	}
	if b.ChatMessages == nil {
		b.ChatMessages = []ChatMessage{}
	}
	if b.Attachments == nil {
		b.Attachments = []Attachment{}
	}
	if b.ID != "" {
		for i := range b.Attachments {
			if b.Attachments[i].WorkspaceID == "" {
				b.Attachments[i].WorkspaceID = b.ID
			}
		}
	}
	if b.ArchivedGoals == nil {
		b.ArchivedGoals = []ArchivedGoal{}
	}
	for i := range b.ArchivedGoals {
		ag := &b.ArchivedGoals[i]
		ag.Goal.Normalize()
		if ag.Tasks == nil {
			ag.Tasks = []CanvasNode{}
		}
		for j := range ag.Tasks {
			ag.Tasks[j].Normalize()
		}
		if ag.Outputs == nil {
			ag.Outputs = []CanvasNode{}
		}
		for j := range ag.Outputs {
			ag.Outputs[j].Normalize()
		}
		if ag.Attachments == nil {
			ag.Attachments = []Attachment{}
		}
		if b.ID != "" {
			for j := range ag.Attachments {
				if ag.Attachments[j].WorkspaceID == "" {
					ag.Attachments[j].WorkspaceID = b.ID
				}
			}
		}
		if ag.Edges == nil {
			ag.Edges = []CanvasEdge{}
		}
		if ag.Frames == nil {
			ag.Frames = []CanvasNode{}
		}
		if ag.Activities == nil {
			ag.Activities = []ActivityItem{}
		}
		if ag.Messages == nil {
			ag.Messages = []ChatMessage{}
		}
	}
	if b.Viewport.Zoom <= 0 {
		b.Viewport.Zoom = 0.85
	}
	b.AssignShortIDs()
}

func (n *CanvasNode) Normalize() {
	switch n.Type {
	case "goal":
		if n.SpawnedTaskIDs == nil {
			n.SpawnedTaskIDs = []string{}
		}
		if n.Plan != nil && n.Plan.Tasks == nil {
			n.Plan.Tasks = []PlannedTask{}
		}
	case "agent":
		if n.Steps == nil {
			n.Steps = []AgentStep{}
		}
		if n.Logs == nil {
			n.Logs = []string{}
		}
		if n.TerminalLines == nil {
			n.TerminalLines = []TerminalLine{}
		}
		if n.EquippedSkillIDs == nil {
			n.EquippedSkillIDs = []string{}
		}
	case "diff":
		if n.Lines == nil {
			n.Lines = []DiffLine{}
		}
		if n.Comments == nil {
			n.Comments = []DiffComment{}
		}
	case "memory":
		if n.Entries == nil {
			n.Entries = []MemoryEntry{}
		}
	}
}
