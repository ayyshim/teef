package domain

import (
	"regexp"
	"testing"
)

var reShortID = regexp.MustCompile(`^[0-9a-z]{4}$`)

func TestQADeriveShortIDDeterministicAndCollisionFree(t *testing.T) {
	a := DeriveShortID("goal:g-1", nil)
	if a != DeriveShortID("goal:g-1", nil) {
		t.Fatalf("DeriveShortID not deterministic")
	}
	if !reShortID.MatchString(a) {
		t.Fatalf("short ID %q is not 4 lowercase base36 chars", a)
	}
	if DeriveShortID("  goal:g-1  ", nil) != a {
		t.Fatalf("surrounding whitespace changed the short ID")
	}

	// A taken candidate forces a different, still-valid, recorded ID.
	used := map[string]bool{a: true}
	b := DeriveShortID("goal:g-1", used)
	if b == a || !reShortID.MatchString(b) || !used[b] {
		t.Fatalf("collision not avoided: first=%q second=%q used=%v", a, b, used)
	}

	// Many entities in one workspace never collide.
	used = map[string]bool{}
	for i := 0; i < 2000; i++ {
		before := len(used)
		DeriveShortID("agent:"+string(rune('a'+i%26))+string(rune(i)), used)
		if len(used) != before+1 {
			t.Fatalf("duplicate short ID produced at i=%d", i)
		}
	}

	if got := DeriveShortID("", nil); !reShortID.MatchString(got) {
		t.Fatalf("empty seed produced invalid ID %q", got)
	}
}

func legacyBoard() Board {
	return Board{
		ID: "ws-legacy",
		Nodes: []CanvasNode{
			{ID: "g1", Type: "goal", Plan: &GoalPlan{Tasks: []PlannedTask{{ID: "pt1"}, {ID: "pt2"}}}},
			{ID: "t1", Type: "agent"},
			{ID: "o1", Type: "diff"},
			{ID: "s1", Type: "sticky"},
			{ID: "m1", Type: "memory", Entries: []MemoryEntry{{ID: "e1"}, {ID: "e2"}}},
			{ID: "an1", Type: "attachment", AttachmentID: "att1"},
			{ID: "f1", Type: "frame"},
		},
		Attachments:  []Attachment{{ID: "att1"}},
		InboxItems:   []InboxItem{{ID: "i1"}, {ID: "i2"}},
		ChatMessages: []ChatMessage{{ID: "c1"}, {ID: "c2"}},
		ArchivedGoals: []ArchivedGoal{{
			ID:          "ar1",
			Goal:        CanvasNode{ID: "g-old", Type: "goal"},
			Tasks:       []CanvasNode{{ID: "t-old", Type: "agent"}},
			Outputs:     []CanvasNode{{ID: "o-old", Type: "diff"}},
			Messages:    []ChatMessage{{ID: "c-old"}},
			Attachments: []Attachment{{ID: "att-old"}},
		}},
	}
}

// collectShortIDs returns label -> shortId for every entity that should carry one.
func collectShortIDs(b Board) map[string]string {
	out := map[string]string{"workspace": b.ShortID}
	for _, n := range b.Nodes {
		if n.Type == "frame" {
			continue
		}
		out["node:"+n.ID] = n.ShortID
		for _, e := range n.Entries {
			out["entry:"+e.ID] = e.ShortID
		}
		if n.Plan != nil {
			for _, pt := range n.Plan.Tasks {
				out["plan:"+pt.ID] = pt.ShortID
			}
		}
	}
	for _, a := range b.Attachments {
		out["att:"+a.ID] = a.ShortID
	}
	for _, i := range b.InboxItems {
		out["inbox:"+i.ID] = i.ShortID
	}
	for _, m := range b.ChatMessages {
		out["msg:"+m.ID] = m.ShortID
	}
	for _, ag := range b.ArchivedGoals {
		out["argoal:"+ag.Goal.ID] = ag.Goal.ShortID
		for _, n := range ag.Tasks {
			out["artask:"+n.ID] = n.ShortID
		}
		for _, n := range ag.Outputs {
			out["arout:"+n.ID] = n.ShortID
		}
		for _, m := range ag.Messages {
			out["armsg:"+m.ID] = m.ShortID
		}
		for _, a := range ag.Attachments {
			out["aratt:"+a.ID] = a.ShortID
		}
	}
	return out
}

