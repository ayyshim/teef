package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
)

type DiscordNotice struct {
	EventKind     string // goal | gate | steer | disband | archive | device | test
	InstanceTitle string
	Workspace     string
	Actor         string
	Title         string
	Description   string
}

func discordEventAllowed(cfg domain.DiscordConfig, kind string) bool {
	if !cfg.Enabled || strings.TrimSpace(cfg.WebhookURL) == "" {
		return false
	}
	switch kind {
	case "test":
		return true
	case "goal", "archive":
		return cfg.NotifyGoals
	case "gate":
		return cfg.NotifyGates
	case "steer":
		return cfg.NotifySteer
	case "disband":
		return cfg.NotifyDisband
	case "device":
		return cfg.NotifyDevice
	default:
		return true
	}
}

func colorForEvent(kind string) int {
	switch kind {
	case "goal":
		return 0xE05A47 // Coral
	case "gate":
		return 0xD97706 // Amber
	case "steer":
		return 0xF97316 // Orange
	case "disband":
		return 0xEF4444 // Crimson
	case "archive", "test":
		return 0x16A34A // Emerald
	case "device":
		return 0x2563EB // Cobalt
	default:
		return 0x64748B
	}
}

func PostDiscord(ctx context.Context, client *http.Client, cfg domain.DiscordConfig, n DiscordNotice) error {
	if !discordEventAllowed(cfg, n.EventKind) {
		return nil
	}
	if client == nil {
		client = defaultHTTPClient
	}
	titlePrefix := n.InstanceTitle
	if titlePrefix == "" {
		titlePrefix = "Teef"
	}

	fields := make([]map[string]any, 0, 3)
	if n.Workspace != "" {
		fields = append(fields, map[string]any{"name": "Workspace", "value": n.Workspace, "inline": true})
	}
	if n.Actor != "" {
		fields = append(fields, map[string]any{"name": "Actor", "value": n.Actor, "inline": true})
	}
	if n.EventKind != "" {
		fields = append(fields, map[string]any{"name": "Event", "value": strings.ToUpper(n.EventKind), "inline": true})
	}

	body, _ := json.Marshal(map[string]any{
		"username": titlePrefix + " Orchestrator",
		"embeds": []map[string]any{{
			"title":       n.Title,
			"description": n.Description,
			"color":       colorForEvent(n.EventKind),
			"fields":      fields,
			"timestamp":   time.Now().UTC().Format(time.RFC3339),
			"footer":      map[string]string{"text": titlePrefix + " Spatial Hub"},
		}},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(cfg.WebhookURL), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("invalid discord webhook URL: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return doCheckOK(client, req, "discord")
}

// PostDiscordAsync dispatches an orchestrator update/notice without blocking request handling.
func PostDiscordAsync(cfg domain.DiscordConfig, n DiscordNotice) {
	if !discordEventAllowed(cfg, n.EventKind) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := PostDiscord(ctx, nil, cfg, n); err != nil {
			log.Printf("[discord] webhook notice failed: %v", err)
		}
	}()
}
