package handler

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/erman-ai/erman-ai/internal/config"
	"github.com/erman-ai/erman-ai/internal/middleware"
	"github.com/erman-ai/erman-ai/internal/model"
	"github.com/golang-jwt/jwt/v5"
)

type familySSOTestUsers struct{ user *model.User }

func (f familySSOTestUsers) GetByID(context.Context, string) (*model.User, error) { return f.user, nil }

func TestFamilySSOCodeExchangeIsOneTimeAndPKCEBound(t *testing.T) {
	verifiedAt := time.Now()
	cfg := &config.Config{
		FamilySSOClientID: "family-atlas", FamilySSOClientSecret: "client-secret",
		FamilySSORedirectURI:  "https://family.erman.ai/auth/callback",
		FamilySSOSharedSecret: "12345678901234567890123456789012",
	}
	h := NewFamilySSOHandler(familySSOTestUsers{user: &model.User{ID: "user-1", Email: "u@example.com", EmailVerifiedAt: &verifiedAt}}, cfg)
	verifier := "family-verifier"
	sum := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"client_id": {"family-atlas"}, "redirect_uri": {cfg.FamilySSORedirectURI},
		"response_type": {"code"}, "scope": {"openid"}, "state": {"state-1"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	req := httptest.NewRequest(http.MethodGet, "/authorize?"+query.Encode(), nil)
	auth := middleware.NewAuth("test-jwt-secret")
	token, err := auth.IssueToken("user-1", "user", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	rec := httptest.NewRecorder()
	auth.Required(http.HandlerFunc(h.Authorize)).ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("authorize status = %d, body=%s", rec.Code, rec.Body.String())
	}
	callback, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	code := callback.Query().Get("code")
	if code == "" || callback.Query().Get("state") != "state-1" {
		t.Fatal("missing code or state")
	}

	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {cfg.FamilySSORedirectURI}, "code_verifier": {verifier}}
	first := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(form.Encode()))
	first.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	first.SetBasicAuth("family-atlas", "client-secret")
	firstRec := httptest.NewRecorder()
	h.Token(firstRec, first)
	if firstRec.Code != http.StatusOK {
		t.Fatalf("token status = %d, body=%s", firstRec.Code, firstRec.Body.String())
	}
	var payload struct {
		AccessToken string `json:"access_token"`
	}
	if err := jsonUnmarshal(firstRec.Body.Bytes(), &payload); err != nil || payload.AccessToken == "" {
		t.Fatal("missing access token")
	}
	parsed, err := jwt.Parse(payload.AccessToken, func(token *jwt.Token) (any, error) { return []byte(cfg.FamilySSOSharedSecret), nil }, jwt.WithIssuer("erman.ai"), jwt.WithAudience("family"))
	if err != nil || !parsed.Valid {
		t.Fatalf("invalid Family token: %v", err)
	}

	second := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(form.Encode()))
	second.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	second.SetBasicAuth("family-atlas", "client-secret")
	secondRec := httptest.NewRecorder()
	h.Token(secondRec, second)
	if secondRec.Code != http.StatusBadRequest {
		t.Fatalf("replayed code status = %d", secondRec.Code)
	}
}

func jsonUnmarshal(data []byte, target any) error {
	return json.Unmarshal(data, target)
}
