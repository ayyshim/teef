package domain

import (
	"errors"
	"reflect"
	"testing"
)

func TestTeamsForWorkspaceIsStrict(t *testing.T) {
	snap := WorkspaceSnapshot{
		Teams: []AgentTeam{
			{ID: "t1", AllowedWorkspaceIDs: []string{"ws-a"}, Name: "Alpha 1"},
			{ID: "t2", AllowedWorkspaceIDs: []string{"ws-b"}, Name: "Beta 1"},
			{ID: "t3", AllowedWorkspaceIDs: []string{"ws-a", "ws-b"}, Name: "Shared"},
			{ID: "t4", Name: "Global"},
		},
	}

	ids := func(ts []AgentTeam) []string {
		out := []string{}
		for _, tm := range ts {
			out = append(out, tm.ID)
		}
		return out
	}
	if got := ids(snap.TeamsForWorkspace("ws-a")); !reflect.DeepEqual(got, []string{"t1", "t3", "t4"}) {
		t.Fatalf("ws-a teams: %v", got)
	}
	if got := ids(snap.TeamsForWorkspace("ws-b")); !reflect.DeepEqual(got, []string{"t2", "t3", "t4"}) {
		t.Fatalf("ws-b teams: %v", got)
	}
	// Unknown workspace sees only global teams, never everything.
	if got := ids(snap.TeamsForWorkspace("ws-none")); !reflect.DeepEqual(got, []string{"t4"}) {
		t.Fatalf("unknown workspace teams: %v", got)
	}
	// A blank workspace id returns nothing (never all teams).
	got := snap.TeamsForWorkspace("")
	if got == nil || len(got) != 0 {
		t.Fatalf("expected non-nil empty slice for empty workspaceID, got %#v", got)
	}
}

