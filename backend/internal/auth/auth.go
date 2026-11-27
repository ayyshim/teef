package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log"
	"net/smtp"
	"os"
	"strings"
)

const SessionCookieName = "teef_session"

// GenerateToken produces a URL-safe cryptographically random token.
func GenerateToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// GeneratePairingCode produces a short human-readable pairing code like "REEF-4K9M-8X2P".
func GeneratePairingCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	var out strings.Builder
	out.WriteString("REEF-")
	for i, v := range b {
		if i == 4 {
			out.WriteByte('-')
		}
		out.WriteByte(alphabet[int(v)%len(alphabet)])
	}
	return out.String(), nil
}

// HashToken returns a lowercase hex SHA-256 hash of a raw token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type MailerConfig struct {
	Host string
	Port string
	User string
	Pass string
	From string
}

func LoadMailerConfigFromEnv() MailerConfig {
	port := os.Getenv("TEEF_SMTP_PORT")
	if port == "" {
		port = "587"
	}
	from := os.Getenv("TEEF_SMTP_FROM")
	if from == "" {
		from = "noreply@reef.local"
	}
	return MailerConfig{
		Host: strings.TrimSpace(os.Getenv("TEEF_SMTP_HOST")),
		Port: port,
		User: os.Getenv("TEEF_SMTP_USER"),
		Pass: os.Getenv("TEEF_SMTP_PASS"),
		From: from,
	}
}

func (c MailerConfig) Enabled() bool {
	return c.Host != ""
}

// SendMagicLink sends the magic sign-in link over SMTP if configured,
// otherwise logs it clearly for local development.
func (c MailerConfig) SendMagicLink(toEmail, link string) error {
	if !c.Enabled() {
		log.Printf("[auth] magic sign-in link for %s: %s", toEmail, link)
		return nil
	}

	subject := "Sign in to Reef"
	body := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nClick the link below to sign in to Reef (valid for 15 minutes):\r\n\r\n%s\r\n",
		c.From, toEmail, subject, link,
	)

	var smtpAuth smtp.Auth
	if c.User != "" {
		smtpAuth = smtp.PlainAuth("", c.User, c.Pass, c.Host)
	}
	return smtp.SendMail(c.Host+":"+c.Port, smtpAuth, c.From, []string{toEmail}, []byte(body))
}
