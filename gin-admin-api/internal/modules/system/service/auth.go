package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	platformauth "gin-admin-api/internal/platform/auth"
	"gin-admin-api/internal/platform/authz"
)

var (
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrAccountUnavailable = errors.New("account is unavailable")
	ErrSessionInvalid     = errors.New("session is invalid")
	ErrSessionUnavailable = errors.New("session service unavailable")
	ErrCurrentPassword    = errors.New("current password is incorrect")
	ErrProfileInvalid     = errors.New("profile input is invalid")
)

type AdminSessionStore interface {
	Put(context.Context, string, uint64, time.Duration) error
	Exists(context.Context, string, uint64) (bool, error)
	Delete(context.Context, string) error
}

type AdminAuthService struct {
	repository *repository.Repository
	tokens     *platformauth.TokenManager
	config     config.AdminAuthConfig
	sessions   AdminSessionStore
	now        func() time.Time
}

type ClientInfo struct {
	IPAddress string
	UserAgent string
	Device    string
}

type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	ExpiresAt    time.Time `json:"expires_at"`
	ExpiresIn    int64     `json:"expires_in"`
}

type UserSummary struct {
	ID           uint64            `json:"id"`
	Username     string            `json:"username"`
	Nickname     string            `json:"nickname"`
	Avatar       string            `json:"avatar"`
	Gender       string            `json:"gender"`
	Phone        string            `json:"phone"`
	Email        string            `json:"email"`
	Department   DepartmentSummary `json:"department"`
	Roles        []RoleSummary     `json:"roles"`
	Jobs         []JobSummary      `json:"jobs"`
	Role         string            `json:"role"`
	RoleName     string            `json:"roleName"`
	SuperAdmin   bool              `json:"super_admin"`
	MustChangePW bool              `json:"must_change_password"`
	AuthVersion  uint64            `json:"auth_version"`
}

type DepartmentSummary struct {
	ID   uint64 `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type RoleSummary struct {
	ID    uint64 `json:"id"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	Level uint32 `json:"level"`
}

