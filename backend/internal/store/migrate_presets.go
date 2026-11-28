package store

import "github.com/ayyshim/teef/backend/internal/domain"

// PresetVersion is the current version of the built-in preset set. When a release adds presets,
// bump it and add a step to backfillPresets.
const PresetVersion = 1

// backfillPresets adds the presets introduced after version `from` that are missing from snap. It
// matches by ID in any scope, and never edits or deletes an entry. Persisting PresetVersion is what
// keeps presets the Operator deleted from coming back. It returns how many entries it added.
func backfillPresets(snap *domain.WorkspaceSnapshot, from int) int {
	added := 0
	if from < 1 {
		skills := make(map[string]bool, len(snap.Skills))
		for _, sk := range snap.Skills {
			skills[sk.ID] = true
		}
		for _, sk := range ContentSkills() {
			if !skills[sk.ID] {
				snap.Skills = append(snap.Skills, sk)
				added++
			}
		}
		personas := make(map[string]bool, len(snap.Personas))
		for _, p := range snap.Personas {
			personas[p.ID] = true
		}
		for _, p := range ContentPersonas() {
			if !personas[p.ID] {
				snap.Personas = append(snap.Personas, p)
				added++
			}
		}
	}
	return added
}
