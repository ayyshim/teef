package api

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

// signIn signs in email through a magic link and returns the session cookies.
func signIn(t *testing.T, h http.Handler, email string) []*http.Cookie {
	t.Helper()
	var ml map[string]any
	_ = json.Unmarshal(requestLink(h, email).Body.Bytes(), &ml)
	tok, _ := ml["devToken"].(string)
	rr := doReq(h, http.MethodPost, "/api/auth/verify", map[string]string{"token": tok})
	if rr.Code != http.StatusOK {
		t.Fatalf("sign in %s: %d %s", email, rr.Code, rr.Body.String())
	}
	return rr.Result().Cookies()
}

func TestNonAdminCannotChangeSettings(t *testing.T) {
	h, admin := newDomainsAPI(t)
	if rr := putSettings(h, admin, map[string]any{"allowedEmailDomains": []string{"acme.com"}}); rr.Code != http.StatusOK {
		t.Fatalf("admin put: %d %s", rr.Code, rr.Body.String())
	}
	user := signIn(t, h, "new@acme.com")

	rr := putSettings(h, user, map[string]any{"allowedEmailDomains": []string{}})
	if rr.Code != http.StatusForbidden {
		t.Fatalf("non-admin put: got %d want 403: %s", rr.Code, rr.Body.String())
	}
	if got := allowedList(t, h, admin); !reflect.DeepEqual(got, []string{"acme.com"}) {
		t.Fatalf("list changed by non-admin: %v", got)
	}

	for _, path := range []string{"/api/settings/test-email", "/api/settings/test-discord", "/api/settings/test-orchestrator"} {
		if rr := doReq(h, http.MethodPost, path, map[string]any{}, user...); rr.Code != http.StatusForbidden {
			t.Fatalf("non-admin %s: got %d want 403", path, rr.Code)
		}
	}
}

func TestAdminMatchIsCaseInsensitive(t *testing.T) {
	h, _ := newDomainsAPI(t)
	admin := signIn(t, h, "ADMIN@Gmail.com")
	if rr := putSettings(h, admin, map[string]any{"instanceTitle": "Renamed"}); rr.Code != http.StatusOK {
		t.Fatalf("admin put: %d %s", rr.Code, rr.Body.String())
	}
}
