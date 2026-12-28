package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"fala/core/internal/security"
	"fala/core/internal/store"
)

const (
	// SessionCookieName is the HttpOnly session cookie name for single-admin Owner auth.
	SessionCookieName = "fala_session"
	// MaxFailedPINAttempts locks out the client after 5 consecutive failures (D-041).
	MaxFailedPINAttempts = 5
	// LockoutDuration is the 15-minute lockout window after repeated failed attempts (D-041).
	LockoutDuration = 15 * time.Minute

	maxUserAgentLen = 256
)

type sessionContextKey struct{}

// AuthStatusResponse matches GET /api/v1/auth/status.
type AuthStatusResponse struct {
	Authenticated   bool    `json:"authenticated"`
	PINEnabled      bool    `json:"pin_enabled"`
	DevBypassActive bool    `json:"dev_bypass_active"`
	ExpiresAt       *string `json:"expires_at"`
}

// UnlockRequest is the body accepted by POST /api/v1/auth/unlock.
type UnlockRequest struct {
	PIN string `json:"pin"`
}

// LockoutErrorResponse is returned with HTTP 429 when a client is locked out.
type LockoutErrorResponse struct {
	Error             string `json:"error"`
	Message           string `json:"message"`
	RetryAfterSeconds int    `json:"retry_after_seconds"`
}

// AuthHandler implements hardened single-admin PIN authentication and session middleware.
type AuthHandler struct {
	store         store.Store
	audit         *AuditWriter
	pinHash       string
	sessionTTL    time.Duration
	cookieSecure  bool
	devBypassAuth bool
	now           func() time.Time
	log           *slog.Logger
}

// NewAuthHandler constructs an AuthHandler.
func NewAuthHandler(
	st store.Store,
	audit *AuditWriter,
	pinHash string,
	sessionTTL time.Duration,
	cookieSecure bool,
	log *slog.Logger,
) *AuthHandler {
	return &AuthHandler{
		store:        st,
		audit:        audit,
		pinHash:      pinHash,
		sessionTTL:   sessionTTL,
		cookieSecure: cookieSecure,
		now:          func() time.Time { return time.Now().UTC() },
		log:          log,
	}
}

// WithDevBypassAuth enables local DEV-only auth bypass (startup config strictly rejects this outside development or when cookieSecure=true).
func (h *AuthHandler) WithDevBypassAuth(enabled bool) *AuthHandler {
	if enabled && !h.cookieSecure {
		h.devBypassAuth = true
	}
	return h
}

// SetClock overrides the time source (intended for deterministic tests).
func (h *AuthHandler) SetClock(fn func() time.Time) {
	if fn != nil {
		h.now = fn
	}
}

