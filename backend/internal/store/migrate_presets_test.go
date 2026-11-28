package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func isContentID(id string) bool {
	for _, p := range ContentPersonas() {
		if p.ID == id {
			return true
		}
	}
	for _, s := range ContentSkills() {
		if s.ID == id {
			return true
		}
	}
	return false
}

// legacySnapshot is the library as shipped before the content presets existed.
func legacySnapshot() domain.WorkspaceSnapshot {
	var snap domain.WorkspaceSnapshot
	for _, p := range DefaultPersonas() {
		if !isContentID(p.ID) {
			snap.Personas = append(snap.Personas, p)
		}
	}
	for _, s := range DefaultSkills() {
		if !isContentID(s.ID) {
			snap.Skills = append(snap.Skills, s)
		}
	}
	return snap
}

func TestBackfillAddsContentPresetsOnce(t *testing.T) {
	snap := legacySnapshot()
	if got := backfillPresets(&snap, 0); got != 18 {
		t.Fatalf("first backfill added %d, want 18", got)
	}
	if len(snap.Personas) != len(DefaultPersonas()) || len(snap.Skills) != len(DefaultSkills()) {
		t.Fatalf("library sizes %d/%d, want %d/%d", len(snap.Personas), len(snap.Skills), len(DefaultPersonas()), len(DefaultSkills()))
	}
	if got := backfillPresets(&snap, 0); got != 0 {
		t.Fatalf("second backfill added %d, want 0", got)
	}
	if got := backfillPresets(&snap, PresetVersion); got != 0 {
		t.Fatalf("backfill at current version added %d, want 0", got)
	}
}

func TestBackfillKeepsEditsAndCustomEntries(t *testing.T) {
	snap := legacySnapshot()
	edited := ContentPersonas()[0]
	edited.Tone = "edited tone"
	edited.IsPreset = false
	custom := domain.PersonaProfile{ID: "persona-custom", WorkspaceID: "board-x", Name: "Ad Script Writer", Domain: "General"}
	snap.Personas = append(snap.Personas, edited, custom)

	if got := backfillPresets(&snap, 0); got != 17 {
		t.Fatalf("backfill added %d, want 17", got)
	}
	count := 0
	for _, p := range snap.Personas {
		switch p.ID {
		case "persona-ad-script-writer":
			count++
			if p.Tone != "edited tone" || p.IsPreset {
				t.Fatalf("edited persona was overwritten: %+v", p)
			}
		case "persona-custom":
			if p.WorkspaceID != "board-x" || p.Name != "Ad Script Writer" {
				t.Fatalf("custom persona changed: %+v", p)
			}
		}
	}
	if count != 1 {
		t.Fatalf("persona-ad-script-writer appears %d times, want 1", count)
	}
}

func readState(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// writeLegacyState rewrites the state file as an older hub would have: no content presets and no
// presetVersion.
func writeLegacyState(t *testing.T, path string) {
	t.Helper()
	m := readState(t, path)
	delete(m, "presetVersion")
	snap := m["snapshot"].(map[string]any)
	for _, key := range []string{"personas", "skills"} {
		var kept []any
		for _, e := range snap[key].([]any) {
			if !isContentID(e.(map[string]any)["id"].(string)) {
				kept = append(kept, e)
			}
		}
		snap[key] = kept
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func hasPersona(snap domain.WorkspaceSnapshot, id string) bool {
	for _, p := range snap.Personas {
		if p.ID == id {
			return true
		}
	}
	return false
}

func TestStoreNewPersistsPresetVersion(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := New(ctx, NewFilePersistence(path), false)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	writeLegacyState(t, path)
	if _, ok := readState(t, path)["presetVersion"]; ok {
		t.Fatal("legacy file still has presetVersion")
	}

	st, err = New(ctx, NewFilePersistence(path), false)
	if err != nil {
		t.Fatal(err)
	}
	if !hasPersona(st.Snapshot(), "persona-seo-specialist") {
		t.Fatal("legacy hub did not get persona-seo-specialist")
	}
	if v, _ := readState(t, path)["presetVersion"].(float64); int(v) != PresetVersion {
		t.Fatalf("persisted presetVersion = %v, want %d", v, PresetVersion)
	}
	if !strings.Contains(string(mustRead(t, path)), "persona-seo-specialist") {
		t.Fatal("file does not contain the backfilled presets")
	}

	err = st.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		kept := snap.Personas[:0]
		for _, p := range snap.Personas {
			if p.ID != "persona-seo-specialist" {
				kept = append(kept, p)
			}
		}
		snap.Personas = kept
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	st.Close()

	st, err = New(ctx, NewFilePersistence(path), false)
	if err != nil {
		t.Fatal(err)
	}
	if hasPersona(st.Snapshot(), "persona-seo-specialist") {
		t.Fatal("deleted preset came back after restart")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestFreshSeedHasCurrentPresetVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := New(context.Background(), NewFilePersistence(path), false)
	if err != nil {
		t.Fatal(err)
	}
	check := func(label string) {
		t.Helper()
		if v, _ := readState(t, path)["presetVersion"].(float64); int(v) != PresetVersion {
			t.Fatalf("%s: presetVersion = %v, want %d", label, v, PresetVersion)
		}
		snap := st.Snapshot()
		if len(snap.Personas) != 28 || len(snap.Skills) != 38 {
			t.Fatalf("%s: %d personas and %d skills, want 28 and 38", label, len(snap.Personas), len(snap.Skills))
		}
	}
	check("fresh")
	st.ResetPresets(false)
	check("reset")
}