type JobSummary struct {
	ID   uint64 `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type Bootstrap struct {
	Token       string      `json:"token"`
	Tokens      TokenPair   `json:"tokens"`
	User        UserSummary `json:"user"`
	Permissions []string    `json:"permissions"`
	Menus       []MenuItem  `json:"menus"`
}

type AdminPrincipal struct {
	User      model.User
	SessionID string
}

func NewAdminAuthService(repo *repository.Repository, tokens *platformauth.TokenManager, cfg config.AdminAuthConfig, stores ...AdminSessionStore) *AdminAuthService {
	var store AdminSessionStore
	if len(stores) > 0 {
		store = stores[0]
	}
	return &AdminAuthService{repository: repo, tokens: tokens, config: cfg, sessions: store, now: time.Now}
}

func (s *AdminAuthService) Login(ctx context.Context, username, password string, client ClientInfo) (Bootstrap, error) {
	if s.sessions == nil {
		return Bootstrap{}, ErrSessionUnavailable
	}
	username = strings.TrimSpace(username)
	user, err := s.repository.UserByUsername(ctx, username)
	if err != nil {
		_ = s.recordLogin(ctx, nil, username, client, false, "invalid credentials")
		if !errors.Is(err, repository.ErrNotFound) {
			return Bootstrap{}, ErrSessionUnavailable
		}
		return Bootstrap{}, ErrInvalidCredentials
	}
	if authz.Revision(ctx) != 0 {
		dept, err := s.repository.DepartmentByID(ctx, user.PrimaryDepartmentID)
		if err != nil {
			return Bootstrap{}, sessionLookupError(err)
		}
		if dept.Status != model.StatusEnabled {
			return Bootstrap{}, ErrSessionInvalid
		}
	}
	now := s.now().UTC()
	if user.Status != model.UserStatusActive || (user.LockedUntil != nil && user.LockedUntil.After(now)) {
		_ = s.recordLogin(ctx, &user.ID, username, client, false, "account unavailable")
		return Bootstrap{}, ErrAccountUnavailable
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		_ = s.repository.RecordFailedLogin(ctx, user.ID, s.config.MaxLoginAttempts, s.config.LockoutDuration, now)
		_ = s.recordLogin(ctx, &user.ID, username, client, false, "invalid credentials")
		return Bootstrap{}, ErrInvalidCredentials
	}
	user.FailedLoginCount = 0
	user.LockedUntil = nil
	user.LastLoginAt = &now

	sessionID, familyID := newIdentifier(), newIdentifier()
	if sessionID == "" || familyID == "" {
		return Bootstrap{}, errors.New("generate session identifier")
	}
	refreshToken, refreshHash, refreshExpiresAt, err := s.tokens.NewRefreshToken(sessionID)
	if err != nil {
		return Bootstrap{}, err
	}
	session := model.Session{
		ID: sessionID, FamilyID: familyID, UserID: user.ID, RefreshTokenHash: refreshHash,
		AuthVersion: user.AuthVersion, Device: client.Device, IPAddress: client.IPAddress,
		UserAgent: client.UserAgent, ExpiresAt: refreshExpiresAt, LastSeenAt: now,
	}
	if err := s.repository.CompleteLogin(ctx, user, &session, s.now); err != nil {
		if errors.Is(err, repository.ErrActorExpired) || errors.Is(err, repository.ErrNotFound) {
			return Bootstrap{}, ErrAccountUnavailable
		}
		return Bootstrap{}, ErrSessionUnavailable
	}
	if s.sessions != nil {
		if err := s.sessions.Put(ctx, session.ID, user.ID, time.Until(session.ExpiresAt)); err != nil {
			_ = s.repository.RevokeSession(ctx, session.ID)
			return Bootstrap{}, ErrSessionUnavailable
		}
	}
	accessToken, accessExpiresAt, err := s.tokens.IssueAccessToken(user.ID, sessionID, user.AuthVersion)
	if err != nil {
		_ = s.repository.RevokeSession(ctx, sessionID)
		return Bootstrap{}, err
	}
	bootstrap, err := s.bootstrap(ctx, user)
	if err != nil {
		_ = s.repository.RevokeSession(ctx, sessionID)
		return Bootstrap{}, err
	}
	bootstrap.Token = accessToken
	bootstrap.Tokens = TokenPair{
		AccessToken: accessToken, RefreshToken: refreshToken, TokenType: "Bearer", ExpiresAt: accessExpiresAt,
		ExpiresIn: int64(time.Until(accessExpiresAt).Seconds()),
	}
	_ = s.recordLogin(ctx, &user.ID, username, client, true, "login succeeded")
	return bootstrap, nil
}

func sessionLookupError(err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return ErrSessionInvalid
	}
	return ErrSessionUnavailable
}

func (s *AdminAuthService) checkCache(ctx context.Context, session model.Session) error {
	if s.sessions == nil {
		return nil
	} // test-only without a configured store
	exists, err := s.sessions.Exists(ctx, session.ID, session.UserID)
	if err != nil {
		return ErrSessionUnavailable
	}
	if !exists {
		return ErrSessionInvalid
	}
	return nil
}

func (s *AdminAuthService) Authenticate(ctx context.Context, rawToken string, background ...bool) (AdminPrincipal, error) {
	claims, err := s.tokens.ParseAccessToken(rawToken)
	if err != nil {
		return AdminPrincipal{}, ErrSessionInvalid
	}
	userID, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil {
		return AdminPrincipal{}, ErrSessionInvalid
	}
	user, err := s.repository.UserByID(ctx, userID)
	if err != nil {
		return AdminPrincipal{}, sessionLookupError(err)
	}
	if user.Status != model.UserStatusActive || user.AuthVersion != claims.AuthVersion {
		return AdminPrincipal{}, ErrSessionInvalid
	}
	if authz.Revision(ctx) != 0 {
		dept, err := s.repository.DepartmentByID(ctx, user.PrimaryDepartmentID)
		if err != nil {
			return AdminPrincipal{}, sessionLookupError(err)
		}
		if dept.Status != model.StatusEnabled {
			return AdminPrincipal{}, ErrSessionInvalid
		}
	}
	session, err := s.repository.SessionByID(ctx, claims.SessionID)
	if err != nil {
		return AdminPrincipal{}, sessionLookupError(err)
	}
	now := s.now().UTC()
	if session.UserID != user.ID || session.AuthVersion != user.AuthVersion || !s.repository.SessionActive(session, now) {
		return AdminPrincipal{}, ErrSessionInvalid
	}
	if err := s.checkCache(ctx, session); err != nil {
		return AdminPrincipal{}, err
	}
	if err := s.repository.TouchSession(ctx, session.ID, s.now, len(background) > 0 && background[0]); err != nil {
		return AdminPrincipal{}, sessionLookupError(err)
	}
	return AdminPrincipal{User: user, SessionID: session.ID}, nil
}

func (s *AdminAuthService) Refresh(ctx context.Context, rawRefreshToken string) (TokenPair, error) {
	sessionID, err := platformauth.RefreshSessionID(rawRefreshToken)
	if err != nil {
		return TokenPair{}, ErrSessionInvalid
	}
	oldHash := platformauth.HashRefreshToken(rawRefreshToken)
	session, err := s.repository.SessionByID(ctx, sessionID)
	if err != nil {
		return TokenPair{}, sessionLookupError(err)
	}
	if !s.repository.SessionActive(session, s.now().UTC()) {
		return TokenPair{}, ErrSessionInvalid
	}
	if err := s.checkCache(ctx, session); err != nil {
		return TokenPair{}, err
	}
	if subtle.ConstantTimeCompare([]byte(session.RefreshTokenHash), []byte(oldHash)) != 1 {
		if err := s.Logout(ctx, session.ID); err != nil {
			return TokenPair{}, ErrSessionUnavailable
		}
		return TokenPair{}, ErrSessionInvalid
	}
	user, err := s.repository.UserByID(ctx, session.UserID)
	if err != nil {
		return TokenPair{}, sessionLookupError(err)
	}
	if user.Status != model.UserStatusActive || user.AuthVersion != session.AuthVersion {
		return TokenPair{}, ErrSessionInvalid
	}
	if authz.Revision(ctx) != 0 {
		dept, err := s.repository.DepartmentByID(ctx, user.PrimaryDepartmentID)
		if err != nil {
			return TokenPair{}, sessionLookupError(err)
		}
		if dept.Status != model.StatusEnabled {
			return TokenPair{}, ErrSessionInvalid
		}
	}
	refreshToken, newHash, _, err := s.tokens.NewRefreshToken(session.ID)
	if err != nil {
		return TokenPair{}, ErrSessionUnavailable
	}
	accessToken, accessExpiresAt, err := s.tokens.IssueAccessToken(user.ID, session.ID, user.AuthVersion)
	if err != nil {
		return TokenPair{}, ErrSessionUnavailable
	}
	if err := s.repository.RotateSession(ctx, session.ID, oldHash, newHash, s.now); err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return TokenPair{}, ErrSessionUnavailable
		}
		if err := s.Logout(ctx, session.ID); err != nil {
			return TokenPair{}, ErrSessionUnavailable
		}
		return TokenPair{}, ErrSessionInvalid
	}
	return TokenPair{AccessToken: accessToken, RefreshToken: refreshToken, TokenType: "Bearer", ExpiresAt: accessExpiresAt, ExpiresIn: int64(time.Until(accessExpiresAt).Seconds())}, nil
}

func (s *AdminAuthService) Logout(ctx context.Context, sessionID string) error {
	if err := s.repository.RevokeSession(ctx, sessionID); err != nil {
		return err
	}
	if s.sessions == nil {
		return ErrSessionUnavailable
	}
	return s.sessions.Delete(ctx, sessionID)
}

func (s *AdminAuthService) Current(ctx context.Context, user model.User) (Bootstrap, error) {
	return s.bootstrap(ctx, user)
}

func (s *AdminAuthService) UpdateProfile(ctx context.Context, userID uint64, nickname, gender, phone, email, avatar string) error {
	if !localRoute(avatar) {
		return ErrProfileInvalid
	}
	gender = strings.TrimSpace(gender)
	if gender != "" {
		enabled, err := s.repository.DictionaryValueEnabled(ctx, "sys_user_gender", gender)
		if err != nil {
			return err
		}
		if !enabled {
			return ErrProfileInvalid
		}
	}
	return s.repository.UpdateProfile(ctx, userID, strings.TrimSpace(nickname), gender, strings.TrimSpace(phone), strings.TrimSpace(email), strings.TrimSpace(avatar))
}

var ErrPasswordPolicy = errors.New("invalid new password")
var ErrPasswordReused = errors.New("new password must differ from current password")

func (s *AdminAuthService) ChangePassword(ctx context.Context, user model.User, currentPassword, newPassword string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)); err != nil {
		if !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return err
		}
		return ErrCurrentPassword
	}
	if err := ValidatePassword(newPassword, s.config.PasswordMinLen); err != nil {
		return ErrPasswordPolicy
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(newPassword)) == nil {
		return ErrPasswordReused
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repository.UpdatePassword(ctx, user.ID, string(hash))
}

func ValidatePassword(password string, minimum int) error {
	if len(password) > 72 {
		return errors.New("password must not exceed 72 UTF-8 bytes")
	}
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < minimum {
		return fmt.Errorf("password must contain at least %d characters", minimum)
	}
	var hasLetter, hasDigit bool
	for _, character := range password {
		switch {
		case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z':
			hasLetter = true
		case character >= '0' && character <= '9':
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return errors.New("password must contain letters and digits")
	}
	return nil
}

func (s *AdminAuthService) bootstrap(ctx context.Context, user model.User) (Bootstrap, error) {
	department, err := s.repository.DepartmentByID(ctx, user.PrimaryDepartmentID)
	if err != nil {
		return Bootstrap{}, err
	}
	roles, err := s.repository.RolesByUserID(ctx, user.ID)
	if err != nil {
		return Bootstrap{}, err
	}
	jobs, err := s.repository.JobsByUserID(ctx, user.ID)
	if err != nil {
		return Bootstrap{}, err
	}
	nodes, err := s.repository.PermissionNodesForUser(ctx, user.ID, user.IsSuperAdmin)
	if err != nil {
		return Bootstrap{}, err
	}
	menus, err := BuildMenus(nodes)
	if err != nil {
		return Bootstrap{}, err
	}
	roleSummaries := make([]RoleSummary, 0, len(roles))
	for _, role := range roles {
		roleSummaries = append(roleSummaries, RoleSummary{ID: role.ID, Code: role.Code, Name: role.Name, Level: role.Level})
	}
	jobSummaries := make([]JobSummary, 0, len(jobs))
	for _, job := range jobs {
		jobSummaries = append(jobSummaries, JobSummary{ID: job.ID, Code: job.Code, Name: job.Name})
	}
	primaryRole, primaryRoleName := "", ""
	if len(roleSummaries) > 0 {
		primaryRole, primaryRoleName = roleSummaries[0].Code, roleSummaries[0].Name
	}
	return Bootstrap{
		User: UserSummary{
			ID: user.ID, Username: user.Username, Nickname: user.Nickname, Avatar: user.Avatar, Gender: user.Gender,
			Phone: user.Phone, Email: user.Email, Department: DepartmentSummary{ID: department.ID, Code: department.Code, Name: department.Name},
			Roles: roleSummaries, Jobs: jobSummaries, Role: primaryRole, RoleName: primaryRoleName,
			SuperAdmin: user.IsSuperAdmin, MustChangePW: user.MustChangePassword, AuthVersion: user.AuthVersion,
		},
		Permissions: Permissions(nodes, user.IsSuperAdmin), Menus: menus,
	}, nil
}

func (s *AdminAuthService) recordLogin(ctx context.Context, userID *uint64, username string, client ClientInfo, succeeded bool, message string) error {
	status := "FAILED"
	if succeeded {
		status = "SUCCESS"
	}
	return s.repository.CreateLoginLog(ctx, &model.LoginLog{
		UserID: userID, Username: username, IPAddress: client.IPAddress, Device: client.Device, Status: status, Message: message,
	})
}

func newIdentifier() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return ""
	}
	encoded := hex.EncodeToString(bytes)
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}
