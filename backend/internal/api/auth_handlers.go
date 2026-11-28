package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ayyshim/teef/backend/internal/auth"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/notify"
	"github.com/ayyshim/teef/backend/internal/store"
)

type ctxKey string

const (
	ctxUserKey    ctxKey = "user"
	ctxSessionKey ctxKey = "session"
)

func (s *Server) currentSessionToken(r *http.Request) string {
	if c, err := r.Cookie(auth.SessionCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return ""
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, rawToken string) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		MaxAge:   7 * 24 * 3600,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.cfg.AuthRequired {
			next(w, r)
			return
		}
		tok := s.currentSessionToken(r)
		user, sess, err := s.store.GetSession(tok)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "authentication required"})
			return
		}
		if user.TOTPEnabled && !sess.TOTPVerified {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "totp_required", "totpRequired": true})
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserKey, user)
		ctx = context.WithValue(ctx, ctxSessionKey, sess)
		next(w, r.WithContext(ctx))
	}
}

// requireAdmin lets only the hub admin through, so other users can't change hub settings.
func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.AuthRequired {
			user, _ := r.Context().Value(ctxUserKey).(domain.User)
			if !strings.EqualFold(user.Email, s.store.GetSettings().AdminEmail) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "only the hub admin can change settings"})
				return
			}
		}
		next(w, r)
	})
}

func (s *Server) requireSessionAllowPendingTOTP(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := s.currentSessionToken(r)
		user, sess, err := s.store.GetSession(tok)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "authentication required"})
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserKey, user)
		ctx = context.WithValue(ctx, ctxSessionKey, sess)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	settings := s.store.GetSettings()
	emailReady := notify.EmailConfigured(settings.Email)
	if !s.cfg.AuthRequired {
		writeJSON(w, http.StatusOK, map[string]any{
			"initialized":   settings.Initialized,
			"instanceTitle": settings.InstanceTitle,
			"publicUrl":     settings.PublicURL,
			"simMode":       s.cfg.SimMode,
			"authRequired":  false,
			"authenticated": true,
			"totpRequired":  false,
			"smtpEnabled":   emailReady,
			"user": map[string]any{
				"id":          "dev-operator",
				"email":       "operator@teef.local",
				"displayName": "Operator",
				"totpEnabled": false,
			},
		})
		return
	}

	tok := s.currentSessionToken(r)
	user, sess, err := s.store.GetSession(tok)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"initialized":   settings.Initialized,
			"instanceTitle": settings.InstanceTitle,
			"publicUrl":     settings.PublicURL,
			"simMode":       s.cfg.SimMode,
			"authRequired":  true,
			"authenticated": false,
			"totpRequired":  false,
			"smtpEnabled":   emailReady,
		})
		return
	}

	totpReq := user.TOTPEnabled && !sess.TOTPVerified
	writeJSON(w, http.StatusOK, map[string]any{
		"initialized":   settings.Initialized,
		"instanceTitle": settings.InstanceTitle,
		"publicUrl":     settings.PublicURL,
		"simMode":       s.cfg.SimMode,
		"authRequired":  true,
		"authenticated": !totpReq,
		"totpRequired":  totpReq,
		"smtpEnabled":   emailReady,
		"user":          user,
	})
}

