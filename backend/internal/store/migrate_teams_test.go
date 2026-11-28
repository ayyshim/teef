package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func TestMigrateBackfillsAllowedFromLegacyWorkspace(t *testing.T) {
	snap := domain.WorkspaceSnapshot{Teams: []domain.AgentTeam{
		{ID: "t1", WorkspaceID: "W1"},
		{ID: "t2"},
		{ID: "t3", WorkspaceID: "W1", AllowedWorkspaceIDs: []string{"W2", "W3"}},
	}}
	if n := migrateTeamsToAllowedWorkspaces(&snap); n != 2 {
		t.Fatalf("expected 2 migrated teams, got %d", n)
	}
	if got := snap.Teams[0].AllowedWorkspaceIDs; !reflect.DeepEqual(got, []string{"W1"}) {
		t.Fatalf("t1 allowed = %v", got)
	}
	if len(snap.Teams[1].AllowedWorkspaceIDs) != 0 {
		t.Fatalf("legacy-free team must stay global, got %v", snap.Teams[1].AllowedWorkspaceIDs)
	}
	if got := snap.Teams[2].AllowedWorkspaceIDs; !reflect.DeepEqual(got, []string{"W2", "W3"}) {
		t.Fatalf("existing allowed list must win, got %v", got)
	}
	for _, tm := range snap.Teams {
		if tm.WorkspaceID != "" {
			t.Fatalf("legacy workspaceId not cleared on %s", tm.ID)
		}
	}
	if n := migrateTeamsToAllowedWorkspaces(&snap); n != 0 {
		t.Fatalf("second run must be a no-op, migrated %d", n)
	}
}

func TestStoreNewMigratesLegacyFileAndFlushes(t *testing.T) {
	fp := NewFilePersistence(filepath.Join(t.TempDir(), "state.json"))
	legacy := &persistedState{
		Settings: defaultHubSettings(),
		Snapshot: domain.WorkspaceSnapshot{
			Boards: []domain.Board{{ID: "W1", Name: "One"}, {ID: "W2", Name: "Two"}},
			Teams: []domain.AgentTeam{
				{ID: "T1", WorkspaceID: "W1", Name: "Owned"},
				{ID: "T2", Name: "Unowned"},
			},
		},
	}
	if err := fp.Save(context.Background(), legacy); err != nil {
		t.Fatalf("seed legacy file: %v", err)
	}

	st1, err := New(context.Background(), fp, false)
	if err != nil {
		t.Fatalf("first New: %v", err)
	}
	snap1 := st1.Snapshot()
	if len(snap1.Teams) != 2 {
		t.Fatalf("expected 2 teams, got %d", len(snap1.Teams))
	}
	if got := snap1.TeamsForWorkspace("W1"); len(got) != 2 {
		t.Fatalf("W1 should see owned + global team, got %d", len(got))
	}
	got, _ := st1.TeamsForWorkspace("W2")
	if len(got) != 1 || got[0].ID != "T2" {
		t.Fatalf("W2 should see only the global team, got %+v", got)
	}

	reloaded, err := fp.Load(context.Background())
	if err != nil {
		t.Fatalf("fp.Load: %v", err)
	}
	for _, tm := range reloaded.Snapshot.Teams {
		if tm.WorkspaceID != "" {
			t.Fatalf("persisted team %s still has legacy workspaceId", tm.ID)
		}
	}

	st2, err := New(context.Background(), fp, false)
	if err != nil {
		t.Fatalf("second New: %v", err)
	}
	b1, _ := json.Marshal(snap1)
	b2, _ := json.Marshal(st2.Snapshot())
	if string(b1) != string(b2) {
		t.Fatalf("second New changed snapshot:\n1=%s\n2=%s", b1, b2)
	}
}

func TestStoreNewMigrationPreservesTeamsAndResetsForeignActiveTeam(t *testing.T) {
	fp := NewFilePersistence(filepath.Join(t.TempDir(), "state.json"))
	legacy := &persistedState{
		Settings: defaultHubSettings(),
		Snapshot: domain.WorkspaceSnapshot{
			Boards: []domain.Board{
				{ID: "W1", Name: "One", ActiveTeamID: "T1"},
				{ID: "W2", Name: "Two", ActiveTeamID: "T1"}, // T1 is owned by W1
				{ID: "W3", Name: "Three", ActiveTeamID: "T3"},
			},
			Teams: []domain.AgentTeam{
				{ID: "T1", WorkspaceID: "W1", Name: "One team", Mission: "m1", Guardrails: []string{"g1"}},
				{ID: "T2", WorkspaceID: "W2", Name: "Two team"},
				{ID: "T3", Name: "Global team"},
			},
		},
	}
	if err := fp.Save(context.Background(), legacy); err != nil {
		t.Fatalf("seed legacy file: %v", err)
	}
	st, err := New(context.Background(), fp, false)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	snap := st.Snapshot()

	byID := map[string]domain.AgentTeam{}
	for _, tm := range snap.Teams {
		byID[tm.ID] = tm
	}
	if len(byID) != 3 {
		t.Fatalf("migration changed team count: %+v", snap.Teams)
	}
	if tm := byID["T1"]; tm.Name != "One team" || tm.Mission != "m1" || !reflect.DeepEqual(tm.Guardrails, []string{"g1"}) {
		t.Fatalf("T1 fields not preserved: %+v", tm)
	}
	for id, want := range map[string][]string{"T1": {"W1"}, "T2": {"W2"}, "T3": {}} {
		if got := byID[id].AllowedWorkspaceIDs; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s allowed = %v, want %v", id, got, want)
		}
	}
	active := map[string]string{}
	for _, b := range snap.Boards {
		active[b.ID] = b.ActiveTeamID
	}
	if active["W1"] != "T1" || active["W2"] != "" || active["W3"] != "T3" {
		t.Fatalf("active teams after migration: %v", active)
	}
}