// RequireAuth middleware enforces an active, unrevoked session cookie on protected routes.
func (h *AuthHandler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.devBypassAuth && !h.cookieSecure {
			devSess := store.AuthSession{
				ID:        "dev-bypass-session",
				UserAgent: truncateString(r.UserAgent(), maxUserAgentLen),
				CreatedAt: h.now().UTC(),
			}
			ctx := context.WithValue(r.Context(), sessionContextKey{}, devSess)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		sess, ok := h.resolveSession(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		ctx := context.WithValue(r.Context(), sessionContextKey{}, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// SameOriginGuard blocks cross-origin state-changing requests when browsers send an Origin header.
func SameOriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
				parsed, err := url.Parse(origin)
				if err != nil || parsed.Hostname() == "" || !strings.EqualFold(parsed.Hostname(), stripHostPort(r.Host)) {
					writeError(w, http.StatusForbidden, "forbidden_origin", "cross-origin request rejected")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Status handles GET /api/v1/auth/status.
func (h *AuthHandler) Status(w http.ResponseWriter, r *http.Request) {
	if h.devBypassAuth && !h.cookieSecure {
		writeJSON(w, http.StatusOK, AuthStatusResponse{
			Authenticated:   true,
			PINEnabled:      false,
			DevBypassActive: true,
			ExpiresAt:       nil,
		})
		return
	}

	sess, ok := h.resolveSession(r)
	if !ok {
		writeJSON(w, http.StatusOK, AuthStatusResponse{
			Authenticated:   false,
			PINEnabled:      true,
			DevBypassActive: false,
			ExpiresAt:       nil,
		})
		return
	}
	exp := sess.ExpiresAt.UTC().Format(time.RFC3339)
	writeJSON(w, http.StatusOK, AuthStatusResponse{
		Authenticated:   true,
		PINEnabled:      true,
		DevBypassActive: false,
		ExpiresAt:       &exp,
	})
}

// Unlock handles POST /api/v1/auth/unlock.
func (h *AuthHandler) Unlock(w http.ResponseWriter, r *http.Request) {
	var req UnlockRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	ctx := r.Context()
	now := h.now().UTC()
	clientKey := extractClientKey(r)

	var currentFailed int
	attempt, err := h.store.GetAuthAttemptByClientKey(ctx, clientKey)
	if err == nil {
		if attempt.LockedUntil != nil && attempt.LockedUntil.After(now) {
			retryAfter := int(math.Ceil(attempt.LockedUntil.Sub(now).Seconds()))
			if retryAfter < 1 {
				retryAfter = 1
			}
			h.audit.Record(ctx, "auth.unlock.locked", "owner", "auth", clientKey, "locked", map[string]any{
				"client_key":          clientKey,
				"retry_after_seconds": retryAfter,
			})
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			writeJSON(w, http.StatusTooManyRequests, LockoutErrorResponse{
				Error:             "too_many_attempts",
				Message:           "too many failed PIN attempts; try again later",
				RetryAfterSeconds: retryAfter,
			})
			return
		}
		// Previous lockout expired; start counting failures from a clean slate.
		if attempt.LockedUntil == nil {
			currentFailed = attempt.FailedCount
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		h.log.ErrorContext(ctx, "failed to query auth attempts")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to process authentication")
		return
	}

	valid, verifyErr := security.VerifyPIN(req.PIN, h.pinHash)
	if verifyErr != nil {
		h.log.ErrorContext(ctx, "failed to verify owner PIN hash")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to process authentication")
		return
	}

	if !valid {
		nextFailed := currentFailed + 1
		if nextFailed >= MaxFailedPINAttempts {
			lockedUntil := now.Add(LockoutDuration)
			if _, upsertErr := h.store.UpsertAuthAttempt(ctx, clientKey, nextFailed, &lockedUntil, now); upsertErr != nil {
				h.log.ErrorContext(ctx, "failed to persist auth lockout")
				writeError(w, http.StatusInternalServerError, "internal_error", "unable to process authentication")
				return
			}
			retryAfter := int(LockoutDuration.Seconds())
			h.audit.Record(ctx, "auth.unlock.lockout", "owner", "auth", clientKey, "locked", map[string]any{
				"client_key":          clientKey,
				"failed_count":        nextFailed,
				"retry_after_seconds": retryAfter,
			})
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			writeJSON(w, http.StatusTooManyRequests, LockoutErrorResponse{
				Error:             "too_many_attempts",
				Message:           "too many failed PIN attempts; account locked for 15 minutes",
				RetryAfterSeconds: retryAfter,
			})
			return
		}

		if _, upsertErr := h.store.UpsertAuthAttempt(ctx, clientKey, nextFailed, nil, now); upsertErr != nil {
			h.log.ErrorContext(ctx, "failed to persist failed auth attempt")
			writeError(w, http.StatusInternalServerError, "internal_error", "unable to process authentication")
			return
		}
		h.audit.Record(ctx, "auth.unlock.failed", "owner", "auth", clientKey, "failed", map[string]any{
			"client_key":   clientKey,
			"failed_count": nextFailed,
		})
		writeError(w, http.StatusUnauthorized, "invalid_pin", "invalid PIN")
		return
	}

	if resetErr := h.store.ResetAuthAttempt(ctx, clientKey, now); resetErr != nil {
		h.log.WarnContext(ctx, "failed to reset auth attempt counter")
	}

	rawToken, tokenHash, err := security.GenerateSessionToken()
	if err != nil {
		h.log.ErrorContext(ctx, "failed to generate session token")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create session")
		return
	}

	expiresAt := now.Add(h.sessionTTL)
	ua := truncateString(r.UserAgent(), maxUserAgentLen)
	sess, err := h.store.CreateAuthSession(ctx, tokenHash, expiresAt, ua)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to store auth session")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create session")
		return
	}

	h.setSessionCookie(w, rawToken, expiresAt)
	h.audit.Record(ctx, "auth.unlock.success", "owner", "session", sess.ID, "success", map[string]any{
		"client_key": clientKey,
	})

	exp := sess.ExpiresAt.UTC().Format(time.RFC3339)
	writeJSON(w, http.StatusOK, AuthStatusResponse{
		Authenticated:   true,
		PINEnabled:      !h.devBypassAuth,
		DevBypassActive: h.devBypassAuth,
		ExpiresAt:       &exp,
	})
}

// Lock handles POST /api/v1/auth/lock.
func (h *AuthHandler) Lock(w http.ResponseWriter, r *http.Request) {
	sess, ok := sessionFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	ctx := r.Context()
	if _, err := h.store.RevokeAuthSessionByID(ctx, sess.ID, h.now().UTC()); err != nil {
		h.log.ErrorContext(ctx, "failed to revoke current session")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to lock session")
		return
	}

	h.clearSessionCookie(w)
	h.audit.Record(ctx, "auth.lock", "owner", "session", sess.ID, "success", nil)

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": false,
	})
}

// RevokeAll handles POST /api/v1/auth/revoke-all.
func (h *AuthHandler) RevokeAll(w http.ResponseWriter, r *http.Request) {
	sess, ok := sessionFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	ctx := r.Context()
	revokedCount, err := h.store.RevokeAllAuthSessions(ctx, h.now().UTC())
	if err != nil {
		h.log.ErrorContext(ctx, "failed to revoke all sessions")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to revoke sessions")
		return
	}

	h.clearSessionCookie(w)
	h.audit.Record(ctx, "auth.revoke_all", "owner", "session", sess.ID, "success", map[string]any{
		"revoked_count": revokedCount,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": false,
		"revoked_count": revokedCount,
	})
}

func (h *AuthHandler) resolveSession(r *http.Request) (store.AuthSession, bool) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return store.AuthSession{}, false
	}

	tokenHash := security.HashSessionToken(cookie.Value)
	sess, err := h.store.GetActiveAuthSessionByTokenHash(r.Context(), tokenHash, h.now().UTC())
	if err != nil {
		return store.AuthSession{}, false
	}
	if !security.ConstantTimeEqual(sess.TokenHash, tokenHash) {
		return store.AuthSession{}, false
	}
	if sess.RevokedAt != nil || !sess.ExpiresAt.After(h.now().UTC()) {
		return store.AuthSession{}, false
	}
	return sess, true
}

func (h *AuthHandler) setSessionCookie(w http.ResponseWriter, rawToken string, expiresAt time.Time) {
	maxAge := int(h.sessionTTL.Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (h *AuthHandler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func sessionFromContext(ctx context.Context) (store.AuthSession, bool) {
	sess, ok := ctx.Value(sessionContextKey{}).(store.AuthSession)
	return sess, ok
}

func extractClientKey(r *http.Request) string {
	addr := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "" {
		return truncateString(host, 128)
	}
	if addr == "" {
		return "unknown"
	}
	return truncateString(addr, 128)
}

func stripHostPort(hostport string) string {
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return host
	}
	return hostport
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