func TestReplaceTeamsNeverAppendsOrDeletes(t *testing.T) {
	snap := WorkspaceSnapshot{
		Teams: []AgentTeam{
			{ID: "t1", AllowedWorkspaceIDs: []string{"ws-a"}, Name: "Alpha Old"},
			{ID: "t2", AllowedWorkspaceIDs: []string{"ws-b"}, Name: "Beta Untouched"},
		},
	}

	snap.ReplaceTeams([]AgentTeam{
		{ID: "t1", AllowedWorkspaceIDs: []string{"ws-other"}, Name: "Alpha New"},
		{ID: "t-unknown", AllowedWorkspaceIDs: []string{"ws-a"}, Name: "Should Not Append"},
	})

	if len(snap.Teams) != 2 {
		t.Fatalf("expected 2 teams (no append or delete), got %d: %+v", len(snap.Teams), snap.Teams)
	}
	if snap.Teams[0].Name != "Alpha New" {
		t.Fatalf("expected t1 name updated, got %q", snap.Teams[0].Name)
	}
	if !reflect.DeepEqual(snap.Teams[0].AllowedWorkspaceIDs, []string{"ws-a"}) {
		t.Fatalf("expected t1 allowed workspaces preserved, got %v", snap.Teams[0].AllowedWorkspaceIDs)
	}
	if snap.Teams[1].ID != "t2" || snap.Teams[1].Name != "Beta Untouched" {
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
		ID:                  "t1",
		AllowedWorkspaceIDs: []string{"ws-a"},
		Name:                "Core",
		Guardrails:          []string{"g1", "g2"},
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
	cp.AllowedWorkspaceIDs[0] = "mutated-ws"

	if src.Name != "Core" {
		t.Fatalf("source Name mutated: %q", src.Name)
	}
	if src.AllowedWorkspaceIDs[0] != "ws-a" {
		t.Fatalf("source AllowedWorkspaceIDs mutated: %v", src.AllowedWorkspaceIDs)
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

func twoWorkspaces() WorkspaceSnapshot {
	return WorkspaceSnapshot{Boards: []Board{{ID: "ws-a"}, {ID: "ws-b"}}}
}

func TestUpsertTeamDefaultsAndValidates(t *testing.T) {
	snap := twoWorkspaces()

	// Omitted list on create defaults to the requesting workspace.
	got, err := snap.UpsertTeam("ws-a", AgentTeam{ID: "t1", Name: "One"})
	if err != nil || !reflect.DeepEqual(got.AllowedWorkspaceIDs, []string{"ws-a"}) {
		t.Fatalf("create default: %v %v", got.AllowedWorkspaceIDs, err)
	}
	// Explicit empty list means global.
	got, err = snap.UpsertTeam("ws-a", AgentTeam{ID: "t2", Name: "Two", AllowedWorkspaceIDs: []string{}})
	if err != nil || len(got.AllowedWorkspaceIDs) != 0 {
		t.Fatalf("global create: %v %v", got.AllowedWorkspaceIDs, err)
	}
	// Unknown workspace in the list is rejected and nothing is stored.
	var uw *UnknownWorkspaceError
	_, err = snap.UpsertTeam("ws-a", AgentTeam{ID: "t3", Name: "Three", AllowedWorkspaceIDs: []string{"ws-a", "nope"}})
	if !errors.As(err, &uw) || uw.ID != "nope" {
		t.Fatalf("expected UnknownWorkspaceError, got %v", err)
	}
	if len(snap.Teams) != 2 {
		t.Fatalf("rejected team was stored: %d teams", len(snap.Teams))
	}
	// Unknown request workspace.
	if _, err = snap.UpsertTeam("nope", AgentTeam{ID: "t4", Name: "Four"}); !errors.Is(err, ErrWorkspaceNotFound) {
		t.Fatalf("expected ErrWorkspaceNotFound, got %v", err)
	}
	// Duplicates and blanks are cleaned.
	got, err = snap.UpsertTeam("ws-a", AgentTeam{ID: "t5", Name: "Five", AllowedWorkspaceIDs: []string{"ws-b", " ", "ws-b", "ws-a"}})
	if err != nil || !reflect.DeepEqual(got.AllowedWorkspaceIDs, []string{"ws-b", "ws-a"}) {
		t.Fatalf("cleaned list: %v %v", got.AllowedWorkspaceIDs, err)
	}
}

func TestUpsertTeamUpdateKeepsListAndRespectsScope(t *testing.T) {
	snap := twoWorkspaces()
	if _, err := snap.UpsertTeam("ws-a", AgentTeam{ID: "t1", Name: "One"}); err != nil {
		t.Fatal(err)
	}
	// Omitted list on update keeps the stored one.
	got, err := snap.UpsertTeam("ws-a", AgentTeam{ID: "t1", Name: "Renamed"})
	if err != nil || got.Name != "Renamed" || !reflect.DeepEqual(got.AllowedWorkspaceIDs, []string{"ws-a"}) {
		t.Fatalf("update keeps list: %+v %v", got, err)
	}
	if got.ShortID == "" {
		t.Fatalf("short id must be assigned")
	}
	// A workspace that is not allowed cannot update the team.
	if _, err = snap.UpsertTeam("ws-b", AgentTeam{ID: "t1", Name: "Hijack"}); !errors.Is(err, ErrTeamNotFound) {
		t.Fatalf("expected ErrTeamNotFound, got %v", err)
	}
	if snap.Teams[0].Name != "Renamed" {
		t.Fatalf("team mutated by disallowed workspace: %q", snap.Teams[0].Name)
	}
}

func TestUpsertTeamResetsDisallowedActiveTeam(t *testing.T) {
	snap := twoWorkspaces()
	snap.Boards[0].ActiveTeamID = "t1"
	snap.Boards[1].ActiveTeamID = "t1"
	snap.Teams = []AgentTeam{{ID: "t1", Name: "One"}} // global
	if _, err := snap.UpsertTeam("ws-a", AgentTeam{ID: "t1", Name: "One", AllowedWorkspaceIDs: []string{"ws-a"}}); err != nil {
		t.Fatal(err)
	}
	if snap.Boards[0].ActiveTeamID != "t1" || snap.Boards[1].ActiveTeamID != "" {
		t.Fatalf("active teams: %q %q", snap.Boards[0].ActiveTeamID, snap.Boards[1].ActiveTeamID)
	}
}

func TestDeleteTeamScope(t *testing.T) {
	snap := twoWorkspaces()
	snap.Teams = []AgentTeam{{ID: "t1", AllowedWorkspaceIDs: []string{"ws-a"}}, {ID: "g"}}
	snap.Boards[0].ActiveTeamID = "t1"
	if err := snap.DeleteTeam("ws-b", "t1"); !errors.Is(err, ErrTeamNotFound) {
		t.Fatalf("expected ErrTeamNotFound, got %v", err)
	}
	if err := snap.DeleteTeam("ws-a", "t1"); err != nil {
		t.Fatal(err)
	}
	if len(snap.Teams) != 1 || snap.Boards[0].ActiveTeamID != "" {
		t.Fatalf("after delete: %+v active=%q", snap.Teams, snap.Boards[0].ActiveTeamID)
	}
}

func TestRemoveWorkspaceFromTeams(t *testing.T) {
	snap := WorkspaceSnapshot{Teams: []AgentTeam{
		{ID: "only", AllowedWorkspaceIDs: []string{"ws-a"}},
		{ID: "both", AllowedWorkspaceIDs: []string{"ws-a", "ws-b"}},
		{ID: "global"},
	}}
	snap.RemoveWorkspaceFromTeams("ws-a")
	if len(snap.Teams) != 2 || snap.Teams[0].ID != "both" || snap.Teams[1].ID != "global" {
		t.Fatalf("teams after removal: %+v", snap.Teams)
	}
	if !reflect.DeepEqual(snap.Teams[0].AllowedWorkspaceIDs, []string{"ws-b"}) {
		t.Fatalf("both allowed: %v", snap.Teams[0].AllowedWorkspaceIDs)
	}
	if len(snap.Teams[1].AllowedWorkspaceIDs) != 0 {
		t.Fatalf("global team must stay global")
	}
}
