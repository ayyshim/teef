package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAWSSESSigV4AndResendEmail(t *testing.T) {
	var seenAuth, seenHost string
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			seenAuth = r.Header.Get("Authorization")
			seenHost = r.URL.Host
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader([]byte(`{"MessageId":"ok"}`))), Header: make(http.Header)}, nil
		}),
	}

	err := SendEmail(context.Background(), client, domain.EmailConfig{
		Provider:     "ses",
		FromEmail:    "hub@example.com",
		SESRegion:    "us-east-1",
		SESAccessKey: "AKIAEXAMPLE",
		SESSecretKey: "secret-example",
	}, "Acme Teef", "alice@example.com", "Magic Link", "Click here")
	if err != nil {
		t.Fatalf("SES send failed: %v", err)
	}
	if seenHost != "email.us-east-1.amazonaws.com" || !strings.HasPrefix(seenAuth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE/") {
		t.Fatalf("unexpected SES request host=%q auth=%q", seenHost, seenAuth)
	}

	err = SendEmail(context.Background(), client, domain.EmailConfig{
		Provider:  "resend",
		FromEmail: "hub@example.com",
		APIKey:    "re_test_123",
	}, "Acme Teef", "alice@example.com", "Magic Link", "Click here")
	if err != nil {
		t.Fatalf("Resend send failed: %v", err)
	}
	if seenHost != "api.resend.com" || seenAuth != "Bearer re_test_123" {
		t.Fatalf("unexpected Resend request host=%q auth=%q", seenHost, seenAuth)
	}
}

func TestDiscordWebhookEmbed(t *testing.T) {
	var got map[string]any
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			_ = json.NewDecoder(r.Body).Decode(&got)
			return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		}),
	}

	err := PostDiscord(context.Background(), client, domain.DiscordConfig{
		Enabled:     true,
		WebhookURL:  "https://discord.com/api/webhooks/123/abc",
		NotifyGoals: true,
	}, DiscordNotice{
		EventKind:     "goal",
		InstanceTitle: "Studio Teef",
		Workspace:     "Legal Brief",
		Actor:         "Orchestrator",
		Title:         "Goal created",
		Description:   "Dispatched 3 pods across devices",
	})
	if err != nil {
		t.Fatalf("PostDiscord failed: %v", err)
	}
	if got["username"] != "Studio Teef Orchestrator" {
		t.Fatalf("unexpected discord payload: %+v", got)
	}
}
