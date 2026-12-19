// Package member implements the customer-facing security realm, without
// persisting device sessions in SQL or inheriting staff roles/permissions.
package member

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/platform/auth"
)

const (
	Active   = "ACTIVE"
	Disabled = "DISABLED"
)

var (
	ErrInvalid     = errors.New("member credentials or session invalid")
	ErrUnavailable = errors.New("member authentication unavailable")
	ErrRateLimited = errors.New("too many member login attempts")
)

type Account struct {
	ID           uint64    `gorm:"primaryKey" json:"id"`
	Username     string    `gorm:"size:64;uniqueIndex;not null" json:"username"`
	PasswordHash string    `gorm:"size:255;not null" json:"-"`
	Status       string    `gorm:"size:16;not null" json:"status"`
	CreatedAt    time.Time `json:"-"`
	UpdatedAt    time.Time `json:"-"`
}

func (Account) TableName() string { return "app_members" }

type Sessions interface {
	Put(context.Context, uint64, string, string, time.Duration) (bool, error)
	Exists(context.Context, uint64, string) (bool, error)
	Rotate(context.Context, uint64, string, string, string, time.Duration) (bool, error)
	Delete(context.Context, uint64, string) error
	DeleteAll(context.Context, uint64) error
	AllowLogin(context.Context, string, int, time.Duration) (bool, error)
}
type Service struct {
	db       *gorm.DB
	tokens   *auth.TokenManager
	sessions Sessions
	ttl      time.Duration
	// Use the same password-check cost for missing and existing users.
	dummyHash []byte
}
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	ExpiresAt    time.Time `json:"expires_at"`
	ExpiresIn    int64     `json:"expires_in"`
}
type Principal struct {
	MemberID  uint64
	SessionID string
}

func NewService(db *gorm.DB, tokens *auth.TokenManager, sessions Sessions, cfg config.JWTConfig) (*Service, error) {
	dummy, e := bcrypt.GenerateFromPassword([]byte("unused-member-password"), bcrypt.DefaultCost)
	if e != nil {
		return nil, e
	}
	return &Service{db: db, tokens: tokens, sessions: sessions, ttl: cfg.RefreshTTL, dummyHash: dummy}, nil
}
func normalize(username string) string { return strings.ToLower(strings.TrimSpace(username)) }

