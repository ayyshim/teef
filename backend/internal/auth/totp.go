package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	totpPeriodSeconds = 30
	totpDigits        = 6
)

// GenerateTOTPSecret creates a 160-bit base32 secret (no padding) compatible with authenticator apps.
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

// BuildOTPAuthURI builds the standard otpauth:// URI for QR code enrollment.
func BuildOTPAuthURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	params := url.Values{}
	params.Set("secret", secret)
	params.Set("issuer", issuer)
	params.Set("algorithm", "SHA1")
	params.Set("digits", fmt.Sprintf("%d", totpDigits))
	params.Set("period", fmt.Sprintf("%d", totpPeriodSeconds))
	return fmt.Sprintf("otpauth://totp/%s?%s", label, params.Encode())
}

// GenerateTOTPCode calculates a 6-digit RFC 6238 TOTP code for the given secret and time.
func GenerateTOTPCode(secret string, at time.Time) (string, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
	if err != nil {
		return "", fmt.Errorf("invalid totp secret: %w", err)
	}

	counter := uint64(at.Unix() / totpPeriodSeconds)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])

	return fmt.Sprintf("%06d", code%1000000), nil
}

// VerifyTOTPCode validates a 6-digit TOTP code allowing ±1 time step (30s) for clock skew.
func VerifyTOTPCode(secret, code string, now time.Time) bool {
	trimmed := strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(trimmed) != totpDigits {
		return false
	}
	for _, delta := range []int64{-totpPeriodSeconds, 0, totpPeriodSeconds} {
		expected, err := GenerateTOTPCode(secret, now.Add(time.Duration(delta)*time.Second))
		if err == nil && hmac.Equal([]byte(expected), []byte(trimmed)) {
			return true
		}
	}
	return false
}
