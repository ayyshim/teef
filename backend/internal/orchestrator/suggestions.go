package orchestrator

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/ayyshim/teef/backend/internal/domain"
)

var (
	reNonAlnum     = regexp.MustCompile(`[^a-z0-9]+`)
	reAuditPersona = regexp.MustCompile(`(?i)audit|review|verify|critic|fact|cite|qa`)
)

func ComputeContextAwareSuggestions(
	board domain.Board,
	activeTeam *domain.AgentTeam,
	personas []domain.PersonaProfile,
	skills []domain.Skill,
	devices []domain.ClientDevice,
) domain.SuggestionsResponse {
	var goals, agents, diffs []domain.CanvasNode
	for _, n := range board.Nodes {
		switch n.Type {
		case "goal":
			goals = append(goals, n)
		case "agent":
			agents = append(agents, n)
		case "diff":
			diffs = append(diffs, n)
		}
	}
	var openInbox []domain.InboxItem
	for _, item := range board.InboxItems {
		if item.Status == "open" {
			openInbox = append(openInbox, item)
		}
	}

	var corpusParts []string
	corpusParts = append(corpusParts, board.Name, board.Subtitle)
	if activeTeam != nil {
		corpusParts = append(corpusParts, activeTeam.Name, activeTeam.Domain, activeTeam.Mission)
	}
	for _, g := range goals {
		corpusParts = append(corpusParts, g.Title, g.Prompt)
	}
	for _, a := range agents {
		corpusParts = append(corpusParts, a.Title, a.Summary)
	}
	for _, m := range board.MountedDirectories {
		for _, d := range devices {
			if d.ID != m.DeviceID {
				continue
			}
			for _, dir := range d.Directories {
				if dir.ID == m.DirectoryID {
					corpusParts = append(corpusParts, dir.RepoName, dir.Path, dir.Stack)
				}
			}
		}
	}
	corpus := strings.ToLower(strings.Join(corpusParts, " "))

	existingPersona := make(map[string]bool)
	memberCount := 0
	if activeTeam != nil {
		memberCount = len(activeTeam.Members)
		for _, m := range activeTeam.Members {
			if m.PersonaID != "" {
				existingPersona[m.PersonaID] = true
			}
		}
	}

	onlineCLIs := make(map[string]bool)
	firstOnlineCLI := "Claude Code"
	for _, d := range devices {
		if d.Status == "offline" {
			continue
		}
		for _, c := range d.InstalledClis {
			if !onlineCLIs[c] && firstOnlineCLI == "Claude Code" {
				firstOnlineCLI = c
			}
			onlineCLIs[c] = true
		}
	}

	skillByID := make(map[string]domain.Skill, len(skills))
	for _, s := range skills {
		skillByID[s.ID] = s
	}

	candidateNames := []string{"Nora", "Devon", "Sienna", "Rafael", "Tessa", "Liam", "Amara", "Julian"}
	type scored struct {
		score int
		item  domain.SuggestedAgentProfile
	}
	var list []scored

	if activeTeam == nil {
		personas = nil
	}
	for idx, p := range personas {
		if existingPersona[p.ID] {
			continue
		}
		score := 0
		var reasons []string
		if activeTeam != nil && p.Domain == activeTeam.Domain {
			score += 6
			reasons = append(reasons, fmt.Sprintf("Fits %s team", activeTeam.Domain))
		}
		for _, w := range reNonAlnum.Split(strings.ToLower(p.Name+" "+p.Archetype+" "+p.Instructions), -1) {
			if len(w) > 4 && strings.Contains(corpus, w) {
				score += 4
				reasons = append(reasons, fmt.Sprintf("Matches %q context", w))
				break
			}
		}
		for _, sid := range p.RecommendedSkillIDs {
			if sk, ok := skillByID[sid]; ok {
				for _, tr := range sk.Triggers {
					if strings.Contains(corpus, strings.ToLower(tr)) {
						score += 5
						reasons = append(reasons, "Brings "+sk.Name)
						break
					}
				}
			}
		}
		if len(openInbox) > 0 && reAuditPersona.MatchString(p.Name+" "+p.Archetype) {
			score += 3
			reasons = append(reasons, "Helps clear review bottlenecks")
		}

		name := candidateNames[(memberCount+idx)%len(candidateNames)]
		cli := firstOnlineCLI
		if p.DefaultEffort == "max" {
			if onlineCLIs["Claude Code"] {
				cli = "Claude Code"
			} else if onlineCLIs["Gemini CLI"] {
				cli = "Gemini CLI"
			}
		} else if onlineCLIs["Gemini CLI"] {
			cli = "Gemini CLI"
		}
		role := p.Archetype
		if role == "" {
			role = p.Name
		}
		reason := fmt.Sprintf("Library %s specialist", p.Domain)
		if len(reasons) > 0 {
			if len(reasons) > 2 {
				reasons = reasons[:2]
			}
			reason = strings.Join(reasons, " · ")
		}

		list = append(list, scored{
			score: score,
			item: domain.SuggestedAgentProfile{
				ID:          "sug-" + p.ID,
				Name:        name,
				Role:        role,
				PersonaID:   p.ID,
				PersonaName: p.Name,
				SkillIDs:    p.RecommendedSkillIDs,
				CliRuntime:  cli,
				EffortLevel: p.DefaultEffort,
				Reason:      reason,
				ChatCommand: fmt.Sprintf("Add team member named %s as %s using %s at %s effort", name, p.Name, cli, p.DefaultEffort),
			},
		})
	}

	sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
	agentSuggestions := make([]domain.SuggestedAgentProfile, 0, 3)
	for i := 0; i < len(list) && i < 3; i++ {
		agentSuggestions = append(agentSuggestions, list[i].item)
	}

	var actions []domain.ContextActionSuggestion
	if len(openInbox) > 0 {
		first := openInbox[0]
		actions = append(actions,
			domain.ContextActionSuggestion{
				ID:     "act-why-blocked",
				Label:  fmt.Sprintf("Why is %s waiting?", first.AgentName),
				Prompt: fmt.Sprintf("What is %s waiting on right now?", first.AgentName),
				Kind:   "inquiry",
			},
			domain.ContextActionSuggestion{
				ID:     "act-approve-all",
				Label:  fmt.Sprintf("Approve pending (%d)", len(openInbox)),
				Prompt: "Approve all pending drafts and clear open gates",
				Kind:   "unblock",
			},
		)
	}

	for _, a := range agents {
		if a.Status == "running" || a.Status == "revising" {
			if a.EffortLevel != "max" {
				actions = append(actions, domain.ContextActionSuggestion{
					ID:     "act-bump-effort",
					Label:  fmt.Sprintf("Bump %s → Max", a.Persona),
					Prompt: fmt.Sprintf("Set %s to max effort", a.Persona),
					Kind:   "steer",
				})
			}
			actions = append(actions, domain.ContextActionSuggestion{
				ID:     "act-disband-task",
				Label:  fmt.Sprintf("Disband %s's task", a.Persona),
				Prompt: fmt.Sprintf("Disband %s's task mid-flight", a.Persona),
				Kind:   "disband",
			})
			break
		}
	}

	if len(actions) < 4 {
		for _, d := range diffs {
			if d.ReviewStatus != "approved" {
				parts := strings.Split(d.FilePath, "/")
				actions = append(actions, domain.ContextActionSuggestion{
					ID:     "act-summarize-diff",
					Label:  fmt.Sprintf("Summarize %s?", parts[len(parts)-1]),
					Prompt: "Summarize the current outputs and review status?",
					Kind:   "inquiry",
				})
				break
			}
		}
	}

	if len(goals) > 0 {
		g := goals[0]
		if g.Status == "complete" {
			actions = append([]domain.ContextActionSuggestion{{
				ID: "act-close-goal", Label: "Close & archive goal", Prompt: "Close this goal and archive it cleanly", Kind: "close",
			}}, actions...)
		} else if len(actions) < 4 {
			actions = append(actions, domain.ContextActionSuggestion{
				ID: "act-disband-goal", Label: "Disband active goal", Prompt: fmt.Sprintf("Disband goal %q mid-flight", g.Title), Kind: "disband",
			})
		}
	} else if activeTeam != nil {
		hasOnlineDevice := false
		for _, d := range devices {
			if d.Status != "offline" {
				hasOnlineDevice = true
				break
			}
		}
		if hasOnlineDevice {
			actions = append(actions, domain.ContextActionSuggestion{
				ID: "act-new-goal", Label: "Launch new goal", Prompt: "Create a new goal for " + activeTeam.Name, Kind: "steer",
			})
		}
	}

	if len(actions) > 4 {
		actions = actions[:4]
	}

	return domain.SuggestionsResponse{
		AgentSuggestions:  agentSuggestions,
		ActionSuggestions: actions,
	}
}
