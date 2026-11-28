package store

import (
	"context"
	"testing"
)

func TestStoreSeedWithoutSimStartsClean(t *testing.T) {
	st, err := New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	snap := st.Snapshot()
	if len(snap.Devices) != 0 {
		t.Fatalf("expected 0 devices when sim=false, got %d", len(snap.Devices))
	}
	if len(snap.Teams) != 0 {
		t.Fatalf("expected 0 teams when sim=false, got %d", len(snap.Teams))
	}
	if len(snap.Personas) == 0 {
		t.Fatalf("expected starter personas library when sim=false")
	}
	if len(snap.Skills) == 0 {
		t.Fatalf("expected starter skills library when sim=false")
	}
	if len(snap.Boards) != 1 {
		t.Fatalf("expected 1 blank workspace when sim=false, got %d", len(snap.Boards))
	}
	b := snap.Boards[0]
	if b.ActiveTeamID != "" {
		t.Fatalf("expected empty ActiveTeamID when sim=false, got %q", b.ActiveTeamID)
	}
	if b.SimulationRunning {
		t.Fatalf("expected SimulationRunning=false when sim=false")
	}
	if len(b.Nodes) != 0 || len(b.ChatMessages) != 0 {
		t.Fatalf("expected blank board with 0 nodes and 0 chat messages, got nodes=%d chats=%d", len(b.Nodes), len(b.ChatMessages))
	}
}

func TestDefaultPersonasAndSkillsIntegrity(t *testing.T) {
	skills := DefaultSkills()
	skillIDs := make(map[string]bool, len(skills))
	for _, sk := range skills {
		if skillIDs[sk.ID] {
			t.Fatalf("duplicate skill ID %q", sk.ID)
		}
		skillIDs[sk.ID] = true
	}
	personas := DefaultPersonas()
	personaIDs := make(map[string]bool, len(personas))
	for _, p := range personas {
		if personaIDs[p.ID] {
			t.Fatalf("duplicate persona ID %q", p.ID)
		}
		personaIDs[p.ID] = true
		for _, sid := range p.RecommendedSkillIDs {
			if !skillIDs[sid] {
				t.Fatalf("persona %q references unknown skill %q", p.ID, sid)
			}
		}
	}
}

func TestDefaultTeamsOwnedByDefaultBoards(t *testing.T) {
	boards := DefaultBoards()
	teams := DefaultTeams()

	boardByActiveTeam := make(map[string]string, len(boards))
	for _, b := range boards {
		if b.ActiveTeamID != "" {
			boardByActiveTeam[b.ActiveTeamID] = b.ID
		}
	}
	for _, team := range teams {
		wantBoard, ok := boardByActiveTeam[team.ID]
		if !ok {
			t.Fatalf("default team %q is not referenced as ActiveTeamID by any default board", team.ID)
		}
		if len(team.AllowedWorkspaceIDs) != 1 || team.AllowedWorkspaceIDs[0] != wantBoard {
			t.Fatalf("default team %q has AllowedWorkspaceIDs=%v, want [%q]", team.ID, team.AllowedWorkspaceIDs, wantBoard)
		}
	}
}
