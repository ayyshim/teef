package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// Import gives custom personas/skills fresh IDs; every reference to them must follow.
func TestImportRemapsCustomPersonaAndSkillRefs(t *testing.T) {
	f := newIsoFixture(t)
	bundle := map[string]any{
		"board": domain.Board{
			Name:  "Imported",
			Nodes: []domain.CanvasNode{{ID: "pod-1", Type: "agent", Title: "pod", PersonaID: "p-old", EquippedSkillIDs: []string{"s-old"}}},
		},
		"skills":   []domain.Skill{{ID: "s-old", Name: "Custom skill"}},
		"personas": []domain.PersonaProfile{{ID: "p-old", Name: "Custom persona", RecommendedSkillIDs: []string{"s-old"}}},
		"teams": []domain.AgentTeam{{ID: "t-old", Name: "Team", Members: []domain.TeamMember{
			{ID: "m1", Name: "M", PersonaID: "p-old", SkillIDs: []string{"s-old"}},
		}}},
	}
	rr := doReq(f.h, http.MethodPost, "/api/workspaces/import", bundle)
	if rr.Code != http.StatusCreated {
		t.Fatalf("import: %d %s", rr.Code, rr.Body.String())
	}
	var res struct {
		Board domain.Board `json:"board"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	wsID := res.Board.ID

	snap, err := f.st.SnapshotForWorkspace(wsID)
	if err != nil {
		t.Fatalf("scoped snapshot: %v", err)
	}
	var personaID, skillID string
	var recommended []string
	for _, p := range snap.Personas {
		if p.WorkspaceID == wsID {
			personaID, recommended = p.ID, p.RecommendedSkillIDs
		}
	}
	for _, sk := range snap.Skills {
		if sk.WorkspaceID == wsID {
			skillID = sk.ID
		}
	}
	if personaID == "" || skillID == "" || personaID == "p-old" || skillID == "s-old" {
		t.Fatalf("custom persona/skill not re-created with fresh IDs: persona=%q skill=%q", personaID, skillID)
	}
	if len(recommended) != 1 || recommended[0] != skillID {
		t.Fatalf("persona recommended skills not remapped: %v", recommended)
	}
	if len(snap.Teams) != 1 || len(snap.Teams[0].Members) != 1 {
		t.Fatalf("imported team missing: %+v", snap.Teams)
	}
	m := snap.Teams[0].Members[0]
	if m.PersonaID != personaID || len(m.SkillIDs) != 1 || m.SkillIDs[0] != skillID {
		t.Fatalf("team member refs not remapped: persona=%q skills=%v", m.PersonaID, m.SkillIDs)
	}
	board, _ := f.st.GetBoard(wsID)
	pod := board.Nodes[0]
	if pod.PersonaID != personaID || len(pod.EquippedSkillIDs) != 1 || pod.EquippedSkillIDs[0] != skillID {
		t.Fatalf("pod refs not remapped: persona=%q skills=%v", pod.PersonaID, pod.EquippedSkillIDs)
	}
}
