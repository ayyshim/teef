package auth

import (
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeEmailDomains(t *testing.T) {
	long := strings.Repeat("a", 64) + ".com"
	ok := []struct {
		name string
		in   []string
		want []string
	}{
		{"nil", nil, []string{}},
		{"blanks skipped", []string{"", "  ", "@"}, []string{}},
		{"trim lower at", []string{" @ACME.com ", "Acme.Com", "acme.com"}, []string{"acme.com"}},
		{"keeps order", []string{"b.io", "a.io", "B.io"}, []string{"b.io", "a.io"}},
		{"subdomain and punycode", []string{"eng.acme.co.uk", "xn--bcher-kva.de"}, []string{"eng.acme.co.uk", "xn--bcher-kva.de"}},
	}
	for _, tc := range ok {
		got, err := NormalizeEmailDomains(tc.in)
		if err != nil {
			t.Fatalf("%s: unexpected error %v", tc.name, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}

	bad := []string{
		"acme", "localhost", "foo bar.com", "bob@acme.com", "@@acme.com",
		"*.acme.com", "https://acme.com", "acme.com:443", "acme_corp.com",
		"acme.com.", ".acme.com", "acme..com", "-acme.com", "acme-.com",
		"bücher.de", long,
		strings.Repeat("a.", 130) + "com",
	}
	for _, in := range bad {
		if _, err := NormalizeEmailDomains([]string{"ok.com", in}); err == nil {
			t.Fatalf("expected error for %q", in)
		}
	}

	_, err := NormalizeEmailDomains([]string{" foo bar.com "})
	if err == nil || err.Error() != `invalid allowed domain "foo bar.com"` {
		t.Fatalf("unexpected error text: %v", err)
	}
}

func TestEmailDomainAllowed(t *testing.T) {
	tests := []struct {
		email   string
		allowed []string
		want    bool
	}{
		{"anyone@x.io", nil, true},
		{"not-an-email", nil, true},
		{"bob@acme.com", []string{"acme.com"}, true},
		{" Bob@ACME.com ", []string{"acme.com"}, true},
		{"bob@notacme.com", []string{"acme.com"}, false},
		{"bob@evilacme.com", []string{"acme.com"}, false},
		{"bob@acme.co", []string{"acme.com"}, false},
		{"bob@acme.com.evil.io", []string{"acme.com"}, false},
		{"bob@eng.acme.com", []string{"acme.com"}, false},
		{"bob@eng.acme.com", []string{"acme.com", "eng.acme.com"}, true},
		{"bob@evil.io@acme.com", []string{"acme.com"}, false},
		{"no-at-sign", []string{"acme.com"}, false},
		{"bob@", []string{"acme.com"}, false},
	}
	for _, tc := range tests {
		if got := EmailDomainAllowed(tc.email, tc.allowed); got != tc.want {
			t.Fatalf("EmailDomainAllowed(%q, %v) = %v, want %v", tc.email, tc.allowed, got, tc.want)
		}
	}
}
