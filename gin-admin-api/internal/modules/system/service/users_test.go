package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

type recordingUserProjection struct {
	calls int
	err   error
}

func (p *recordingUserProjection) Rebuild(context.Context) error {
	p.calls++
	return p.err
}

func TestUserDTONeverExposesPasswordHash(t *testing.T) {
	record := repository.UserRecord{
		User: model.User{
			ID: 7, Username: "operator", PasswordHash: "must-never-leak", Nickname: "Operator",
			PrimaryDepartmentID: 3, Status: model.UserStatusActive, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		},
		Department: model.Department{ID: 3, Code: "ops", Name: "Operations"},
		Roles:      []model.Role{{ID: 5, Code: "operator", Name: "Operator", Level: 10}},
		Jobs:       []model.Job{{ID: 9, Code: "service", Name: "Service"}},
	}

	payload, err := json.Marshal(userDTO(record))
	if err != nil {
		t.Fatalf("marshal user DTO: %v", err)
	}
	serialized := string(payload)
	if strings.Contains(serialized, "password_hash") || strings.Contains(serialized, record.User.PasswordHash) {
		t.Fatalf("password material leaked in DTO: %s", serialized)
	}
	if !strings.Contains(serialized, `"role_ids":[5]`) || !strings.Contains(serialized, `"job_ids":[9]`) || !strings.Contains(serialized, `"department":{"id":3,"code":"ops","name":"Operations"}`) {
		t.Fatalf("relations missing from DTO: %s", serialized)
	}
}

func TestValidateManagedUserRequiresRelations(t *testing.T) {
	if err := validateManagedUser("operator", "Operator", "未设置", 1, []uint64{1}, []uint64{2}, model.UserStatusActive); err != nil {
		t.Fatalf("valid managed user rejected: %v", err)
	}
	if err := validateManagedUser("operator", "Operator", "未设置", 1, nil, []uint64{2}, model.UserStatusActive); err == nil {
		t.Fatal("user without a role must be rejected")
	}
}

func TestHighestRoleLevelUsesStrongestEnabledRole(t *testing.T) {
	level, found := highestRoleLevel([]model.Role{
		{Level: 20, Status: model.StatusEnabled},
		{Level: 5, Status: model.StatusDisabled},
		{Level: 10, Status: model.StatusEnabled},
	})
	if !found || level != 10 {
		t.Fatalf("highestRoleLevel() = %d, %v", level, found)
	}
}

func TestSameIDsIgnoresOrder(t *testing.T) {
	if !sameIDs([]uint64{1, 2}, []uint64{2, 1}) {
		t.Fatal("same role set should not be considered a security change")
	}
	if sameIDs([]uint64{1, 2}, []uint64{1, 3}) {
		t.Fatal("different role set must be detected")
	}
}

func TestUserServiceRebuildAuthorizationRequiresProjection(t *testing.T) {
	service := NewUserService(nil, 10, nil)
	if err := service.rebuildAuthorization(context.Background()); err == nil {
		t.Fatal("missing in-memory authorization projection must fail closed")
	}

	projection := &recordingUserProjection{}
	service = NewUserService(nil, 10, projection)
	if err := service.rebuildAuthorization(context.Background()); err != nil {
		t.Fatalf("rebuild authorization: %v", err)
	}
	if projection.calls != 1 {
		t.Fatalf("projection rebuild calls = %d", projection.calls)
	}
}
