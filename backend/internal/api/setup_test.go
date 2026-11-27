package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func TestInitialHubSetupAndSettingsMasking(t *testing.T) {
	st, err := store.New(context.Background(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	hub := ws.NewHub()
	sched := scheduler.New(st, hub, false)
	srv := NewServer(Config{PublicURL: "http://localhost:8080", AuthRequired: true, SimMode: true}, st, hub, sched)
	h := srv.Handler()

	// Before setup -> initialized=false
	rr := doReq(h, http.MethodGet, "/api/setup/status", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("setup status failed: %d", rr.Code)
	}
	var status map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &status)
	if status["initialized"] != false {
		t.Fatalf("expected initialized=false before setup, got %+v", status)
	}

	// Complete initial setup -> sets instance title, email provider, Discord config, and signs admin in
	rr = doReq(h, http.MethodPost, "/api/setup/complete", map[string]any{
		"instanceTitle": "Studio Teef HQ",
		"publicUrl":     "https://teef.studio.dev",
		"adminEmail":    "admin@studio.dev",
		"adminName":     "Ashim",
		"email": domain.EmailConfig{
			Provider:     "ses",
			FromEmail:    "noreply@studio.dev",
			FromName:     "Studio Teef HQ",
			SESRegion:    "us-west-2",
			SESAccessKey: "AKIATEST",
			SESSecretKey: "super-secret-key",
		},
		"discord": domain.DiscordConfig{
			Enabled:       false,
			WebhookURL:    "https://discord.com/api/webhooks/1/secret",
			ChannelLabel:  "#orchestrator",
			NotifyGoals:   true,
			NotifyGates:   true,
			NotifySteer:   true,
			NotifyDisband: true,
			NotifyDevice:  true,
		},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("setup complete failed: %d %s", rr.Code, rr.Body.String())
	}
	cookies := rr.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected authenticated session cookie after initial setup")
	}

	// Second setup attempt must be rejected with 409 Conflict
	rr2 := doReq(h, http.MethodPost, "/api/setup/complete", map[string]any{
		"instanceTitle": "Hijack", "adminEmail": "evil@example.com",
	})
	if rr2.Code != http.StatusConflict {
		t.Fatalf("expected 409 on repeat setup, got %d", rr2.Code)
	}

	// GET /api/settings returns masked secrets (never plaintext)
	rrGet := doReq(h, http.MethodGet, "/api/settings", nil, cookies...)
	if rrGet.Code != http.StatusOK {
		t.Fatalf("get settings failed: %d", rrGet.Code)
	}
	bodyStr := rrGet.Body.String()
	if contains(bodyStr, "super-secret-key") || contains(bodyStr, "webhooks/1/secret") {
		t.Fatalf("secrets leaked in GET /api/settings: %s", bodyStr)
	}
	if !contains(bodyStr, "Studio Teef HQ") || !contains(bodyStr, `"hasSesSecretKey":true`) {
		t.Fatalf("expected title and secret flags in settings: %s", bodyStr)
	}

	// Updating title without re-sending secrets preserves existing secret
	rrPut := doReq(h, http.MethodPut, "/api/settings", map[string]any{
		"instanceTitle": "Studio Teef v2",
		"email":         map[string]any{"provider": "ses", "fromEmail": "noreply@studio.dev", "sesRegion": "us-west-2", "sesAccessKey": "AKIATEST"},
		"discord":       map[string]any{"enabled": false, "channelLabel": "#ops"},
	}, cookies...)
	if rrPut.Code != http.StatusOK {
		t.Fatalf("put settings failed: %d", rrPut.Code)
	}
	if st.GetSettings().Email.SESSecretKey != "super-secret-key" {
		t.Fatal("expected existing SES secret preserved when omitted in PUT")
	}
	if st.GetSettings().InstanceTitle != "Studio Teef v2" {
		t.Fatalf("expected updated title, got %q", st.GetSettings().InstanceTitle)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
