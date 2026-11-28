package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

const domainBlockedBody = `{"error":"this email domain is not allowed to sign up"}`

// newDomainsAPI starts an initialized hub with admin@gmail.com signed in.
func newDomainsAPI(t *testing.T) (http.Handler, []*http.Cookie) {
	t.Helper()
	st, err := store.New(context.Background(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	hub := ws.NewHub()
	srv := NewServer(Config{PublicURL: "http://localhost:8080", AuthRequired: true, SimMode: true}, st, hub, scheduler.New(st, hub, false))
	h := srv.Handler()
	rr := doReq(h, http.MethodPost, "/api/setup/complete", map[string]any{
		"instanceTitle": "Teef", "adminEmail": "admin@gmail.com",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", rr.Code, rr.Body.String())
	}
	return h, rr.Result().Cookies()
}

func allowedList(t *testing.T, h http.Handler, cookies []*http.Cookie) []string {
	t.Helper()
	rr := doReq(h, http.MethodGet, "/api/settings", nil, cookies...)
	if rr.Code != http.StatusOK {
		t.Fatalf("get settings: %d", rr.Code)
	}
	var out struct {
		Allowed *[]string `json:"allowedEmailDomains"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Allowed == nil {
		t.Fatalf("allowedEmailDomains must be an array, never null: %s", rr.Body.String())
	}
	return *out.Allowed
}

func putSettings(h http.Handler, cookies []*http.Cookie, body map[string]any) *httptest.ResponseRecorder {
	return doReq(h, http.MethodPut, "/api/settings", body, cookies...)
}

func TestSettingsAllowedDomainsRoundTrip(t *testing.T) {
	h, cookies := newDomainsAPI(t)

	if got := allowedList(t, h, cookies); len(got) != 0 {
		t.Fatalf("unset list must be empty, got %v", got)
	}

	rr := putSettings(h, cookies, map[string]any{"allowedEmailDomains": []string{"@ACME.com", " partner.io ", "acme.com", ""}})
	if rr.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rr.Code, rr.Body.String())
	}
	want := []string{"acme.com", "partner.io"}
	if got := allowedList(t, h, cookies); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}

	// Omitting the field keeps the list.
	if rr := putSettings(h, cookies, map[string]any{"instanceTitle": "Renamed"}); rr.Code != http.StatusOK {
		t.Fatalf("put: %d", rr.Code)
	}
	if got := allowedList(t, h, cookies); !reflect.DeepEqual(got, want) {
		t.Fatalf("omitted field must keep list, got %v", got)
	}
	// null keeps it too.
	if rr := putSettings(h, cookies, map[string]any{"allowedEmailDomains": nil}); rr.Code != http.StatusOK {
		t.Fatalf("put: %d", rr.Code)
	}
	if got := allowedList(t, h, cookies); !reflect.DeepEqual(got, want) {
		t.Fatalf("null must keep list, got %v", got)
	}

	// [] clears it.
	if rr := putSettings(h, cookies, map[string]any{"allowedEmailDomains": []string{}}); rr.Code != http.StatusOK {
		t.Fatalf("put: %d", rr.Code)
	}
	if got := allowedList(t, h, cookies); len(got) != 0 {
		t.Fatalf("[] must clear, got %v", got)
	}
}

func TestSettingsInvalidDomainRejectsWholeSave(t *testing.T) {
	h, cookies := newDomainsAPI(t)
	if rr := putSettings(h, cookies, map[string]any{"allowedEmailDomains": []string{"acme.com"}}); rr.Code != http.StatusOK {
		t.Fatalf("put: %d", rr.Code)
	}

	rr := putSettings(h, cookies, map[string]any{
		"instanceTitle":       "Should Not Save",
		"allowedEmailDomains": []string{"ok.com", " foo bar.com "},
	})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d %s", rr.Code, rr.Body.String())
	}
	if want := `{"error":"invalid allowed domain \"foo bar.com\""}`; trimNL(rr.Body.String()) != want {
		t.Fatalf("body %q want %q", rr.Body.String(), want)
	}
	if got := allowedList(t, h, cookies); !reflect.DeepEqual(got, []string{"acme.com"}) {
		t.Fatalf("list must be unchanged, got %v", got)
	}
	gs := doReq(h, http.MethodGet, "/api/settings", nil, cookies...)
	var m map[string]any
	_ = json.Unmarshal(gs.Body.Bytes(), &m)
	if m["instanceTitle"] == "Should Not Save" {
		t.Fatal("other fields must not be saved when a domain is invalid")
	}
}

func trimNL(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func requestLink(h http.Handler, email string) *httptest.ResponseRecorder {
	return doReq(h, http.MethodPost, "/api/auth/magic-link", map[string]string{"email": email})
}

func TestMagicLinkDomainGate(t *testing.T) {
	h, cookies := newDomainsAPI(t)

	// Empty list allows any email.
	if rr := requestLink(h, "x@notacme.com"); rr.Code != http.StatusOK {
		t.Fatalf("empty list should allow any email: %d %s", rr.Code, rr.Body.String())
	}

	if rr := putSettings(h, cookies, map[string]any{"allowedEmailDomains": []string{"acme.com"}}); rr.Code != http.StatusOK {
		t.Fatalf("put: %d", rr.Code)
	}

	// New email on a listed domain, case-insensitively.
	for _, e := range []string{"new@acme.com", "New@ACME.com"} {
		if rr := requestLink(h, e); rr.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d %s", e, rr.Code, rr.Body.String())
		}
	}

	// Unlisted, suffix and subdomain lookalikes are blocked with the exact body and no dev token.
	for _, e := range []string{"x@notacme.com", "x@evilacme.com", "x@eng.acme.com", "x@acme.com.evil.io", "x@acme.co"} {
		rr := requestLink(h, e)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("%s: want 403, got %d %s", e, rr.Code, rr.Body.String())
		}
		if trimNL(rr.Body.String()) != domainBlockedBody {
			t.Fatalf("%s: body %q", e, rr.Body.String())
		}
	}

	// Bad input still returns the existing 400 before the gate.
	if rr := requestLink(h, "nope"); rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}

	// Existing account (the admin) on an unlisted domain is never blocked.
	if rr := requestLink(h, "Admin@gmail.com"); rr.Code != http.StatusOK {
		t.Fatalf("existing account must still get a link: %d %s", rr.Code, rr.Body.String())
	}
}

func TestBlockedMagicLinkSendsNoMail(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var conns atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns.Add(1)
			_ = c.Close()
		}
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())

	h, cookies := newDomainsAPI(t)
	rr := putSettings(h, cookies, map[string]any{
		"allowedEmailDomains": []string{"acme.com"},
		"email":               map[string]any{"provider": "smtp", "smtpHost": host, "smtpPort": port, "fromEmail": "noreply@acme.com"},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rr.Code, rr.Body.String())
	}

	rr = requestLink(h, "x@notacme.com")
	if rr.Code != http.StatusForbidden || trimNL(rr.Body.String()) != domainBlockedBody {
		t.Fatalf("want exact 403, got %d %s", rr.Code, rr.Body.String())
	}
	if n := conns.Load(); n != 0 {
		t.Fatalf("blocked request must not dispatch mail, saw %d SMTP connections", n)
	}

	// Control: an allowed request does reach the mailer (the fake server drops it, so delivery fails).
	_ = requestLink(h, "ok@acme.com")
	if n := conns.Load(); n == 0 {
		t.Fatal("allowed request should have attempted SMTP delivery")
	}
}

func TestBlockedMagicLinkHasNoDevToken(t *testing.T) {
	h, cookies := newDomainsAPI(t)
	putSettings(h, cookies, map[string]any{"allowedEmailDomains": []string{"acme.com"}})
	rr := requestLink(h, "x@notacme.com")
	var m map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &m)
	for _, k := range []string{"devToken", "devMagicLink", "sent"} {
		if _, ok := m[k]; ok {
			t.Fatalf("blocked response must not include %q: %s", k, rr.Body.String())
		}
	}
}

func TestStaleMagicLinkBlockedAfterListSet(t *testing.T) {
	h, cookies := newDomainsAPI(t)

	rr := requestLink(h, "late@gmail.com")
	if rr.Code != http.StatusOK {
		t.Fatalf("request: %d", rr.Code)
	}
	var ml map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &ml)
	tok, _ := ml["devToken"].(string)
	if tok == "" {
		t.Fatal("expected devToken")
	}

	if rr := putSettings(h, cookies, map[string]any{"allowedEmailDomains": []string{"acme.com"}}); rr.Code != http.StatusOK {
		t.Fatalf("put: %d", rr.Code)
	}

	rr = doReq(h, http.MethodPost, "/api/auth/verify", map[string]string{"token": tok})
	if rr.Code != http.StatusForbidden || trimNL(rr.Body.String()) != domainBlockedBody {
		t.Fatalf("want exact 403, got %d %s", rr.Code, rr.Body.String())
	}
	if len(rr.Result().Cookies()) != 0 || rr.Header().Get("Set-Cookie") != "" {
		t.Fatal("blocked verify must not set a cookie")
	}
	// The link was consumed; retrying is a plain 401.
	if rr := doReq(h, http.MethodPost, "/api/auth/verify", map[string]string{"token": tok}); rr.Code != http.StatusUnauthorized {
		t.Fatalf("retry want 401, got %d", rr.Code)
	}
}

func TestVerifyAllowedDomainCreatesAccount(t *testing.T) {
	h, cookies := newDomainsAPI(t)
	putSettings(h, cookies, map[string]any{"allowedEmailDomains": []string{"acme.com"}})
	rr := requestLink(h, "new@acme.com")
	var ml map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &ml)
	tok, _ := ml["devToken"].(string)
	rr = doReq(h, http.MethodPost, "/api/auth/verify", map[string]string{"token": tok})
	if rr.Code != http.StatusOK || len(rr.Result().Cookies()) == 0 {
		t.Fatalf("listed domain should sign up: %d %s", rr.Code, rr.Body.String())
	}
}
