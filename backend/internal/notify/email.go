package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
)

var defaultHTTPClient = &http.Client{Timeout: 15 * time.Second}

func EmailConfigured(cfg domain.EmailConfig) bool {
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "smtp":
		return strings.TrimSpace(cfg.SMTPHost) != ""
	case "ses":
		return strings.TrimSpace(cfg.SESRegion) != "" && cfg.SESAccessKey != "" && cfg.SESSecretKey != ""
	case "resend", "postmark":
		return strings.TrimSpace(cfg.APIKey) != ""
	default:
		return false
	}
}

// SendEmail delivers a message using the configured provider (smtp, ses, resend, postmark, or console fallback).
func SendEmail(ctx context.Context, client *http.Client, cfg domain.EmailConfig, instanceTitle, toEmail, subject, textBody string) error {
	if client == nil {
		client = defaultHTTPClient
	}
	if instanceTitle == "" {
		instanceTitle = "Teef"
	}
	fromEmail := strings.TrimSpace(cfg.FromEmail)
	if fromEmail == "" {
		fromEmail = "noreply@teef.local"
	}
	fromName := strings.TrimSpace(cfg.FromName)
	if fromName == "" {
		fromName = instanceTitle
	}
	fromHeader := fmt.Sprintf("%s <%s>", fromName, fromEmail)

	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "", "none", "console":
		log.Printf("[email:console] to=%s subject=%q\n%s", toEmail, subject, textBody)
		return nil

	case "smtp":
		return sendSMTP(cfg, fromEmail, fromHeader, toEmail, subject, textBody)

	case "ses":
		return sendAWSSES(ctx, client, cfg, fromHeader, toEmail, subject, textBody)

	case "resend":
		return sendResend(ctx, client, cfg, fromHeader, toEmail, subject, textBody)

	case "postmark":
		return sendPostmark(ctx, client, cfg, fromHeader, toEmail, subject, textBody)

	default:
		return fmt.Errorf("unsupported email provider: %q", cfg.Provider)
	}
}

func sendSMTP(cfg domain.EmailConfig, fromAddr, fromHeader, toEmail, subject, body string) error {
	host := strings.TrimSpace(cfg.SMTPHost)
	if host == "" {
		return fmt.Errorf("smtpHost is required")
	}
	port := strings.TrimSpace(cfg.SMTPPort)
	if port == "" {
		port = "587"
	}
	msg := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
		fromHeader, toEmail, subject, body,
	)
	var a smtp.Auth
	if cfg.SMTPUser != "" {
		a = smtp.PlainAuth("", cfg.SMTPUser, cfg.SMTPPass, host)
	}
	return smtp.SendMail(host+":"+port, a, fromAddr, []string{toEmail}, []byte(msg))
}

func sendResend(ctx context.Context, client *http.Client, cfg domain.EmailConfig, fromHeader, toEmail, subject, body string) error {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return fmt.Errorf("resend apiKey is required")
	}
	payload, _ := json.Marshal(map[string]any{
		"from":    fromHeader,
		"to":      []string{toEmail},
		"subject": subject,
		"text":    body,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	return doCheckOK(client, req, "resend")
}

func sendPostmark(ctx context.Context, client *http.Client, cfg domain.EmailConfig, fromHeader, toEmail, subject, body string) error {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return fmt.Errorf("postmark apiKey is required")
	}
	payload, _ := json.Marshal(map[string]any{
		"From":     fromHeader,
		"To":       toEmail,
		"Subject":  subject,
		"TextBody": body,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.postmarkapp.com/email", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("X-Postmark-Server-Token", cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return doCheckOK(client, req, "postmark")
}

// sendAWSSES sends via AWS SES v2 Outbound Email API using standard library AWS SigV4 signing.
func sendAWSSES(ctx context.Context, client *http.Client, cfg domain.EmailConfig, fromHeader, toEmail, subject, body string) error {
	region := strings.TrimSpace(cfg.SESRegion)
	if region == "" || cfg.SESAccessKey == "" || cfg.SESSecretKey == "" {
		return fmt.Errorf("sesRegion, sesAccessKey, and sesSecretKey are required")
	}
	host := fmt.Sprintf("email.%s.amazonaws.com", region)
	const reqPath = "/v2/email/outbound-emails"

	payload, _ := json.Marshal(map[string]any{
		"FromEmailAddress": fromHeader,
		"Destination":      map[string]any{"ToAddresses": []string{toEmail}},
		"Content": map[string]any{
			"Simple": map[string]any{
				"Subject": map[string]any{"Data": subject, "Charset": "UTF-8"},
				"Body":    map[string]any{"Text": map[string]any{"Data": body, "Charset": "UTF-8"}},
			},
		},
	})

	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256Hex(payload)

	canonicalHeaders := fmt.Sprintf("content-type:application/json\nhost:%s\nx-amz-date:%s\n", host, amzDate)
	signedHeaders := "content-type;host;x-amz-date"
	canonicalReq := fmt.Sprintf("POST\n%s\n\n%s\n%s\n%s", reqPath, canonicalHeaders, signedHeaders, payloadHash)

	credentialScope := fmt.Sprintf("%s/%s/ses/aws4_request", dateStamp, region)
	stringToSign := fmt.Sprintf("AWS4-HMAC-SHA256\n%s\n%s\n%s", amzDate, credentialScope, sha256Hex([]byte(canonicalReq)))

	kDate := hmacSHA256([]byte("AWS4"+cfg.SESSecretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "ses")
	kSigning := hmacSHA256(kService, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		cfg.SESAccessKey, credentialScope, signedHeaders, sig)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+host+reqPath, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("Authorization", authHeader)
	return doCheckOK(client, req, "aws-ses")
}

func doCheckOK(client *http.Client, req *http.Request, provider string) error {
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s request failed: %w", provider, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return fmt.Errorf("%s error (%d): %s", provider, resp.StatusCode, strings.TrimSpace(string(raw)))
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}
