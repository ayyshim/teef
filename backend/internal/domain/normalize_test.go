package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeEliminatesNullSlices(t *testing.T) {
	snap := WorkspaceSnapshot{
		Boards: []Board{{
			ID: "b1",
			Nodes: []CanvasNode{
				{ID: "g1", Type: "goal"},
				{ID: "a1", Type: "agent"},
				{ID: "d1", Type: "diff"},
				{ID: "m1", Type: "memory"},
			},
			ArchivedGoals: []ArchivedGoal{{ID: "arch1", Goal: CanvasNode{ID: "g0", Type: "goal"}}},
		}},
		Teams:    []AgentTeam{{ID: "t1", Members: []TeamMember{{ID: "m1"}}}},
		Personas: []PersonaProfile{{ID: "p1"}},
		Skills:   []Skill{{ID: "s1"}},
		Devices:  []ClientDevice{{ID: "dev1"}},
	}
	snap.Normalize()

	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), ":null") {
		t.Fatalf("normalized snapshot still contains null JSON field: %s", string(raw))
	}
}

func TestNormalizePrunesOrphanedMountedDirectories(t *testing.T) {
	snap := WorkspaceSnapshot{
		Boards: []Board{{
			ID: "b1",
			MountedDirectories: []MountedDirectory{
				{DeviceID: "dev1", DirectoryID: "dir-valid"},
				{DeviceID: "dev1", DirectoryID: "dir-valid"},   // duplicate
				{DeviceID: "dev1", DirectoryID: "dir-removed"}, // stale
				{DeviceID: "dev-gone", DirectoryID: "dir-x"},   // gone device
			},
		}},
		Devices: []ClientDevice{{
			ID:          "dev1",
			Directories: []DeviceDirectory{{ID: "dir-valid", Path: "/tmp/repo"}},
		}},
	}
	snap.Normalize()
	if len(snap.Boards[0].MountedDirectories) != 1 || snap.Boards[0].MountedDirectories[0].DirectoryID != "dir-valid" {
		t.Fatalf("expected only dir-valid mount remaining, got %+v", snap.Boards[0].MountedDirectories)
	}
}
