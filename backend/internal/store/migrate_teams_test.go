package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func TestMigrateCopiesSharedTeamPerReferencingWorkspace(t *testing.T) {
	snap := domain.WorkspaceSnapshot{
		Boards: []domain.Board{
			{ID: "W1", ActiveTeamID: "T"},
			{ID: "W2", ActiveTeamID: "T"},
			{ID: "W3", Archived: true, ActiveTeamID: "T"},
			{ID: "W4", ActiveTeamID: ""},
		},
		Teams: []domain.AgentTeam{
			{
				ID:         "T",
				Name:       "Shared",
				Guardrails: []string{"g1"},
				Members:    []domain.TeamMember{{ID: "mem-ada", Name: "Ada", SkillIDs: []string{"s1"}}},
			},
			{ID: "U", Name: "Unused"},
		},
	}

	changed := migrateTeamsToWorkspaces(&snap)
	if !changed {
		t.Fatalf("expected migration to report changed=true")
	}
	if len(snap.Teams) != 4 {
		t.Fatalf("expected 4 teams (2 orig + 2 copies), got %d: %+v", len(snap.Teams), snap.Teams)
	}

	byID := make(map[string]domain.AgentTeam, len(snap.Teams))
	for _, team := range snap.Teams {
		byID[team.ID] = team
	}
	if byID["T"].WorkspaceID != "W1" {
		t.Fatalf("expected T owned by W1, got %q", byID["T"].WorkspaceID)
	}
	if byID["U"].WorkspaceID != "W1" {
		t.Fatalf("expected U owned by W1 (default workspace), got %q", byID["U"].WorkspaceID)
	}
	if byID["T--W2"].WorkspaceID != "W2" {
		t.Fatalf("expected T--W2 owned by W2, got %q", byID["T--W2"].WorkspaceID)
	}
	if byID["T--W3"].WorkspaceID != "W3" {
		t.Fatalf("expected T--W3 owned by W3, got %q", byID["T--W3"].WorkspaceID)
	}
	// Member IDs preserved in copies so existing pods still resolve their member.
	if len(byID["T--W2"].Members) != 1 || byID["T--W2"].Members[0].ID != "mem-ada" {
		t.Fatalf("expected T--W2 to keep member ID mem-ada, got %+v", byID["T--W2"].Members)
	}
	if len(byID["T--W3"].Members) != 1 || byID["T--W3"].Members[0].ID != "mem-ada" {
		t.Fatalf("expected T--W3 to keep member ID mem-ada, got %+v", byID["T--W3"].Members)
	}
	// Repointed activeTeamId for subsequent boards.
	if snap.Boards[0].ActiveTeamID != "T" {
		t.Fatalf("expected W1 activeTeamId=T, got %q", snap.Boards[0].ActiveTeamID)
	}
	if snap.Boards[1].ActiveTeamID != "T--W2" {
		t.Fatalf("expected W2 activeTeamId=T--W2, got %q", snap.Boards[1].ActiveTeamID)
	}
	if snap.Boards[2].ActiveTeamID != "T--W3" {
		t.Fatalf("expected W3 activeTeamId=T--W3, got %q", snap.Boards[2].ActiveTeamID)
	}
	if snap.Boards[3].ActiveTeamID != "" {
		t.Fatalf("expected W4 activeTeamId empty, got %q", snap.Boards[3].ActiveTeamID)
	}
}

func TestMigrateUnreferencedTeamGoesToDefaultWorkspace(t *testing.T) {
	snap := domain.WorkspaceSnapshot{
		Boards: []domain.Board{
			{ID: "W1", Archived: true},
			{ID: "W2", Archived: false},
		},
		Teams: []domain.AgentTeam{
			{ID: "U", Name: "Unreferenced"},
		},
	}

	if !migrateTeamsToWorkspaces(&snap) {
		t.Fatalf("expected changed=true")
	}
	if snap.Teams[0].WorkspaceID != "W2" {
		t.Fatalf("expected unreferenced team to go to first non-archived board W2, got %q", snap.Teams[0].WorkspaceID)
	}
}

func TestMigrateIsIdempotentAndDeterministic(t *testing.T) {
	makeLegacy := func() domain.WorkspaceSnapshot {
		return domain.WorkspaceSnapshot{
			Boards: []domain.Board{
				{ID: "W1", ActiveTeamID: "T1"},
				{ID: "W2", ActiveTeamID: "T1"},
				{ID: "W3", ActiveTeamID: ""},
			},
			Teams: []domain.AgentTeam{
				{ID: "T1", Name: "Squad", Members: []domain.TeamMember{{ID: "m1", Name: "Ada"}}},
				{ID: "T2", Name: "Spare"},
			},
		}
	}

	a := makeLegacy()
	if !migrateTeamsToWorkspaces(&a) {
		t.Fatalf("first run should change snapshot")
	}
	firstJSON, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("marshal first: %v", err)
	}

	if migrateTeamsToWorkspaces(&a) {
		t.Fatalf("second run should report changed=false")
	}
	secondJSON, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("marshal second: %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatalf("second run mutated snapshot:\nfirst=%s\nsecond=%s", firstJSON, secondJSON)
	}

	b := makeLegacy()
	migrateTeamsToWorkspaces(&b)
	bJSON, err := json.Marshal(b)
	if err != nil {
		t.Fatalf("marshal b: %v", err)
	}
	if string(firstJSON) != string(bJSON) {
		t.Fatalf("migration not deterministic across separate runs:\na=%s\nb=%s", firstJSON, bJSON)
	}
}

