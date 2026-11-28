package domain

import "testing"

func TestTeamsForWorkspace(t *testing.T) {
	snap := WorkspaceSnapshot{
		Teams: []AgentTeam{
			{ID: "t1", WorkspaceID: "ws-a", Name: "Alpha 1"},
			{ID: "t2", WorkspaceID: "ws-b", Name: "Beta 1"},
			{ID: "t3", WorkspaceID: "ws-a", Name: "Alpha 2"},
		},
	}

	gotA := snap.TeamsForWorkspace("ws-a")
	if len(gotA) != 2 || gotA[0].ID != "t1" || gotA[1].ID != "t3" {
		t.Fatalf("unexpected ws-a teams: %+v", gotA)
	}

	gotEmpty := snap.TeamsForWorkspace("ws-none")
	if gotEmpty == nil || len(gotEmpty) != 0 {
		t.Fatalf("expected non-nil empty slice for unknown workspace, got %#v", gotEmpty)
	}

	gotBlank := snap.TeamsForWorkspace("")
	if gotBlank == nil || len(gotBlank) != 0 {
		t.Fatalf("expected non-nil empty slice for empty workspaceID, got %#v", gotBlank)
	}
}

func TestReplaceTeamsNeverAppendsOrDeletes(t *testing.T) {
	snap := WorkspaceSnapshot{
		Teams: []AgentTeam{
			{ID: "t1", WorkspaceID: "ws-a", Name: "Alpha Old"},
			{ID: "t2", WorkspaceID: "ws-b", Name: "Beta Untouched"},
		},
	}

	snap.ReplaceTeams([]AgentTeam{
		{ID: "t1", WorkspaceID: "ws-other", Name: "Alpha New"},
		{ID: "t-unknown", WorkspaceID: "ws-a", Name: "Should Not Append"},
	})

	if len(snap.Teams) != 2 {
		t.Fatalf("expected 2 teams (no append or delete), got %d: %+v", len(snap.Teams), snap.Teams)
	}
	if snap.Teams[0].Name != "Alpha New" {
		t.Fatalf("expected t1 name updated, got %q", snap.Teams[0].Name)
	}
	if snap.Teams[0].WorkspaceID != "ws-a" {
		t.Fatalf("expected t1 WorkspaceID preserved as ws-a, got %q", snap.Teams[0].WorkspaceID)
	}
	if snap.Teams[1].ID != "t2" || snap.Teams[1].Name != "Beta Untouched" || snap.Teams[1].WorkspaceID != "ws-b" {
		t.Fatalf("expected t2 untouched, got %+v", snap.Teams[1])
	}
}

func TestDefaultWorkspaceIDSkipsArchived(t *testing.T) {
	snap := WorkspaceSnapshot{
		Boards: []Board{
			{ID: "ws-1", Archived: true},
			{ID: "ws-2", Archived: false},
			{ID: "ws-3", Archived: false},
		},
	}
	if got := snap.DefaultWorkspaceID(); got != "ws-2" {
		t.Fatalf("expected ws-2, got %q", got)
	}

	allArchived := WorkspaceSnapshot{
		Boards: []Board{
			{ID: "ws-1", Archived: true},
			{ID: "ws-2", Archived: true},
		},
	}
	if got := allArchived.DefaultWorkspaceID(); got != "ws-1" {
		t.Fatalf("expected fallback ws-1 when all archived, got %q", got)
	}

	empty := WorkspaceSnapshot{}
	if got := empty.DefaultWorkspaceID(); got != "" {
		t.Fatalf("expected empty string for no boards, got %q", got)
	}
}

func TestCloneTeamIsDeep(t *testing.T) {
	src := AgentTeam{
		ID:          "t1",
		WorkspaceID: "ws-a",
		Name:        "Core",
		Guardrails:  []string{"g1", "g2"},
		Members: []TeamMember{
			{ID: "m1", Name: "Ada", SkillIDs: []string{"s1", "s2"}},
		},
	}

	cp := CloneTeam(src)
	cp.Name = "Changed"
	cp.Guardrails[0] = "mutated-g"
	cp.Guardrails = append(cp.Guardrails, "g3")
	cp.Members[0].Name = "Mutated"
	cp.Members[0].SkillIDs[0] = "mutated-s"
	cp.Members = append(cp.Members, TeamMember{ID: "m2"})

	if src.Name != "Core" {
		t.Fatalf("source Name mutated: %q", src.Name)
	}
	if len(src.Guardrails) != 2 || src.Guardrails[0] != "g1" {
		t.Fatalf("source Guardrails mutated: %+v", src.Guardrails)
	}
	if len(src.Members) != 1 || src.Members[0].Name != "Ada" {
		t.Fatalf("source Members mutated: %+v", src.Members)
	}
	if len(src.Members[0].SkillIDs) != 2 || src.Members[0].SkillIDs[0] != "s1" {
		t.Fatalf("source Member SkillIDs mutated: %+v", src.Members[0].SkillIDs)
	}
}
