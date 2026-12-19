package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"gin-admin-api/internal/config"
)

type Claims struct {
	SessionID   string `json:"sid"`
	AuthVersion uint64 `json:"auth_version,omitempty"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	issuer     string
	audience   string
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

func NewTokenManager(cfg config.JWTConfig) *TokenManager {
	return &TokenManager{
		issuer: cfg.Issuer, audience: cfg.Audience, secret: []byte(cfg.Secret),
		accessTTL: cfg.AccessTTL, refreshTTL: cfg.RefreshTTL, now: time.Now,
	}
}

func (m *TokenManager) IssueAccessToken(userID uint64, sessionID string, authVersion uint64) (string, time.Time, error) {
	now := m.now().UTC()
	expiresAt := now.Add(m.accessTTL)
	claims := Claims{
		SessionID: sessionID, AuthVersion: authVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: m.issuer, Subject: strconv.FormatUint(userID, 10), Audience: jwt.ClaimStrings{m.audience},
			ExpiresAt: jwt.NewNumericDate(expiresAt), IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now), ID: randomID(),
		},
	}
	if claims.ID == "" {
		return "", time.Time{}, errors.New("generate access token identifier")
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	return token, expiresAt, err
}

func (m *TokenManager) ParseAccessToken(raw string) (Claims, error) {
	claims := Claims{}
	token, err := jwt.ParseWithClaims(raw, &claims,
		func(token *jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer), jwt.WithAudience(m.audience),
		jwt.WithExpirationRequired(), jwt.WithLeeway(30*time.Second),
	)
	if err != nil || token == nil || !token.Valid {
		return Claims{}, errors.New("invalid access token")
	}
	if claims.SessionID == "" || claims.Subject == "" || claims.IssuedAt == nil {
		return Claims{}, errors.New("incomplete access token")
	}
	return claims, nil
}

func (m *TokenManager) NewRefreshToken(sessionID string) (raw, hash string, expiresAt time.Time, err error) {
	if sessionID == "" || strings.Contains(sessionID, ".") {
		return "", "", time.Time{}, errors.New("invalid session id")
	}
	bytes := make([]byte, 32)
	if _, err = rand.Read(bytes); err != nil {
		return "", "", time.Time{}, fmt.Errorf("generate refresh token: %w", err)
	}
	raw = sessionID + "." + base64.RawURLEncoding.EncodeToString(bytes)
	return raw, HashRefreshToken(raw), m.now().UTC().Add(m.refreshTTL), nil
}

func RefreshSessionID(raw string) (string, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", errors.New("invalid refresh token")
	}
	if decoded, err := base64.RawURLEncoding.DecodeString(parts[1]); err != nil || len(decoded) != 32 {
		return "", errors.New("invalid refresh token")
	}
	return parts[0], nil
}

func HashRefreshToken(raw string) string {
	digest := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(digest[:])
}

func randomID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return ""
	}
	return hex.EncodeToString(bytes)
}