func TestMigrateRehomesOrphanTeam(t *testing.T) {
	snap := domain.WorkspaceSnapshot{
		Boards: []domain.Board{
			{ID: "W1", ActiveTeamID: ""},
			{ID: "W2", ActiveTeamID: "orphan-ref"},
		},
		Teams: []domain.AgentTeam{
			{ID: "orphan-unref", WorkspaceID: "deleted-ws", Name: "Orphan Unref"},
			{ID: "orphan-ref", WorkspaceID: "deleted-ws", Name: "Orphan Ref"},
		},
	}

	if !migrateTeamsToWorkspaces(&snap) {
		t.Fatalf("expected changed=true for orphaned teams")
	}
	if snap.Teams[0].WorkspaceID != "W1" {
		t.Fatalf("expected unreferenced orphan to rehome to W1, got %q", snap.Teams[0].WorkspaceID)
	}
	if snap.Teams[1].WorkspaceID != "W2" {
		t.Fatalf("expected referenced orphan to rehome to W2, got %q", snap.Teams[1].WorkspaceID)
	}
}

func TestMigrateNeverDeletes(t *testing.T) {
	snap := domain.WorkspaceSnapshot{
		Boards: []domain.Board{
			{ID: "W1", ActiveTeamID: "t1"},
			{ID: "W2", ActiveTeamID: "t1"},
		},
		Teams: []domain.AgentTeam{
			{ID: "t1", Name: "One"},
			{ID: "t2", Name: "Two"},
			{ID: "t3", WorkspaceID: "W2", Name: "Three"},
		},
	}
	origIDs := []string{"t1", "t2", "t3"}
	beforeCount := len(snap.Teams)

	scoped, copies := migrateTeamsToWorkspacesStats(&snap)
	if scoped != 2 || copies != 1 {
		t.Fatalf("expected scoped=2 copies=1, got scoped=%d copies=%d", scoped, copies)
	}
	if len(snap.Teams) != beforeCount+copies {
		t.Fatalf("expected %d teams, got %d", beforeCount+copies, len(snap.Teams))
	}
	present := make(map[string]bool, len(snap.Teams))
	for _, team := range snap.Teams {
		present[team.ID] = true
	}
	for _, id := range origIDs {
		if !present[id] {
			t.Fatalf("original team ID %q was deleted", id)
		}
	}
}

