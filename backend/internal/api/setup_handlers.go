package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ayyshim/teef/backend/internal/auth"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/notify"
	"github.com/ayyshim/teef/backend/internal/orchestrator"
)

type setupPayload struct {
	InstanceTitle string                     `json:"instanceTitle"`
	PublicURL     string                     `json:"publicUrl"`
	AdminEmail    string                     `json:"adminEmail"`
	AdminName     string                     `json:"adminName"`
	Email         domain.EmailConfig         `json:"email"`
	Discord       domain.DiscordConfig       `json:"discord"`
	Orchestrator  *domain.OrchestratorConfig `json:"orchestrator,omitempty"`
	// AllowedEmailDomains: nil keeps the current list, an array replaces it, [] clears it.
	AllowedEmailDomains *[]string `json:"allowedEmailDomains,omitempty"`
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, _ *http.Request) {
	st := s.store.GetSettings()
	pub := st.PublicURL
	if pub == "" {
		pub = s.cfg.PublicURL
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"initialized":   st.Initialized,
		"instanceTitle": st.InstanceTitle,
		"publicUrl":     pub,
	})
}

func (s *Server) handleCompleteSetup(w http.ResponseWriter, r *http.Request) {
	if s.store.GetSettings().Initialized {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "hub setup is already completed"})
		return
	}
	var body setupPayload
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid setup payload"})
		return
	}
	email := strings.TrimSpace(body.AdminEmail)
	if !strings.Contains(email, "@") || len(email) < 5 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "valid operator admin email is required"})
		return
	}
	title := strings.TrimSpace(body.InstanceTitle)
	if title == "" {
		title = "Teef"
	}
	pub := strings.TrimSpace(body.PublicURL)
	if pub == "" {
		pub = s.cfg.PublicURL
	}
	if body.Email.Provider == "" {
		body.Email.Provider = "none"
	}

	settings := domain.HubSettings{
		Initialized:   true,
		InstanceTitle: title,
		PublicURL:     strings.TrimRight(pub, "/"),
		AdminEmail:    email,
		Email:         body.Email,
		Discord:       body.Discord,
	}
	saved, user, rawSess, err := s.store.CompleteInitialSetup(settings, strings.TrimSpace(body.AdminName))
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	s.setSessionCookie(w, r, rawSess)

	notify.PostDiscordAsync(saved.Discord, notify.DiscordNotice{
		EventKind:     "test",
		InstanceTitle: saved.InstanceTitle,
		Actor:         user.DisplayName,
		Title:         saved.InstanceTitle + " Hub initialized",
		Description:   fmt.Sprintf("Orchestrator Discord notices are active for %s (%s).", saved.InstanceTitle, saved.PublicURL),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"initialized": true,
		"settings":    saved.MaskedCopy(),
		"user":        user,
	})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.GetSettings().MaskedCopy())
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body setupPayload
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid settings payload"})
		return
	}
	var allowedDomains []string
	if body.AllowedEmailDomains != nil {
		var err error
		allowedDomains, err = auth.NormalizeEmailDomains(*body.AllowedEmailDomains)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	}
	updated := s.store.UpdateSettings(func(cur *domain.HubSettings) {
		if t := strings.TrimSpace(body.InstanceTitle); t != "" {
			cur.InstanceTitle = t
		}
		if u := strings.TrimSpace(body.PublicURL); u != "" {
			cur.PublicURL = strings.TrimRight(u, "/")
		}
		if e := strings.TrimSpace(body.AdminEmail); e != "" {
			cur.AdminEmail = strings.ToLower(e)
		}
		if body.AllowedEmailDomains != nil {
			cur.AllowedEmailDomains = allowedDomains
		}
		if body.Email.Provider != "" {
			cur.Email.Provider = body.Email.Provider
		}
		cur.Email.FromEmail = body.Email.FromEmail
		cur.Email.FromName = body.Email.FromName
		cur.Email.SMTPHost = body.Email.SMTPHost
		cur.Email.SMTPPort = body.Email.SMTPPort
		cur.Email.SMTPUser = body.Email.SMTPUser
		if body.Email.SMTPPass != "" {
			cur.Email.SMTPPass = body.Email.SMTPPass
		}
		cur.Email.SESRegion = body.Email.SESRegion
		cur.Email.SESAccessKey = body.Email.SESAccessKey
		if body.Email.SESSecretKey != "" {
			cur.Email.SESSecretKey = body.Email.SESSecretKey
		}
		if body.Email.APIKey != "" {
			cur.Email.APIKey = body.Email.APIKey
		}

		cur.Discord.Enabled = body.Discord.Enabled
		if strings.TrimSpace(body.Discord.WebhookURL) != "" {
			cur.Discord.WebhookURL = strings.TrimSpace(body.Discord.WebhookURL)
		}
		cur.Discord.ChannelLabel = body.Discord.ChannelLabel
		cur.Discord.NotifyGoals = body.Discord.NotifyGoals
		cur.Discord.NotifyGates = body.Discord.NotifyGates
		cur.Discord.NotifySteer = body.Discord.NotifySteer
		cur.Discord.NotifyDisband = body.Discord.NotifyDisband
		cur.Discord.NotifyDevice = body.Discord.NotifyDevice

		if body.Orchestrator != nil {
			o := body.Orchestrator
			if p := strings.TrimSpace(o.Provider); p != "" {
				cur.Orchestrator.Provider = p
			}
			model := strings.TrimSpace(o.Model)
			// Guard against browser password-manager autofill injecting an email address into Model Override
			if strings.Contains(model, "@") && !strings.Contains(model, "/") {
				model = ""
			}
			cur.Orchestrator.Model = model
			cur.Orchestrator.BaseURL = strings.TrimSpace(o.BaseURL)
			if cli := strings.TrimSpace(o.CliRuntime); cli != "" {
				cur.Orchestrator.CliRuntime = cli
			}
			cur.Orchestrator.EffortLevel = strings.TrimSpace(o.EffortLevel)
			cur.Orchestrator.CustomSystemPrompt = strings.TrimSpace(o.CustomSystemPrompt)
			if o.ClearAPIKey {
				cur.Orchestrator.APIKey = ""
			} else if strings.TrimSpace(o.APIKey) != "" {
				cur.Orchestrator.APIKey = strings.TrimSpace(o.APIKey)
			}
			cur.Orchestrator.ClearAPIKey = false
		}
	})
	writeJSON(w, http.StatusOK, updated.MaskedCopy())
}

