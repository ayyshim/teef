package orchestrator

import "github.com/ayyshim/teef/backend/internal/domain"

// tokenInWords reports whether a persona name/archetype token appears in the command. Tokens of 3
// characters or fewer ("ad", "go", "qa") must equal a word; longer tokens match a word start, so
// "engineer" matches "engineers" but "search" does not match inside "research".
func tokenInWords(tok string, words []string) bool {
	for _, w := range words {
		if w == tok || (len(tok) > 3 && len(w) > len(tok) && w[:len(tok)] == tok) {
			return true
		}
	}
	return false
}

// personaSkillIDs returns the persona's recommended skills that exist and are enabled, in persona
// order. It returns nil when there are none, so callers fall back to trigger matching.
func personaSkillIDs(p *domain.PersonaProfile, skills []domain.Skill) []string {
	if p == nil {
		return nil
	}
	enabled := make(map[string]bool, len(skills))
	for _, s := range skills {
		if s.Enabled {
			enabled[s.ID] = true
		}
	}
	var ids []string
	for _, id := range p.RecommendedSkillIDs {
		if enabled[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// personaRuntimeDefaults fills the CLI, model and effort the command or AI plan left empty, from the
// persona's defaults and then from today's fallbacks. Explicit values always win. The persona's
// model applies only when the final CLI is the persona's own CLI.
func personaRuntimeDefaults(p *domain.PersonaProfile, cli, model, effort string, devices []domain.ClientDevice) (string, string, string) {
	if cli == "" {
		if p != nil && p.DefaultCliRuntime != "" && cliAvailable(p.DefaultCliRuntime, devices) {
			cli = p.DefaultCliRuntime
		} else {
			cli = defaultOnlineCLI(devices)
		}
	}
	if model == "" && p != nil && p.DefaultModel != "" && cli == p.DefaultCliRuntime {
		model = p.DefaultModel
	}
	if effort == "" {
		if p != nil && p.DefaultEffort != "" {
			effort = p.DefaultEffort
		} else {
			effort = "high"
		}
	}
	return cli, model, effort
}

// cliAvailable is true when no device is online (nothing to check against) or an online device
// lists the CLI.
func cliAvailable(cli string, devices []domain.ClientDevice) bool {
	anyOnline := false
	for _, d := range devices {
		if d.Status == "offline" {
			continue
		}
		anyOnline = true
		for _, c := range d.InstalledClis {
			if c == cli {
				return true
			}
		}
	}
	return !anyOnline
}

// defaultOnlineCLI is the first CLI of the first online device, or "Claude Code".
func defaultOnlineCLI(devices []domain.ClientDevice) string {
	for _, d := range devices {
		if d.Status != "offline" && len(d.InstalledClis) > 0 {
			return d.InstalledClis[0]
		}
	}
	return "Claude Code"
}
