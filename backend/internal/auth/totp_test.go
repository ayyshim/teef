package auth

import (
	"strings"
	"testing"
	"time"
)

func TestTOTPGenerateAndVerify(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret error: %v", err)
	}
	if len(secret) < 20 {
		t.Fatalf("expected base32 secret length >= 20, got %d", len(secret))
	}

	now := time.Unix(1700000000, 0)
	code, err := GenerateTOTPCode(secret, now)
	if err != nil {
		t.Fatalf("GenerateTOTPCode error: %v", err)
	}
	if len(code) != 6 {
		t.Fatalf("expected 6-digit code, got %q", code)
	}

	if !VerifyTOTPCode(secret, code, now) {
		t.Fatalf("expected code %s to verify at exact time", code)
	}
	if !VerifyTOTPCode(secret, code, now.Add(25*time.Second)) {
		t.Fatalf("expected code %s to verify within ±1 step window", code)
	}
	if VerifyTOTPCode(secret, code, now.Add(95*time.Second)) {
		t.Fatalf("expected expired code %s to fail outside window", code)
	}
	if VerifyTOTPCode(secret, "000000", now) && code != "000000" {
		t.Fatalf("expected wrong code to fail")
	}

	uri := BuildOTPAuthURI("Teef", "alice@example.com", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/Teef:alice@example.com?") || !strings.Contains(uri, "secret="+secret) {
		t.Fatalf("unexpected otpauth URI: %s", uri)
	}
}
