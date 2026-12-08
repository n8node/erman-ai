package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestMediaFilePath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "media")
	tests := []struct {
		name string
		key  string
		want bool
	}{
		{name: "nested key", key: "legacy/scan/photo.jpg", want: true},
		{name: "parent traversal", key: "../secret.txt", want: false},
		{name: "nested traversal", key: "legacy/../../secret.txt", want: false},
		{name: "absolute path", key: filepath.Join(string(filepath.Separator), "secret.txt"), want: false},
		{name: "empty key", key: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := mediaFilePath(root, tt.key)
			if (err == nil) != tt.want {
				t.Fatalf("mediaFilePath(%q) error=%v, want allowed=%t", tt.key, err, tt.want)
			}
		})
	}
}

func TestBearerToken(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "valid", header: "Bearer token-value", want: "token-value"},
		{name: "case insensitive scheme", header: "bearer token-value", want: "token-value"},
		{name: "missing token", header: "Bearer", want: ""},
		{name: "extra parts", header: "Bearer token extra", want: ""},
		{name: "wrong scheme", header: "Basic token-value", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := bearerToken(tt.header); got != tt.want {
				t.Fatalf("bearerToken(%q) = %q, want %q", tt.header, got, tt.want)
			}
		})
	}
}

func TestParseFamilyToken(t *testing.T) {
	secret := []byte("test-family-session-secret")
	now := time.Now()
	valid := jwt.NewWithClaims(jwt.SigningMethodHS256, &familyClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "erman.ai",
			Subject:   "user-1",
			Audience:  jwt.ClaimStrings{"family"},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
	})
	raw, err := valid.SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := parseFamilyToken(raw, secret)
	if err != nil || claims.Subject != "user-1" {
		t.Fatalf("valid token rejected: claims=%v err=%v", claims, err)
	}

	invalidCases := []struct {
		name   string
		issuer string
		aud    string
		method jwt.SigningMethod
		exp    time.Time
	}{
		{name: "wrong issuer", issuer: "other.example", aud: "family", method: jwt.SigningMethodHS256, exp: now.Add(time.Minute)},
		{name: "wrong audience", issuer: "erman.ai", aud: "other", method: jwt.SigningMethodHS256, exp: now.Add(time.Minute)},
		{name: "expired", issuer: "erman.ai", aud: "family", method: jwt.SigningMethodHS256, exp: now.Add(-time.Minute)},
		{name: "wrong algorithm", issuer: "erman.ai", aud: "family", method: jwt.SigningMethodHS384, exp: now.Add(time.Minute)},
	}
	for _, tt := range invalidCases {
		t.Run(tt.name, func(t *testing.T) {
			token := jwt.NewWithClaims(tt.method, &familyClaims{RegisteredClaims: jwt.RegisteredClaims{
				Issuer: tt.issuer, Subject: "user-1", Audience: jwt.ClaimStrings{tt.aud},
				ExpiresAt: jwt.NewNumericDate(tt.exp),
			}})
			raw, err := token.SignedString(secret)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parseFamilyToken(raw, secret); err == nil {
				t.Fatal("invalid token was accepted")
			}
		})
	}
}
