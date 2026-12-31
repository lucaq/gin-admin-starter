package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	mysql "github.com/go-sql-driver/mysql"
)

type Config struct {
	JobsEnabled                             bool
	TaskWrites, TaskExamples, TaskScheduler bool
	TaskZone                                string
	App                                     AppConfig
	Database                                DatabaseConfig
	Redis                                   RedisConfig
	Admin                                   AdminConfig
	MemberJWT                               JWTConfig
}

func (c Config) DatabaseDSNForMigration() string {
	if strings.Contains(c.Database.DSN, "multiStatements=") {
		return c.Database.DSN
	}
	separator := "?"
	if strings.Contains(c.Database.DSN, "?") {
		separator = "&"
	}
	return c.Database.DSN + separator + "multiStatements=true"
}

type AppConfig struct {
	Name              string
	Environment       string
	HTTPAddr          string
	ShutdownTimeout   time.Duration
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	MaxHeaderBytes    int
	TrustedProxies    []string
	AllowedOrigins    []string
}

type DatabaseConfig struct {
	DSN             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

type RedisConfig struct {
	Addr      string
	Username  string
	Password  string
	DB        int
	KeyPrefix string
}

type JWTConfig struct {
	Issuer     string
	Audience   string
	Secret     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// AdminConfig is the security realm for back-office employees. Member JWT has independent configuration.
type AdminConfig struct {
	JWT     JWTConfig
	Auth    AdminAuthConfig
	Captcha AdminCaptchaConfig
}

type AdminAuthConfig struct {
	MaxLoginAttempts int
	LockoutDuration  time.Duration
	PasswordMinLen   int
	SessionIdleTTL   time.Duration
	SessionMaxTTL    time.Duration
}

type AdminCaptchaConfig struct {
	TTL time.Duration
}

func defaultsFromEnv() Config {
	cfg := Config{
		App: AppConfig{
			Name:              env("APP_NAME", "Gin Admin API"),
			Environment:       env("APP_ENV", "development"),
			HTTPAddr:          env("APP_HTTP_ADDR", "127.0.0.1:8080"),
			ShutdownTimeout:   duration("APP_SHUTDOWN_TIMEOUT", 10*time.Second),
			ReadHeaderTimeout: duration("APP_READ_HEADER_TIMEOUT", 5*time.Second),
			ReadTimeout:       duration("APP_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:      duration("APP_WRITE_TIMEOUT", 30*time.Second),
			IdleTimeout:       duration("APP_IDLE_TIMEOUT", 60*time.Second),
			MaxHeaderBytes:    integer("APP_MAX_HEADER_BYTES", 1<<20),
			TrustedProxies:    list("APP_TRUSTED_PROXIES", []string{"127.0.0.1", "::1"}),
			AllowedOrigins:    list("APP_CORS_ALLOWED_ORIGINS", []string{"http://127.0.0.1:5173", "http://localhost:5173"}),
		},
		Database: DatabaseConfig{
			DSN:             env("DB_DSN", "gin_admin:gin_admin@tcp(127.0.0.1:3306)/gin_admin?charset=utf8mb4&parseTime=true&loc=UTC"),
			MaxOpenConns:    integer("DB_MAX_OPEN_CONNS", 50),
			MaxIdleConns:    integer("DB_MAX_IDLE_CONNS", 10),
			ConnMaxLifetime: duration("DB_CONN_MAX_LIFETIME", 30*time.Minute),
			ConnMaxIdleTime: duration("DB_CONN_MAX_IDLE_TIME", 5*time.Minute),
		},
		Redis: RedisConfig{
			Addr:      env("REDIS_ADDR", "127.0.0.1:6379"),
			Username:  env("REDIS_USERNAME", ""),
			Password:  env("REDIS_PASSWORD", ""),
			DB:        integer("REDIS_DB", 0),
			KeyPrefix: env("REDIS_KEY_PREFIX", "gin_admin:"),
		},
		Admin: AdminConfig{
			JWT: JWTConfig{
				Issuer:     envWithLegacy("ADMIN_JWT_ISSUER", "JWT_ISSUER", "gin-admin-api"),
				Audience:   envWithLegacy("ADMIN_JWT_AUDIENCE", "JWT_AUDIENCE", "gin-admin-api-admin"),
				Secret:     envWithLegacy("ADMIN_JWT_SECRET", "JWT_SECRET", ""),
				AccessTTL:  durationWithLegacy("ADMIN_JWT_ACCESS_TTL", "JWT_ACCESS_TTL", 15*time.Minute),
				RefreshTTL: durationWithLegacy("ADMIN_JWT_REFRESH_TTL", "JWT_REFRESH_TTL", 24*time.Hour),
			},
			Auth: AdminAuthConfig{
				MaxLoginAttempts: integerWithLegacy("ADMIN_AUTH_MAX_LOGIN_ATTEMPTS", "AUTH_MAX_LOGIN_ATTEMPTS", 5),
				LockoutDuration:  durationWithLegacy("ADMIN_AUTH_LOCKOUT_DURATION", "AUTH_LOCKOUT_DURATION", 15*time.Minute),
				SessionIdleTTL:   duration("ADMIN_AUTH_SESSION_IDLE_TTL", 30*time.Minute),
				PasswordMinLen:   integerWithLegacy("ADMIN_AUTH_PASSWORD_MIN_LENGTH", "AUTH_PASSWORD_MIN_LENGTH", 10),
			},
			Captcha: AdminCaptchaConfig{TTL: duration("ADMIN_CAPTCHA_TTL", 2*time.Minute)},
		},
		MemberJWT: JWTConfig{
			Issuer:     env("MEMBER_JWT_ISSUER", "gin-admin-api"),
			Audience:   env("MEMBER_JWT_AUDIENCE", "gin-admin-api-member"),
			Secret:     env("MEMBER_JWT_SECRET", ""),
			AccessTTL:  duration("MEMBER_JWT_ACCESS_TTL", time.Hour),
			RefreshTTL: duration("MEMBER_JWT_REFRESH_TTL", 90*24*time.Hour),
		},
	}
	cfg.Admin.Auth.SessionMaxTTL = cfg.Admin.JWT.RefreshTTL
	return cfg
}
func Load() (Config, error) {
	cfg := defaultsFromEnv()
	enabled, err := flagValue("JOBS_ENABLED")
	cfg.JobsEnabled = enabled
	writes, e1 := flagValue("TASK_CENTER_WRITES")
	examples, e2 := flagValue("WORKER_EXAMPLES_ENABLED")
	plans, e3 := flagValue("SCHEDULER_ENABLED")
	cfg.TaskWrites, cfg.TaskExamples, cfg.TaskScheduler = writes, examples, plans
	cfg.TaskZone = env("SCHEDULER_TIMEZONE", "UTC")
	return cfg, errors.Join(err, e1, e2, e3, cfg.Validate())
}

func (c Config) Validate() error {
	var errs []error
	errs = append(errs, c.validateResources())
	if c.App.HTTPAddr == "" {
		errs = append(errs, errors.New("APP_HTTP_ADDR must not be empty"))
	}
	if c.App.ShutdownTimeout <= 0 || c.App.ReadHeaderTimeout <= 0 || c.App.IdleTimeout <= 0 {
		errs = append(errs, errors.New("HTTP and shutdown timeouts must be positive"))
	}
	if c.App.MaxHeaderBytes <= 0 {
		errs = append(errs, errors.New("APP_MAX_HEADER_BYTES must be positive"))
	}
	for _, origin := range c.App.AllowedOrigins {
		if origin == "*" {
			errs = append(errs, errors.New("wildcard CORS origin is not allowed"))
			continue
		}
		parsed, err := url.ParseRequestURI(origin)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			errs = append(errs, fmt.Errorf("invalid CORS origin %q", origin))
		}
	}
	if c.Admin.JWT.Issuer == "" || c.Admin.JWT.Audience == "" {
		errs = append(errs, errors.New("admin JWT issuer and audience must not be empty"))
	}
	if len(c.Admin.JWT.Secret) < 32 || strings.HasPrefix(c.Admin.JWT.Secret, "__GENERATE_") {
		errs = append(errs, errors.New("ADMIN_JWT_SECRET must contain at least 32 bytes"))
	}
	if c.Admin.JWT.AccessTTL <= 0 || c.Admin.JWT.RefreshTTL <= c.Admin.JWT.AccessTTL {
		errs = append(errs, errors.New("admin JWT TTL settings are invalid"))
	}
	if c.App.Environment == "production" && publicCredential(c.Admin.JWT.Secret) {
		errs = append(errs, errors.New("public development admin JWT secret is forbidden in production"))
	}
	if c.Admin.Auth.MaxLoginAttempts < 1 || c.Admin.Auth.LockoutDuration <= 0 || c.Admin.Auth.PasswordMinLen < 10 || c.Admin.Auth.PasswordMinLen > 72 {
		errs = append(errs, errors.New("admin authentication policy settings are invalid"))
	}
	if c.Admin.Auth.SessionIdleTTL <= 0 || c.Admin.Auth.SessionIdleTTL > c.Admin.JWT.RefreshTTL {
		errs = append(errs, errors.New("admin session idle TTL must be positive and at most the maximum session TTL"))
	}
	if c.MemberJWT.Issuer == "" || c.MemberJWT.Audience == "" || c.MemberJWT.Audience == c.Admin.JWT.Audience || len(c.MemberJWT.Secret) < 32 || strings.HasPrefix(c.MemberJWT.Secret, "__GENERATE_") || c.MemberJWT.Secret == c.Admin.JWT.Secret {
		errs = append(errs, errors.New("member JWT must have an independent audience and secret of at least 32 bytes"))
	}
	if c.MemberJWT.AccessTTL <= 0 || c.MemberJWT.RefreshTTL <= c.MemberJWT.AccessTTL {
		errs = append(errs, errors.New("member JWT TTL settings are invalid"))
	}
	if c.App.Environment == "production" {
		if publicCredential(c.MemberJWT.Secret) {
			errs = append(errs, errors.New("public development member JWT secret is forbidden in production"))
		}
	}
	if c.Admin.Captcha.TTL < 30*time.Second || c.Admin.Captcha.TTL > 10*time.Minute {
		errs = append(errs, errors.New("ADMIN_CAPTCHA_TTL must be between 30s and 10m"))
	}
	return errors.Join(errs...)
}

// publicCredential recognizes shipped development/example credentials, not general password entropy.
func publicCredential(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "", "gin_admin", "local-root-password", "password", "changeme", "change-me", "redis",
		"change-this-development-secret-at-least-32-bytes", "change-this-member-development-secret-not-admin":
		return true
	}
	return strings.HasPrefix(value, "__generate_") || strings.HasPrefix(value, "replace-with-")
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(value)
	}
	return fallback
}

