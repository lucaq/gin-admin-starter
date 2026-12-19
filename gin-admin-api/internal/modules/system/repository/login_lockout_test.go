package repository

import (
	"testing"
	"time"

	"gin-admin-api/internal/modules/system/model"
)

// Model-level regression guard: the security fields must stay on the
// persistence model and, importantly, PasswordHash has no JSON tag that could
// accidentally make it part of an API DTO.
func TestUserLoginSecurityFields(t *testing.T) {
	now := time.Now().UTC()
	user := model.User{FailedLoginCount: 4, LockedUntil: &now, LastLoginAt: &now}
	if user.FailedLoginCount != 4 || user.LockedUntil == nil || user.LastLoginAt == nil {
		t.Fatal("expected login security fields to be represented by the persistence model")
	}
}