func TestQABackfillCoversEveryEntityKindAndIsUnique(t *testing.T) {
	b := legacyBoard()
	if n := b.BackfillShortIDs(); n == 0 {
		t.Fatalf("expected backfill to update entities")
	}
	ids := collectShortIDs(b)
	owner := map[string]string{}
	for label, sid := range ids {
		if !reShortID.MatchString(sid) {
			t.Errorf("%s has invalid short ID %q", label, sid)
			continue
		}
		// The attachment node intentionally shares its attachment's ID.
		if prev, dup := owner[sid]; dup && !(isPair(prev, label, "node:an1", "att:att1")) {
			t.Errorf("short ID %q shared by %s and %s", sid, prev, label)
		}
		owner[sid] = label
	}
	if ids["node:an1"] != ids["att:att1"] {
		t.Errorf("attachment node %q and attachment %q differ", ids["node:an1"], ids["att:att1"])
	}
	if b.Nodes[6].ShortID != "" {
		t.Errorf("frame should not receive a short ID, got %q", b.Nodes[6].ShortID)
	}
	if b.Attachments[0].WorkspaceID != "ws-legacy" || b.ArchivedGoals[0].Attachments[0].WorkspaceID != "ws-legacy" {
		t.Errorf("legacy attachments not stamped with workspace ID")
	}

	// Idempotent: a second pass changes nothing.
	if n := b.BackfillShortIDs(); n != 0 {
		t.Fatalf("second backfill updated %d entities, want 0", n)
	}
	again := collectShortIDs(b)
	for k, v := range ids {
		if again[k] != v {
			t.Fatalf("%s drifted %q -> %q", k, v, again[k])
		}
	}
}

func isPair(a, b, x, y string) bool { return (a == x && b == y) || (a == y && b == x) }

func TestQABackfillPreservesExistingAndAvoidsThem(t *testing.T) {
	// Pre-claim the exact ID the task would derive, on a different entity.
	want := DeriveShortID("agent:t1", map[string]bool{})
	b := Board{
		ID:         "ws-1",
		Nodes:      []CanvasNode{{ID: "s1", Type: "sticky", ShortID: want}, {ID: "t1", Type: "agent"}},
		InboxItems: []InboxItem{{ID: "i1", ShortID: "ZZ99"}},
	}
	b.BackfillShortIDs()
	if b.Nodes[0].ShortID != want {
		t.Fatalf("existing short ID changed: %q", b.Nodes[0].ShortID)
	}
	if b.Nodes[1].ShortID == want {
		t.Fatalf("new short ID collides with existing %q", want)
	}
	if b.InboxItems[0].ShortID != "ZZ99" {
		t.Fatalf("existing approval short ID changed: %q", b.InboxItems[0].ShortID)
	}
}

func TestQABackfillIndependentOfEntityOrder(t *testing.T) {
	// The same board loaded in another order yields the same IDs when nothing collides.
	b1 := Board{ID: "w", Nodes: []CanvasNode{{ID: "x", Type: "goal"}, {ID: "y", Type: "agent"}}}
	b2 := Board{ID: "w", Nodes: []CanvasNode{{ID: "y", Type: "agent"}, {ID: "x", Type: "goal"}}}
	b1.BackfillShortIDs()
	b2.BackfillShortIDs()
	if b1.Nodes[0].ShortID != b2.Nodes[1].ShortID || b1.Nodes[1].ShortID != b2.Nodes[0].ShortID {
		t.Fatalf("short IDs depend on order: %+v vs %+v", b1.Nodes, b2.Nodes)
	}
}

func TestQASnapshotBackfillTeamsPersonasSkills(t *testing.T) {
	s := WorkspaceSnapshot{
		Boards:   []Board{{ID: "w1"}, {ID: "w2"}},
		Teams:    []AgentTeam{{ID: "team-1"}, {ID: "team-2", ShortID: "keep"}},
		Personas: []PersonaProfile{{ID: "p1"}},
		Skills:   []Skill{{ID: "sk1"}},
	}
	s.BackfillShortIDs()
	if s.Boards[0].ShortID == "" || s.Boards[1].ShortID == "" {
		t.Fatalf("workspaces missing short IDs: %+v", s.Boards)
	}
	if s.Teams[0].ShortID == "" || s.Teams[1].ShortID != "keep" {
		t.Fatalf("teams backfill wrong: %q %q", s.Teams[0].ShortID, s.Teams[1].ShortID)
	}
	if s.Personas[0].ShortID == "" || s.Skills[0].ShortID == "" {
		t.Fatalf("persona/skill missing short ID")
	}
	if n := s.BackfillShortIDs(); n != 0 {
		t.Fatalf("snapshot backfill not idempotent: %d", n)
	}
}
