package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"gin-admin-api/internal/config"
)

func TestIssueAndParseAccessToken(t *testing.T) {
	manager := NewTokenManager(config.JWTConfig{
		Issuer: "test", Audience: "web", Secret: "12345678901234567890123456789012",
		AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour,
	})
	token, _, err := manager.IssueAccessToken(42, "session-1", 7)
	if err != nil {
		t.Fatalf("IssueAccessToken() error = %v", err)
	}
	claims, err := manager.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("ParseAccessToken() error = %v", err)
	}
	if claims.Subject != "42" || claims.SessionID != "session-1" || claims.AuthVersion != 7 {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestRejectsWrongAudience(t *testing.T) {
	issuer := NewTokenManager(config.JWTConfig{
		Issuer: "test", Audience: "web", Secret: "12345678901234567890123456789012",
		AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour,
	})
	parser := NewTokenManager(config.JWTConfig{
		Issuer: "test", Audience: "other", Secret: "12345678901234567890123456789012",
		AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour,
	})
	token, _, err := issuer.IssueAccessToken(42, "session-1", 1)
	if err != nil {
		t.Fatalf("IssueAccessToken() error = %v", err)
	}
	if _, err := parser.ParseAccessToken(token); err == nil {
		t.Fatal("ParseAccessToken() expected an error")
	}
}

func TestRejectsUnexpectedSigningMethod(t *testing.T) {
	manager := NewTokenManager(config.JWTConfig{
		Issuer: "test", Audience: "web", Secret: "12345678901234567890123456789012",
		AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour,
	})
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil || len(publicKey) == 0 {
		t.Fatalf("generate Ed25519 key: %v", err)
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, Claims{
		SessionID: "session-1", AuthVersion: 1,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "test", Subject: "42", Audience: jwt.ClaimStrings{"web"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)), IssuedAt: jwt.NewNumericDate(time.Now()),
		},
	}).SignedString(privateKey)
	if err != nil {
		t.Fatalf("sign EdDSA token: %v", err)
	}
	if _, err := manager.ParseAccessToken(token); err == nil {
		t.Fatal("ParseAccessToken() accepted an unexpected signing method")
	}
}

func TestRefreshTokenIsHashed(t *testing.T) {
	manager := NewTokenManager(config.JWTConfig{
		Issuer: "test", Audience: "web", Secret: "12345678901234567890123456789012",
		AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour,
	})
	raw, hash, _, err := manager.NewRefreshToken("session-1")
	if err != nil {
		t.Fatalf("NewRefreshToken() error = %v", err)
	}
	if raw == "" || hash == "" || raw == hash || HashRefreshToken(raw) != hash {
		t.Fatalf("raw/hash mismatch")
	}
	sessionID, err := RefreshSessionID(raw)
	if err != nil || sessionID != "session-1" {
		t.Fatalf("RefreshSessionID() = %q, %v", sessionID, err)
	}
}

func TestRefreshSessionIDRejectsMalformedTokens(t *testing.T) {
	for _, token := range []string{"", "session-only", "session.not-base64!", "a.b.c"} {
		if _, err := RefreshSessionID(token); err == nil {
			t.Errorf("RefreshSessionID(%q) expected an error", token)
		}
	}
}