func (s *Server) handleTestOrchestrator(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Orchestrator *domain.OrchestratorConfig `json:"orchestrator"`
	}
	_ = decodeJSON(r, &body)
	cur := s.store.GetSettings().Orchestrator
	cfg := cur
	if body.Orchestrator != nil {
		cfg = *body.Orchestrator
		if cfg.ClearAPIKey {
			cfg.APIKey = ""
		} else if strings.TrimSpace(cfg.APIKey) == "" {
			cfg.APIKey = cur.APIKey
		}
		if strings.Contains(cfg.Model, "@") && !strings.Contains(cfg.Model, "/") {
			cfg.Model = ""
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	reply, meta, err := orchestrator.TestBrain(ctx, cfg, s.buildDeviceOrchestratorAsker(s.store.Snapshot().Devices))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"backend": meta.Backend,
		"reply":   reply,
	})
}

func (s *Server) handleTestEmail(w http.ResponseWriter, r *http.Request) {
	if s.store.GetSettings().Initialized && s.cfg.AuthRequired {
		if _, _, err := s.store.GetSession(s.currentSessionToken(r)); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "authentication required"})
			return
		}
	}
	var body struct {
		To            string             `json:"to"`
		InstanceTitle string             `json:"instanceTitle"`
		Email         domain.EmailConfig `json:"email"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body"})
		return
	}
	cur := s.store.GetSettings()
	cfg := mergeEmailSecrets(body.Email, cur.Email)
	title := strings.TrimSpace(body.InstanceTitle)
	if title == "" {
		title = cur.InstanceTitle
	}
	to := strings.TrimSpace(body.To)
	if to == "" {
		to = cur.AdminEmail
	}
	if !strings.Contains(to, "@") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "recipient email required"})
		return
	}
	err := notify.SendEmail(
		r.Context(), nil, cfg, title, to,
		fmt.Sprintf("%s — Test Email Delivery", title),
		fmt.Sprintf("Your %s Hub email delivery (%s) is configured and working.", title, cfg.Provider),
	)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "provider": cfg.Provider})
}

func (s *Server) handleTestDiscord(w http.ResponseWriter, r *http.Request) {
	if s.store.GetSettings().Initialized && s.cfg.AuthRequired {
		if _, _, err := s.store.GetSession(s.currentSessionToken(r)); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "authentication required"})
			return
		}
	}
	var body struct {
		InstanceTitle string               `json:"instanceTitle"`
		Discord       domain.DiscordConfig `json:"discord"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body"})
		return
	}
	cur := s.store.GetSettings()
	cfg := body.Discord
	cfg.Enabled = true
	if strings.TrimSpace(cfg.WebhookURL) == "" {
		cfg.WebhookURL = cur.Discord.WebhookURL
	}
	if strings.TrimSpace(cfg.WebhookURL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Discord webhook URL is required"})
		return
	}
	title := strings.TrimSpace(body.InstanceTitle)
	if title == "" {
		title = cur.InstanceTitle
	}
	err := notify.PostDiscord(r.Context(), nil, cfg, notify.DiscordNotice{
		EventKind:     "test",
		InstanceTitle: title,
		Actor:         "Orchestrator",
		Title:         "Test Notice from " + title,
		Description:   "Discord webhook connected. Goal launches, Needs You gates, steering directives, and disbands will post here.",
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func mergeEmailSecrets(incoming, saved domain.EmailConfig) domain.EmailConfig {
	if incoming.Provider == "" {
		return saved
	}
	if incoming.SMTPPass == "" {
		incoming.SMTPPass = saved.SMTPPass
	}
	if incoming.SESSecretKey == "" {
		incoming.SESSecretKey = saved.SESSecretKey
	}
	if incoming.APIKey == "" {
		incoming.APIKey = saved.APIKey
	}
	return incoming
}
