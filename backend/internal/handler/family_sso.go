package handler

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/erman-ai/erman-ai/internal/config"
	"github.com/erman-ai/erman-ai/internal/middleware"
	"github.com/erman-ai/erman-ai/internal/model"
	"github.com/golang-jwt/jwt/v5"
)

type familySSOUserRepository interface {
	GetByID(ctx context.Context, id string) (*model.User, error)
}

type familySSOCode struct {
	UserID        string
	Email         string
	RedirectURI   string
	CodeChallenge string
	CodeMethod    string
	ExpiresAt     time.Time
}

type FamilySSOHandler struct {
	users        familySSOUserRepository
	clientID     string
	clientSecret string
	redirectURI  string
	sharedSecret []byte
	issuer       string

	mu    sync.Mutex
	codes map[string]familySSOCode
}

func NewFamilySSOHandler(users familySSOUserRepository, cfg *config.Config) *FamilySSOHandler {
	return &FamilySSOHandler{
		users: users, clientID: cfg.FamilySSOClientID, clientSecret: cfg.FamilySSOClientSecret,
		redirectURI: cfg.FamilySSORedirectURI, sharedSecret: []byte(cfg.FamilySSOSharedSecret),
		issuer: "erman.ai", codes: make(map[string]familySSOCode),
	}
}

func (h *FamilySSOHandler) configured() bool {
	return h.clientID != "" && h.clientSecret != "" && len(h.sharedSecret) >= 32 && h.redirectURI != ""
}

// Authorize starts the Family handoff using the already authenticated Erman session.
func (h *FamilySSOHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	if !h.configured() {
		writeError(w, http.StatusServiceUnavailable, "family SSO is not configured")
		return
	}
	q := r.URL.Query()
	if q.Get("client_id") != h.clientID || q.Get("redirect_uri") != h.redirectURI || q.Get("response_type") != "code" || !hasScope(q.Get("scope"), "openid") || !validFamilyPKCERequest(q.Get("code_challenge"), q.Get("code_challenge_method")) {
		writeError(w, http.StatusBadRequest, "invalid Family SSO authorization request")
		return
	}
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	user, err := h.users.GetByID(r.Context(), userID)
	if err != nil || user.IsBlocked || !user.EmailVerified() {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	code, err := randomFamilyCode()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create Family SSO code")
		return
	}
	h.mu.Lock()
	h.deleteExpired(time.Now())
	h.codes[code] = familySSOCode{UserID: user.ID, Email: user.Email, RedirectURI: h.redirectURI, CodeChallenge: q.Get("code_challenge"), CodeMethod: q.Get("code_challenge_method"), ExpiresAt: time.Now().Add(60 * time.Second)}
	h.mu.Unlock()
	callback, _ := url.Parse(h.redirectURI)
	params := callback.Query()
	params.Set("code", code)
	if state := q.Get("state"); state != "" {
		params.Set("state", state)
	}
	callback.RawQuery = params.Encode()
	http.Redirect(w, r, callback.String(), http.StatusFound)
}

// Token exchanges a one-time handoff code server-to-server for a Family JWT.
func (h *FamilySSOHandler) Token(w http.ResponseWriter, r *http.Request) {
	if !h.configured() {
		writeOIDCError(w, http.StatusServiceUnavailable, "family_sso_not_configured")
		return
	}
	if err := r.ParseForm(); err != nil {
		writeOIDCError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	clientID, secret, ok := r.BasicAuth()
	if !ok {
		clientID, secret = r.Form.Get("client_id"), r.Form.Get("client_secret")
	}
	if clientID != h.clientID || secret != h.clientSecret || r.Form.Get("grant_type") != "authorization_code" {
		writeOIDCError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	h.mu.Lock()
	code, exists := h.codes[r.Form.Get("code")]
	if exists {
		delete(h.codes, r.Form.Get("code"))
	}
	h.mu.Unlock()
	if !exists || time.Now().After(code.ExpiresAt) || r.Form.Get("redirect_uri") != code.RedirectURI || !validFamilyPKCE(code, r.Form.Get("code_verifier")) {
		writeOIDCError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	now := time.Now()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": h.issuer, "sub": code.UserID, "aud": "family", "email": code.Email,
		"iat": now.Unix(), "exp": now.Add(15 * time.Minute).Unix(), "token_use": "family_session",
	}).SignedString(h.sharedSecret)
	if err != nil {
		writeOIDCError(w, http.StatusInternalServerError, "server_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": 900})
}

func (h *FamilySSOHandler) deleteExpired(now time.Time) {
	for code, value := range h.codes {
		if now.After(value.ExpiresAt) {
			delete(h.codes, code)
		}
	}
}

func validFamilyPKCERequest(challenge, method string) bool {
	return challenge != "" && method == "S256"
}

func validFamilyPKCE(code familySSOCode, verifier string) bool {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:]) == code.CodeChallenge
}

func randomFamilyCode() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