// CreateAccount is a trusted server-side provisioning hook. There is no
// public registration endpoint or administrator permission implied.
func CreateAccount(ctx context.Context, db *gorm.DB, username, password string) (Account, error) {
	username = normalize(username)
	if len(username) < 2 || len(username) > 64 || len(password) < 10 || len(password) > 72 {
		return Account{}, errors.New("invalid member account input")
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if e != nil {
		return Account{}, e
	}
	account := Account{Username: username, PasswordHash: string(hash), Status: Active}
	e = db.WithContext(ctx).Create(&account).Error
	return account, e
}
func dbError(e error) error {
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return ErrInvalid
	}
	return ErrUnavailable
}
func (s *Service) withAccount(ctx context.Context, uid uint64, fn func(*gorm.DB, Account) error) error {
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var a Account
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", uid).First(&a).Error; e != nil {
			return dbError(e)
		}
		return fn(tx, a)
	})
	if e == nil || errors.Is(e, ErrInvalid) || errors.Is(e, ErrUnavailable) {
		return e
	}
	return ErrUnavailable
}
func (s *Service) issue(uid uint64, id string) (TokenPair, string, error) {
	refresh, hash, _, e := s.tokens.NewRefreshToken(strconv.FormatUint(uid, 10) + ":" + id)
	if e != nil {
		return TokenPair{}, "", ErrUnavailable
	}
	access, exp, e := s.tokens.IssueAccessToken(uid, id, 0)
	if e != nil {
		return TokenPair{}, "", ErrUnavailable
	}
	return TokenPair{access, refresh, "Bearer", exp, int64(time.Until(exp).Seconds())}, hash, nil
}
func (s *Service) Login(ctx context.Context, username, password, ip string) (result TokenPair, err error) {
	username = normalize(username)
	if len(username) < 2 || len(username) > 64 || len(password) < 1 || len(password) > 72 {
		return result, ErrInvalid
	}
	// IP and account scoped fixed windows, using opaque identifiers in Redis.
	for _, rule := range []struct {
		scope string
		limit int
	}{{"ip:" + ip, 60}, {"account:" + username, 10}} {
		digest := sha256.Sum256([]byte(rule.scope))
		allowed, e := s.sessions.AllowLogin(ctx, hex.EncodeToString(digest[:]), rule.limit, time.Minute)
		if e != nil {
			return result, ErrUnavailable
		}
		if !allowed {
			return result, ErrRateLimited
		}
	}
	var a Account
	e := s.db.WithContext(ctx).Where("username = ?", username).First(&a).Error
	if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
		return result, ErrUnavailable
	}
	digest := s.dummyHash
	if e == nil {
		digest = []byte(a.PasswordHash)
	}
	matched := bcrypt.CompareHashAndPassword(digest, []byte(password)) == nil
	if e != nil || !matched || a.Status != Active {
		return result, ErrInvalid
	}
	// Serialize issue/rotation with disabling and enabling the account.
	err = s.withAccount(ctx, a.ID, func(_ *gorm.DB, locked Account) error {
		if locked.Status != Active || locked.PasswordHash != a.PasswordHash {
			return ErrInvalid
		}
		var random [16]byte
		if _, e := rand.Read(random[:]); e != nil {
			return ErrUnavailable
		}
		id := hex.EncodeToString(random[:])
		pair, hash, e := s.issue(locked.ID, id)
		if e != nil {
			return e
		}
		ok, e := s.sessions.Put(ctx, locked.ID, id, hash, s.ttl)
		if e != nil || !ok {
			return ErrUnavailable
		}
		result = pair
		return nil
	})
	if err != nil {
		return TokenPair{}, err
	}
	return result, nil
}
func validID(id string) bool {
	b, e := hex.DecodeString(id)
	return e == nil && len(b) == 16 && id == strings.ToLower(id)
}
func parseRefresh(raw string) (uint64, string, error) {
	key, e := auth.RefreshSessionID(raw)
	if e != nil {
		return 0, "", ErrInvalid
	}
	u, id, ok := strings.Cut(key, ":")
	uid, e := strconv.ParseUint(u, 10, 64)
	if !ok || e != nil || uid == 0 || !validID(id) || strconv.FormatUint(uid, 10) != u {
		return 0, "", ErrInvalid
	}
	return uid, id, nil
}
func (s *Service) Authenticate(ctx context.Context, raw string) (Principal, error) {
	claims, e := s.tokens.ParseAccessToken(raw)
	if e != nil || !validID(claims.SessionID) || claims.AuthVersion != 0 {
		return Principal{}, ErrInvalid
	}
	uid, e := strconv.ParseUint(claims.Subject, 10, 64)
	if e != nil || uid == 0 {
		return Principal{}, ErrInvalid
	}
	var a Account
	if e := s.db.WithContext(ctx).Where("id = ?", uid).First(&a).Error; e != nil {
		return Principal{}, dbError(e)
	}
	if a.Status != Active {
		return Principal{}, ErrInvalid
	}
	ok, e := s.sessions.Exists(ctx, uid, claims.SessionID)
	if e != nil {
		return Principal{}, ErrUnavailable
	}
	if !ok {
		return Principal{}, ErrInvalid
	}
	return Principal{uid, claims.SessionID}, nil
}
func (s *Service) Refresh(ctx context.Context, raw string) (TokenPair, error) {
	uid, id, e := parseRefresh(raw)
	if e != nil {
		return TokenPair{}, e
	}
	var result TokenPair
	e = s.withAccount(ctx, uid, func(_ *gorm.DB, a Account) error {
		if a.Status != Active {
			return ErrInvalid
		}
		pair, hash, e := s.issue(uid, id)
		if e != nil {
			return e
		}
		ok, e := s.sessions.Rotate(ctx, uid, id, auth.HashRefreshToken(raw), hash, s.ttl)
		if e != nil {
			return ErrUnavailable
		}
		if !ok {
			return ErrInvalid
		}
		result = pair
		return nil
	})
	if e != nil {
		return TokenPair{}, e
	}
	return result, nil
}
func (s *Service) Logout(ctx context.Context, p Principal) error {
	if p.MemberID == 0 || !validID(p.SessionID) {
		return ErrInvalid
	}
	if e := s.sessions.Delete(ctx, p.MemberID, p.SessionID); e != nil {
		return ErrUnavailable
	}
	return nil
}

// SetStatus is a trusted server-side hook, not a public API. All account
// status changes must go through it. A failed Redis cleanup still commits
// DISABLED; enabling requires successful cleanup before changing the status.
func (s *Service) SetStatus(ctx context.Context, uid uint64, status string) error {
	if status != Active && status != Disabled {
		return errors.New("invalid member status")
	}
	cleanupFailed := false
	err := s.withAccount(ctx, uid, func(tx *gorm.DB, a Account) error {
		if status == Active && a.Status == Active {
			return nil
		}
		if status == Disabled {
			if e := tx.Model(&a).Update("status", Disabled).Error; e != nil {
				return ErrUnavailable
			}
			if e := s.sessions.DeleteAll(ctx, uid); e != nil {
				cleanupFailed = true
			}
			return nil
		}
		if e := s.sessions.DeleteAll(ctx, uid); e != nil {
			return ErrUnavailable
		}
		return tx.Model(&a).Update("status", Active).Error
	})
	if err != nil {
		return err
	}
	if cleanupFailed {
		return ErrUnavailable
	}
	return nil
}
