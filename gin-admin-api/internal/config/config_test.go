package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("MEMBER_JWT_SECRET", "test-member-secret-123456789012345")
	t.Setenv("APP_ENV", "development")
	t.Setenv("ADMIN_JWT_SECRET", "12345678901234567890123456789012")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.App.HTTPAddr != "127.0.0.1:8080" {
		t.Fatalf("HTTPAddr = %q", cfg.App.HTTPAddr)
	}
	if cfg.Database.MaxOpenConns != 50 {
		t.Fatalf("MaxOpenConns = %d", cfg.Database.MaxOpenConns)
	}
	if cfg.Admin.JWT.Audience != "gin-admin-api-admin" {
		t.Fatalf("Admin.JWT.Audience = %q", cfg.Admin.JWT.Audience)
	}
	if cfg.Admin.Captcha.TTL != 2*time.Minute {
		t.Fatalf("Admin.Captcha.TTL = %s", cfg.Admin.Captcha.TTL)
	}
}

func TestCaptchaTTLRange(t *testing.T) {
	t.Setenv("MEMBER_JWT_SECRET", "test-member-secret-123456789012345")
	t.Setenv("ADMIN_JWT_SECRET", "12345678901234567890123456789012")
	t.Setenv("ADMIN_CAPTCHA_TTL", "10s")
	if _, err := Load(); err == nil {
		t.Fatal("Load() expected an error for a short captcha TTL")
	}
}

func TestProductionRejectsDevelopmentSecret(t *testing.T) {
	t.Setenv("MEMBER_JWT_SECRET", "test-member-secret-123456789012345")
	t.Setenv("APP_ENV", "production")
	t.Setenv("ADMIN_JWT_SECRET", "change-this-development-secret-at-least-32-bytes")

	if _, err := Load(); err == nil {
		t.Fatal("Load() expected an error")
	}
}

func TestWildcardCORSIsRejected(t *testing.T) {
	t.Setenv("MEMBER_JWT_SECRET", "test-member-secret-123456789012345")
	t.Setenv("ADMIN_JWT_SECRET", "12345678901234567890123456789012")
	t.Setenv("APP_CORS_ALLOWED_ORIGINS", "*")

	if _, err := Load(); err == nil {
		t.Fatal("Load() expected an error")
	}
}

func TestAdminConfigurationPrefersExplicitRealmAndSupportsLegacyNames(t *testing.T) {
	t.Setenv("MEMBER_JWT_SECRET", "test-member-secret-123456789012345")
	t.Setenv("JWT_SECRET", "legacy-secret-1234567890123456789")
	t.Setenv("JWT_AUDIENCE", "legacy-admin")
	legacy, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Admin.JWT.Audience != "legacy-admin" || legacy.Admin.JWT.Secret != "legacy-secret-1234567890123456789" {
		t.Fatalf("legacy admin JWT = %+v", legacy.Admin.JWT)
	}

	t.Setenv("ADMIN_JWT_SECRET", "explicit-secret-12345678901234567")
	t.Setenv("ADMIN_JWT_AUDIENCE", "explicit-admin")
	explicit, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if explicit.Admin.JWT.Audience != "explicit-admin" || explicit.Admin.JWT.Secret != "explicit-secret-12345678901234567" {
		t.Fatalf("explicit admin JWT = %+v", explicit.Admin.JWT)
	}
}

func TestSessionPolicyDefaultsAndRealmIsolation(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("ADMIN_JWT_SECRET", "test-admin-secret-12345678901234567")
	t.Setenv("MEMBER_JWT_SECRET", "test-member-secret-123456789012345")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Admin.JWT.AccessTTL != 15*time.Minute || cfg.Admin.Auth.SessionIdleTTL != 30*time.Minute || cfg.Admin.Auth.SessionMaxTTL != 24*time.Hour {
		t.Fatalf("unexpected admin session durations: %+v", cfg.Admin.Auth)
	}
	if cfg.MemberJWT.AccessTTL != time.Hour || cfg.MemberJWT.RefreshTTL != 90*24*time.Hour {
		t.Fatal("unexpected member session durations")
	}
	t.Setenv("MEMBER_JWT_SECRET", cfg.Admin.JWT.Secret)
	if _, err := Load(); err == nil {
		t.Fatal("same signing secret accepted")
	}
	t.Setenv("MEMBER_JWT_SECRET", "test-member-secret-123456789012345")
	t.Setenv("MEMBER_JWT_AUDIENCE", cfg.Admin.JWT.Audience)
	if _, err := Load(); err == nil {
		t.Fatal("same audience accepted")
	}
}

func TestRequiresExplicitIndependentJWTSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("ADMIN_JWT_SECRET", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("MEMBER_JWT_SECRET", "test-member-secret-123456789012345")
	if _, err := Load(); err == nil {
		t.Fatal("missing admin JWT secret accepted")
	}
	t.Setenv("ADMIN_JWT_SECRET", "test-admin-secret-12345678901234567")
	t.Setenv("MEMBER_JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("missing member JWT secret accepted")
	}
}

func TestProductionConfigurationSafety(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("ADMIN_JWT_SECRET", "test-admin-secret-12345678901234567")
	t.Setenv("MEMBER_JWT_SECRET", "test-member-secret-123456789012345")
	t.Setenv("DB_DSN", "app:example-secure-db-pass@tcp(127.0.0.1:3306)/app?parseTime=true")
	t.Setenv("REDIS_PASSWORD", "example-secure-redis-pass")
	if _, err := Load(); err != nil {
		t.Fatalf("valid production configuration rejected: %v", err)
	}
	for _, tc := range []struct{ name, key, value string }{
		{"invalid environment", "APP_ENV", "produciton"},
		{"crossed admin default", "ADMIN_JWT_SECRET", "change-this-member-development-secret-not-admin"},
		{"crossed member default", "MEMBER_JWT_SECRET", "change-this-development-secret-at-least-32-bytes"},
		{"default database password", "DB_DSN", "gin_admin:gin_admin@tcp(127.0.0.1:3306)/gin_admin"},
		{"rebranded default database password", "DB_DSN", "new_app:new_app@tcp(127.0.0.1:3306)/new_app"},
		{"invalid dsn", "DB_DSN", "invalid"},
		{"no redis authentication", "REDIS_PASSWORD", ""},
		{"example redis password", "REDIS_PASSWORD", "replace-with-redis-password"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("unsafe config accepted")
			}
		})
	}
}
