package store

import (
	"strings"
	"testing"
)

func TestContentPresetsValid(t *testing.T) {
	personas, skills := ContentPersonas(), ContentSkills()
	if len(personas) != 7 || len(skills) != 11 {
		t.Fatalf("want 7 personas and 11 skills, got %d and %d", len(personas), len(skills))
	}
	allSkills := map[string]bool{}
	for _, sk := range DefaultSkills() {
		if allSkills[sk.ID] {
			t.Fatalf("duplicate skill ID %q", sk.ID)
		}
		allSkills[sk.ID] = true
	}
	allPersonas := map[string]bool{}
	for _, p := range DefaultPersonas() {
		if allPersonas[p.ID] {
			t.Fatalf("duplicate persona ID %q", p.ID)
		}
		allPersonas[p.ID] = true
	}
	used := map[string]bool{}
	for _, p := range personas {
		if p.Domain != "Content & Marketing" || !p.IsPreset {
			t.Errorf("persona %q: bad domain or preset flag", p.ID)
		}
		if p.DefaultCliRuntime != "Claude Code" {
			t.Errorf("persona %q: cli %q", p.ID, p.DefaultCliRuntime)
		}
		if p.DefaultModel != "sonnet" && p.DefaultModel != "opus" {
			t.Errorf("persona %q: model %q", p.ID, p.DefaultModel)
		}
		switch p.DefaultEffort {
		case "low", "medium", "high", "max":
		default:
			t.Errorf("persona %q: effort %q", p.ID, p.DefaultEffort)
		}
		for _, sid := range p.RecommendedSkillIDs {
			if !allSkills[sid] {
				t.Errorf("persona %q references unknown skill %q", p.ID, sid)
			}
			used[sid] = true
		}
	}
	for _, sk := range skills {
		if sk.Category != "Content & Marketing" || !sk.Enabled || !sk.IsPreset {
			t.Errorf("skill %q: bad category, enabled or preset flag", sk.ID)
		}
		if !used[sk.ID] {
			t.Errorf("skill %q is not used by any content persona", sk.ID)
		}
		if len(sk.ChecklistSteps) != 4 {
			t.Errorf("skill %q: want 4 steps, got %d", sk.ID, len(sk.ChecklistSteps))
		}
		if len(sk.Triggers) == 0 {
			t.Errorf("skill %q: no triggers", sk.ID)
		}
		for _, tr := range sk.Triggers {
			if tr != strings.ToLower(tr) {
				t.Errorf("skill %q: trigger %q is not lowercase", sk.ID, tr)
			}
		}
	}
}

const extraTriggerPhrases = `typescript javascript react hooks webhook retry postgres schema migration metadata
article iii standing online editor focus outline draft the appellee brief
add team member named maya as research assistant using claude code at high effort
ui carousel component css positioning go style guide parser grammar data pipeline
ci/cd release notes changelog api docs`

func TestContentTriggersStayInDomain(t *testing.T) {
	var sb strings.Builder
	add := func(parts ...string) {
		for _, p := range parts {
			sb.WriteString(strings.ToLower(p))
			sb.WriteByte('\n')
		}
	}
	for _, sk := range DefaultSkills() {
		if sk.Category == "Content & Marketing" {
			continue
		}
		add(sk.Name, sk.Description)
		add(sk.Triggers...)
		add(sk.ChecklistSteps...)
	}
	for _, p := range DefaultPersonas() {
		if p.Domain == "Content & Marketing" {
			continue
		}
		add(p.Name, p.Archetype, p.Instructions)
	}
	for _, tm := range DefaultTeams() {
		add(tm.Mission)
		add(tm.Guardrails...)
	}
	add(extraTriggerPhrases)
	corpus := sb.String()
	for _, sk := range ContentSkills() {
		for _, tr := range sk.Triggers {
			if strings.Contains(corpus, tr) {
				t.Errorf("skill %q: trigger %q appears in non-content text", sk.ID, tr)
			}
		}
	}
}
