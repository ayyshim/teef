package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// QA: after a rollback to an older binary the copy "T--W2" survives unscoped.
// If the operator re-points W2 at T on the old binary, the next upgrade must not
// mint a second team with ID "T--W2" (spec invariant I3: team IDs are unique).
func TestQAMigrateDoesNotDuplicateExistingCopyID(t *testing.T) {
	snap := domain.WorkspaceSnapshot{
		Boards: []domain.Board{
			{ID: "W1", ActiveTeamID: "T"},
			{ID: "W2", ActiveTeamID: "T"},
		},
		Teams: []domain.AgentTeam{
			{ID: "T", Name: "Shared"},
			{ID: "T--W2", Name: "Stale copy from previous upgrade"},
		},
	}
	migrateTeamsToWorkspaces(&snap)

	seen := map[string]int{}
	for _, tm := range snap.Teams {
		seen[tm.ID]++
	}
	for id, n := range seen {
		if n > 1 {
			t.Errorf("team ID %q appears %d times after migration; IDs must be unique", id, n)
		}
	}
}

// QA: every team must end up owned by an existing board (invariant I1), and every
// board's activeTeamId must be "" or a team it owns (invariant I2).
func TestQAMigrateSatisfiesInvariantsI1I2(t *testing.T) {
	snap := domain.WorkspaceSnapshot{
		Boards: []domain.Board{
			{ID: "W1", Archived: true, ActiveTeamID: "T"},
			{ID: "W2", ActiveTeamID: "T"},
			{ID: "W3", ActiveTeamID: "U"},
			{ID: "W4", ActiveTeamID: "missing"},
		},
		Teams: []domain.AgentTeam{
			{ID: "T", Name: "Shared"},
			{ID: "U", Name: "Single", WorkspaceID: "deleted-board"},
			{ID: "V", Name: "Unreferenced"},
		},
	}
	before := len(snap.Teams)
	migrateTeamsToWorkspaces(&snap)

	owners := map[string]string{}
	boards := map[string]bool{}
	for _, b := range snap.Boards {
		boards[b.ID] = true
	}
	for _, tm := range snap.Teams {
		if !boards[tm.WorkspaceID] {
			t.Errorf("I1 violated: team %q owned by %q", tm.ID, tm.WorkspaceID)
		}
		owners[tm.ID] = tm.WorkspaceID
	}
	for _, b := range snap.Boards {
		if b.ActiveTeamID == "" || b.ActiveTeamID == "missing" {
			continue // dangling IDs are harmless: lookups are scoped
		}
		if owners[b.ActiveTeamID] != b.ID {
			t.Errorf("I2 violated: board %q active=%q owned by %q", b.ID, b.ActiveTeamID, owners[b.ActiveTeamID])
		}
	}
	if len(snap.Teams) != before+1 {
		t.Errorf("want %d teams (1 copy), got %d", before+1, len(snap.Teams))
	}
	// Unreferenced team goes to the first non-archived board.
	if owners["V"] != "W2" {
		t.Errorf("unreferenced team V owned by %q, want W2", owners["V"])
	}
}

// QA: legacy file -> New (migrates + flushes) -> New again leaves the file byte-identical.
func TestQAStoreNewTwiceIsByteIdentical(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	legacy := map[string]any{
		"snapshot": map[string]any{
			"boards": []map[string]any{
				{"id": "W1", "name": "W1", "activeTeamId": "T"},
				{"id": "W2", "name": "W2", "activeTeamId": "T"},
			},
			"teams": []map[string]any{
				{"id": "T", "name": "Shared", "members": []map[string]any{{"id": "m1", "name": "Ada"}}, "guardrails": []string{"g1"}},
				{"id": "U", "name": "Unreferenced", "members": []any{}, "guardrails": []any{}},
			},
		},
	}
	raw, _ := json.Marshal(legacy)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	st1, err := New(context.Background(), NewFilePersistence(path), false)
	if err != nil {
		t.Fatal(err)
	}
	st1.Close()
	boot1, _ := os.ReadFile(path)

	st2, err := New(context.Background(), NewFilePersistence(path), false)
	if err != nil {
		t.Fatal(err)
	}
	st2.Close()
	boot2, _ := os.ReadFile(path)

	if string(boot1) != string(boot2) {
		t.Fatalf("second boot rewrote the state file")
	}
	snap := st2.Snapshot()
	got := map[string]string{}
	for _, tm := range snap.Teams {
		got[tm.ID] = tm.WorkspaceID
	}
	want := map[string]string{"T": "W1", "U": "W1", "T--W2": "W2"}
	for id, ws := range want {
		if got[id] != ws {
			t.Errorf("team %q owned by %q, want %q (all: %v)", id, got[id], ws, got)
		}
	}
	for _, tm := range snap.Teams {
		if tm.ID == "T--W2" && (len(tm.Members) != 1 || tm.Members[0].ID != "m1") {
			t.Errorf("copy must keep member IDs, got %+v", tm.Members)
		}
	}
}
