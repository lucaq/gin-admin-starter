package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestCurrentUserDepartmentIncludesCodeAndRawName(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Department{}, &model.User{}, &model.Role{}, &model.Job{}, &model.UserRole{}, &model.UserJob{}, &model.PermissionNode{}); err != nil {
		t.Fatal(err)
	}
	department := model.Department{Code: "example-org", Name: "自定义组织", Status: model.StatusEnabled}
	if err := db.Create(&department).Error; err != nil {
		t.Fatal(err)
	}
	actor := model.User{ID: 1, Username: "admin", PrimaryDepartmentID: department.ID, IsSuperAdmin: true}
	current, err := NewAdminAuthService(repository.New(db), nil, config.AdminAuthConfig{}).Current(context.Background(), actor)
	if err != nil {
		t.Fatal(err)
	}
	if current.User.Department != (DepartmentSummary{ID: department.ID, Code: "example-org", Name: "自定义组织"}) {
		t.Fatalf("department = %+v", current.User.Department)
	}
	raw, err := json.Marshal(current.User.Department)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"code":"example-org"`) || !strings.Contains(string(raw), `"name":"自定义组织"`) {
		t.Fatalf("json = %s", raw)
	}
}
