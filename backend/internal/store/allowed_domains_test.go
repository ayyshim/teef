package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func newDomainStore(t *testing.T, allowed ...string) *Store {
	t.Helper()
	st, err := New(context.Background(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	st.UpdateSettings(func(cur *domain.HubSettings) { cur.AllowedEmailDomains = allowed })
	return st
}

func TestCreateMagicLinkDomainGate(t *testing.T) {
	st := newDomainStore(t, "acme.com")

	if _, _, err := st.CreateMagicLink("Bob@ACME.com", "", time.Minute); err != nil {
		t.Fatalf("listed domain should be allowed: %v", err)
	}
	for _, e := range []string{"x@evilacme.com", "x@notacme.com", "x@eng.acme.com", "x@acme.com.evil.io"} {
		tok, _, err := st.CreateMagicLink(e, "", time.Minute)
		if !errors.Is(err, ErrDomainNotAllowed) || tok != "" {
			t.Fatalf("%s: got token %q err %v, want ErrDomainNotAllowed", e, tok, err)
		}
	}
	st.mu.RLock()
	n := len(st.magicLinks)
	st.mu.RUnlock()
	if n != 1 {
		t.Fatalf("blocked requests must not store links, have %d", n)
	}
}

func TestCreateMagicLinkEmptyListAllowsAny(t *testing.T) {
	st := newDomainStore(t)
	if _, _, err := st.CreateMagicLink("anyone@anywhere.io", "", time.Minute); err != nil {
		t.Fatal(err)
	}
}

func TestExistingAccountBypassesDomainGate(t *testing.T) {
	st := newDomainStore(t)
	tok, _, err := st.CreateMagicLink("Admin@gmail.com", "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := st.ConsumeMagicLink(tok); err != nil {
		t.Fatal(err)
	}
	st.UpdateSettings(func(cur *domain.HubSettings) { cur.AllowedEmailDomains = []string{"acme.com"} })
	if _, _, err := st.CreateMagicLink("admin@GMAIL.com", "", time.Minute); err != nil {
		t.Fatalf("existing account must still get a link: %v", err)
	}
}

func TestConsumeStaleLinkBlockedAfterListSet(t *testing.T) {
	st := newDomainStore(t)
	tok, _, err := st.CreateMagicLink("late@gmail.com", "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	st.UpdateSettings(func(cur *domain.HubSettings) { cur.AllowedEmailDomains = []string{"acme.com"} })

	if _, _, _, err := st.ConsumeMagicLink(tok); !errors.Is(err, ErrDomainNotAllowed) {
		t.Fatalf("want ErrDomainNotAllowed, got %v", err)
	}
	st.mu.RLock()
	users, sessions := len(st.users), len(st.sessions)
	st.mu.RUnlock()
	if users != 0 || sessions != 0 {
		t.Fatalf("no user or session may be created, got users=%d sessions=%d", users, sessions)
	}
	// single-use: second attempt is a plain expired error, not a sign-up.
	if _, _, _, err := st.ConsumeMagicLink(tok); !errors.Is(err, ErrExpired) {
		t.Fatalf("link must stay consumed, got %v", err)
	}
}

func TestAllowedDomainsPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := New(context.Background(), NewFilePersistence(path), true)
	if err != nil {
		t.Fatal(err)
	}
	st.UpdateSettings(func(cur *domain.HubSettings) { cur.AllowedEmailDomains = []string{"acme.com", "partner.io"} })

	again, err := New(context.Background(), NewFilePersistence(path), true)
	if err != nil {
		t.Fatal(err)
	}
	got := again.GetSettings().AllowedEmailDomains
	if len(got) != 2 || got[0] != "acme.com" || got[1] != "partner.io" {
		t.Fatalf("allowed domains not persisted: %v", got)
	}

	again.UpdateSettings(func(cur *domain.HubSettings) { cur.AllowedEmailDomains = []string{} })
	third, err := New(context.Background(), NewFilePersistence(path), true)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(third.GetSettings().AllowedEmailDomains); n != 0 {
		t.Fatalf("cleared list should persist empty, got %d", n)
	}
}
