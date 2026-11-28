package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/auth"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func doReq(h http.Handler, method, target string, payload any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var body bytes.Buffer
	if payload != nil {
		_ = json.NewEncoder(&body).Encode(payload)
	}
	req := httptest.NewRequest(method, target, &body)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestMagicLinkAndOptionalTOTPAuthFlow(t *testing.T) {
	st, err := store.New(context.Background(), nil, true)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	sched := scheduler.New(st, hub, false)
	srv := NewServer(Config{PublicURL: "http://localhost:8080", AuthRequired: true, SimMode: true}, st, hub, sched)
	h := srv.Handler()

	// 1. Unauthenticated request to /api/state is rejected
	rr := doReq(h, http.MethodGet, "/api/state", nil)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 before sign-in, got %d", rr.Code)
	}

	// 2. Request magic link
	rr = doReq(h, http.MethodPost, "/api/auth/magic-link", map[string]string{
		"email": "operator@example.com", "displayName": "Ashim",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("magic-link failed: %d %s", rr.Code, rr.Body.String())
	}
	var mlResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &mlResp)
	devToken, _ := mlResp["devToken"].(string)
	if devToken == "" {
		t.Fatal("expected devToken in local dev mode")
	}

	// 3. Verify magic link -> sets session cookie
	rr = doReq(h, http.MethodPost, "/api/auth/verify", map[string]string{"token": devToken})
	if rr.Code != http.StatusOK {
		t.Fatalf("verify failed: %d %s", rr.Code, rr.Body.String())
	}
	cookies := rr.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}

	// 4. Reusing same single-use magic link must fail
	rrReuse := doReq(h, http.MethodPost, "/api/auth/verify", map[string]string{"token": devToken})
	if rrReuse.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on reused magic link, got %d", rrReuse.Code)
	}

	// 5. Authenticated request works before 2FA is enabled
	rr = doReq(h, http.MethodGet, "/api/state", nil, cookies...)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 after magic link, got %d", rr.Code)
	}

	// 6. Setup & confirm optional 2FA TOTP
	rr = doReq(h, http.MethodPost, "/api/auth/totp/setup", nil, cookies...)
	if rr.Code != http.StatusOK {
		t.Fatalf("totp setup failed: %d", rr.Code)
	}
	var setupResp map[string]string
	_ = json.Unmarshal(rr.Body.Bytes(), &setupResp)
	code, err := auth.GenerateTOTPCode(setupResp["secret"], time.Now())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}

	rr = doReq(h, http.MethodPost, "/api/auth/totp/confirm", map[string]string{"code": code}, cookies...)
	if rr.Code != http.StatusOK {
		t.Fatalf("totp confirm failed: %d %s", rr.Code, rr.Body.String())
	}

	// 7. New magic link login now requires TOTP step before accessing /api/state
	rr = doReq(h, http.MethodPost, "/api/auth/magic-link", map[string]string{"email": "operator@example.com"})
	var mlResp2 map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &mlResp2)

	rr = doReq(h, http.MethodPost, "/api/auth/verify", map[string]string{"token": mlResp2["devToken"].(string)})
	cookies2 := rr.Result().Cookies()
	var vResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &vResp)
	if vResp["totpRequired"] != true {
		t.Fatalf("expected totpRequired=true, got %+v", vResp)
	}

	rr = doReq(h, http.MethodGet, "/api/state", nil, cookies2...)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 while TOTP unverified, got %d", rr.Code)
	}

	// 8. Complete TOTP challenge -> /api/state returns 200
	rr = doReq(h, http.MethodPost, "/api/auth/totp/verify", map[string]string{"code": code}, cookies2...)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on TOTP verify, got %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(h, http.MethodGet, "/api/state", nil, cookies2...)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 after TOTP verify, got %d", rr.Code)
	}
}

func TestSavePersonaRoundTripsDefaults(t *testing.T) {
	st, err := store.New(context.Background(), nil, true)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	srv := NewServer(Config{PublicURL: "http://localhost:8080", SimMode: true}, st, hub, scheduler.New(st, hub, false))
	h := srv.Handler()

	rr := doReq(h, http.MethodPut, "/api/library/personas/persona-seo-specialist", map[string]any{
		"name": "SEO Specialist", "domain": "Content & Marketing", "archetype": "Search Lead",
		"defaultEffort": "medium", "defaultCliRuntime": "Claude Code", "defaultModel": "sonnet",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("save persona: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(h, http.MethodGet, "/api/library/personas", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("list personas: %d", rr.Code)
	}
	var list []map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p["id"] != "persona-seo-specialist" {
			continue
		}
		if p["defaultCliRuntime"] != "Claude Code" || p["defaultModel"] != "sonnet" {
			t.Fatalf("defaults not round-tripped: %v", p)
		}
		return
	}
	t.Fatal("persona-seo-specialist missing from list")
}