func TestStoreNewMigratesLegacyFileAndFlushes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	fp := NewFilePersistence(path)

	legacy := &persistedState{
		Settings: defaultHubSettings(),
		Snapshot: domain.WorkspaceSnapshot{
			Boards: []domain.Board{
				{ID: "W1", Name: "One", ActiveTeamID: "T1"},
				{ID: "W2", Name: "Two", ActiveTeamID: "T1"},
			},
			Teams: []domain.AgentTeam{
				{ID: "T1", Name: "Shared", Members: []domain.TeamMember{{ID: "m1", Name: "Ada"}}},
				{ID: "T2", Name: "Unused"},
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
	if len(snap1.Teams) != 3 {
		t.Fatalf("expected 3 teams after migration, got %d", len(snap1.Teams))
	}

	// Verify flushed file on disk already has workspaceId populated.
	reloaded, err := fp.Load(context.Background())
	if err != nil {
		t.Fatalf("fp.Load: %v", err)
	}
	if len(reloaded.Snapshot.Teams) != 3 {
		t.Fatalf("expected 3 teams persisted to disk, got %d", len(reloaded.Snapshot.Teams))
	}
	for _, team := range reloaded.Snapshot.Teams {
		if team.WorkspaceID == "" {
			t.Fatalf("persisted team %q still has empty WorkspaceID", team.ID)
		}
	}

	// Second New should be a no-op with identical state.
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

func TestMigrateRollbackThenReapply(t *testing.T) {
	stripWorkspaceIDs := func(snap *domain.WorkspaceSnapshot) {
		for i := range snap.Teams {
			snap.Teams[i].WorkspaceID = ""
		}
	}

	snap := domain.WorkspaceSnapshot{
		Boards: []domain.Board{
			{ID: "W1", ActiveTeamID: "T"},
			{ID: "W2", ActiveTeamID: "T"},
		},
		Teams: []domain.AgentTeam{
			{
				ID:         "T",
				Name:       "Shared",
				Guardrails: []string{"g1"},
				Members:    []domain.TeamMember{{ID: "m1", Name: "Ada"}},
			},
		},
	}

	// 1. First upgrade.
	if !migrateTeamsToWorkspaces(&snap) {
		t.Fatalf("first upgrade should change snapshot")
	}
	afterUpgrade1, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal upgrade 1: %v", err)
	}

	// 2. Rollback (legacy binary drops workspaceId) without changing activeTeamId, then re-apply.
	stripWorkspaceIDs(&snap)
	if !migrateTeamsToWorkspaces(&snap) {
		t.Fatalf("re-apply after rollback should re-scope teams")
	}
	afterPlainReapply, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal plain reapply: %v", err)
	}
	if string(afterUpgrade1) != string(afterPlainReapply) {
		t.Fatalf("plain rollback+reapply diverged:\nupgrade1=%s\nreapply=%s", afterUpgrade1, afterPlainReapply)
	}

	// 3. Rollback + operator repoints W2 back to T on legacy binary, then re-apply.
	stripWorkspaceIDs(&snap)
	snap.Boards[1].ActiveTeamID = "T"

	// Keep a parallel copy to verify determinism across separate runs.
	var snapCopy domain.WorkspaceSnapshot
	rawBeforeReapply, _ := json.Marshal(snap)
	if err := json.Unmarshal(rawBeforeReapply, &snapCopy); err != nil {
		t.Fatalf("clone snapshot: %v", err)
	}

	if !migrateTeamsToWorkspaces(&snap) {
		t.Fatalf("re-apply after rollback+repoint should change snapshot")
	}
	afterRepointReapply, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal repoint reapply: %v", err)
	}

	// Verify uniqueness (I3), valid board ownership (I1), and active team ownership (I2).
	owners := make(map[string]string, len(snap.Teams))
	for _, tm := range snap.Teams {
		if _, dup := owners[tm.ID]; dup {
			t.Fatalf("duplicate team ID %q after rollback+reapply", tm.ID)
		}
		if tm.WorkspaceID != "W1" && tm.WorkspaceID != "W2" {
			t.Fatalf("team %q assigned to invalid workspace %q", tm.ID, tm.WorkspaceID)
		}
		owners[tm.ID] = tm.WorkspaceID
	}
	if len(snap.Teams) != 3 {
		t.Fatalf("expected 3 teams (T, T--W2, T--W2--2), got %d: %+v", len(snap.Teams), snap.Teams)
	}
	if owners["T"] != "W1" || owners["T--W2"] != "W1" || owners["T--W2--2"] != "W2" {
		t.Fatalf("unexpected team ownership: %v", owners)
	}
	if snap.Boards[0].ActiveTeamID != "T" || snap.Boards[1].ActiveTeamID != "T--W2--2" {
		t.Fatalf("unexpected active teams: W1=%q W2=%q", snap.Boards[0].ActiveTeamID, snap.Boards[1].ActiveTeamID)
	}
	// New copy keeps member IDs and guardrails from T.
	for _, tm := range snap.Teams {
		if tm.ID == "T--W2--2" {
			if len(tm.Members) != 1 || tm.Members[0].ID != "m1" {
				t.Fatalf("expected T--W2--2 to keep member m1, got %+v", tm.Members)
			}
			if len(tm.Guardrails) != 1 || tm.Guardrails[0] != "g1" {
				t.Fatalf("expected T--W2--2 to keep guardrail g1, got %+v", tm.Guardrails)
			}
		}
	}

	// 4. Idempotency: running migration a second time changes nothing.
	if migrateTeamsToWorkspaces(&snap) {
		t.Fatalf("second run after rollback+reapply should report changed=false")
	}
	afterSecondRun, _ := json.Marshal(snap)
	if string(afterRepointReapply) != string(afterSecondRun) {
		t.Fatalf("second run mutated snapshot:\nfirst=%s\nsecond=%s", afterRepointReapply, afterSecondRun)
	}

	// 5. Determinism: separate run on the same rollback input yields byte-identical output.
	migrateTeamsToWorkspaces(&snapCopy)
	afterCopyRun, _ := json.Marshal(snapCopy)
	if string(afterRepointReapply) != string(afterCopyRun) {
		t.Fatalf("re-apply not deterministic:\na=%s\nb=%s", afterRepointReapply, afterCopyRun)
	}

	// 6. Another rollback + repoint mints the next deterministic suffix ("T--W2--3").
	stripWorkspaceIDs(&snap)
	snap.Boards[1].ActiveTeamID = "T"
	if !migrateTeamsToWorkspaces(&snap) {
		t.Fatalf("second rollback+repoint should change snapshot")
	}
	if snap.Boards[1].ActiveTeamID != "T--W2--3" {
		t.Fatalf("expected W2 activeTeamId=T--W2--3, got %q", snap.Boards[1].ActiveTeamID)
	}
}
