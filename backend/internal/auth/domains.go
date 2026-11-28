package auth

import (
	"fmt"
	"regexp"
	"strings"
)

const maxDomainLen = 253

var domainRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// NormalizeEmailDomains trims, lowercases, strips one leading "@", drops blanks and
// duplicates, and validates each entry. The first invalid entry fails the whole call.
func NormalizeEmailDomains(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, raw := range in {
		d := strings.ToLower(strings.TrimSpace(raw))
		d = strings.TrimPrefix(d, "@")
		if d == "" {
			continue
		}
		if len(d) > maxDomainLen || !domainRe.MatchString(d) {
			return nil, fmt.Errorf("invalid allowed domain %q", strings.TrimSpace(raw))
		}
		if _, dup := seen[d]; dup {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	return out, nil
}

// EmailDomainAllowed reports whether email's domain exactly matches one of allowed.
// An empty allowed list permits any email.
func EmailDomainAllowed(email string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	email = strings.ToLower(strings.TrimSpace(email))
	i := strings.Index(email, "@")
	if i < 0 {
		return false
	}
	domain := email[i+1:]
	for _, a := range allowed {
		if domain == a {
			return true
		}
	}
	return false
}