func (s *Server) handleRequestMagicLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid request body"})
		return
	}
	email := strings.TrimSpace(body.Email)
	if !strings.Contains(email, "@") || len(email) < 5 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "enter a valid email address"})
		return
	}

	rawToken, _, err := s.store.CreateMagicLink(email, strings.TrimSpace(body.DisplayName), 15*time.Minute)
	if errors.Is(err, store.ErrDomainNotAllowed) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": store.ErrDomainNotAllowed.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to generate magic link"})
		return
	}

	settings := s.store.GetSettings()
	emailReady := notify.EmailConfigured(settings.Email)
	baseURL := strings.TrimRight(settings.PublicURL, "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(s.cfg.PublicURL, "/")
	}
	if origin := r.Header.Get("Origin"); origin != "" && !emailReady {
		baseURL = strings.TrimRight(origin, "/")
	}
	link := baseURL + "/?magic_token=" + url.QueryEscape(rawToken)
	title := settings.InstanceTitle
	if title == "" {
		title = "Teef"
	}

	mailBody := "Click the link below to sign in to " + title + " (valid for 15 minutes):\n\n" + link
	if err := notify.SendEmail(r.Context(), nil, settings.Email, title, email, "Sign in to "+title, mailBody); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "failed to deliver magic link email: " + err.Error()})
		return
	}

	resp := map[string]any{
		"sent":      true,
		"email":     strings.ToLower(email),
		"expiresIn": 900,
	}
	if !emailReady {
		resp["devMagicLink"] = link
		resp["devToken"] = rawToken
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleVerifyMagicLink(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" && r.Method == http.MethodPost {
		var body struct {
			Token string `json:"token"`
		}
		if err := decodeJSON(r, &body); err == nil {
			token = strings.TrimSpace(body.Token)
		}
	}
	if token == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing magic link token"})
		return
	}

	user, rawSession, sess, err := s.store.ConsumeMagicLink(token)
	if errors.Is(err, store.ErrDomainNotAllowed) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": store.ErrDomainNotAllowed.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "magic link is invalid or expired"})
		return
	}

	s.setSessionCookie(w, r, rawSession)
	totpReq := user.TOTPEnabled && !sess.TOTPVerified

	if r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	status := "authenticated"
	if totpReq {
		status = "totp_required"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        status,
		"authenticated": !totpReq,
		"totpRequired":  totpReq,
		"user":          user,
	})
}

func (s *Server) handleVerifyTOTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid request body"})
		return
	}
	user := r.Context().Value(ctxUserKey).(domain.User)
	if !user.TOTPEnabled || user.TOTPSecret == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "2FA is not enabled for this account"})
		return
	}
	if !auth.VerifyTOTPCode(user.TOTPSecret, body.Code, time.Now()) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid 6-digit authenticator code"})
		return
	}
	if err := s.store.MarkSessionTOTPVerified(s.currentSessionToken(r)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to verify session"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "authenticated",
		"authenticated": true,
		"totpRequired":  false,
		"user":          user,
	})
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(ctxUserKey).(domain.User)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "sign in with magic link to configure 2FA"})
		return
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to generate TOTP secret"})
		return
	}
	if _, err := s.store.SetPendingTOTPSecret(user.ID, secret); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to save pending TOTP secret"})
		return
	}
	title := s.store.GetSettings().InstanceTitle
	if title == "" {
		title = "Teef"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":     secret,
		"otpauthUri": auth.BuildOTPAuthURI(title, user.Email, secret),
	})
}

func (s *Server) handleTOTPConfirm(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(ctxUserKey).(domain.User)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "sign in with magic link first"})
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid request body"})
		return
	}
	if user.TOTPSecret == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "start 2FA setup first"})
		return
	}
	if !auth.VerifyTOTPCode(user.TOTPSecret, body.Code, time.Now()) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid 6-digit code — check your authenticator clock"})
		return
	}
	updated, err := s.store.EnableTOTP(user.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to enable 2FA"})
		return
	}
	_ = s.store.MarkSessionTOTPVerified(s.currentSessionToken(r))
	writeJSON(w, http.StatusOK, map[string]any{"totpEnabled": true, "user": updated})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(ctxUserKey).(domain.User)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "sign in with magic link first"})
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid request body"})
		return
	}
	if user.TOTPEnabled && !auth.VerifyTOTPCode(user.TOTPSecret, body.Code, time.Now()) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "enter your current 6-digit code to disable 2FA"})
		return
	}
	updated, err := s.store.DisableTOTP(user.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to disable 2FA"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"totpEnabled": false, "user": updated})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.store.DeleteSession(s.currentSessionToken(r))
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