func envWithLegacy(key, legacyKey, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(value)
	}
	return env(legacyKey, fallback)
}

func list(key string, fallback []string) []string {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if item := strings.TrimSpace(part); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func integer(key string, fallback int) int {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}

func integerWithLegacy(key, legacyKey string, fallback int) int {
	if _, ok := os.LookupEnv(key); ok {
		return integer(key, fallback)
	}
	return integer(legacyKey, fallback)
}

func duration(key string, fallback time.Duration) time.Duration {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0
	}
	return parsed
}

func durationWithLegacy(key, legacyKey string, fallback time.Duration) time.Duration {
	if _, ok := os.LookupEnv(key); ok {
		return duration(key, fallback)
	}
	return duration(legacyKey, fallback)
}

func (c Config) validateResources() error {
	var errs []error
	switch c.App.Environment {
	case "development", "test", "production":
	default:
		errs = append(errs, errors.New("APP_ENV must be development, test or production"))
	}
	if c.App.Name == "" {
		errs = append(errs, errors.New("APP_NAME must not be empty"))
	}
	if c.Database.DSN == "" {
		errs = append(errs, errors.New("DB_DSN must not be empty"))
	}
	if c.Database.MaxOpenConns <= 0 || c.Database.MaxIdleConns < 0 || c.Database.MaxIdleConns > c.Database.MaxOpenConns {
		errs = append(errs, errors.New("database connection pool settings are invalid"))
	}
	if c.Redis.Addr == "" {
		errs = append(errs, errors.New("REDIS_ADDR must not be empty"))
	}
	if c.Redis.KeyPrefix == "" {
		errs = append(errs, errors.New("REDIS_KEY_PREFIX must not be empty"))
	}
	if c.App.Environment == "production" {
		dsn, err := mysql.ParseDSN(c.Database.DSN)
		if err != nil {
			errs = append(errs, errors.New("production DB_DSN is invalid"))
		} else if publicCredential(dsn.Passwd) || strings.EqualFold(dsn.Passwd, dsn.User) || strings.EqualFold(dsn.Passwd, dsn.DBName) {
			errs = append(errs, errors.New("production DB_DSN requires a non-default database password"))
		}
		if publicCredential(c.Redis.Password) {
			errs = append(errs, errors.New("production REDIS_PASSWORD requires a non-default password"))
		}
	}
	return errors.Join(errs...)
}
