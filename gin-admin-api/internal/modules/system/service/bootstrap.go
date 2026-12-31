package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

type BootstrapAdminInput struct {
	Username string
	Password string
	Nickname string
}

func BootstrapAdmin(ctx context.Context, db *gorm.DB, input BootstrapAdminInput, minimumPasswordLength int) error {
	input.Username = strings.TrimSpace(input.Username)
	input.Nickname = strings.TrimSpace(input.Nickname)
	if input.Username == "" || input.Nickname == "" {
		return errors.New("username and nickname are required")
	}
	if err := ValidatePassword(input.Password, minimumPasswordLength); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	return repository.Bootstrap(ctx, db, model.OperationLog{RequestID: uuid.NewString(), OperatorName: "system", Method: "CLI", Route: "admin init", Action: "user:bootstrap", ResourceType: "user"}, func(ctx context.Context, tx *gorm.DB) error {
		var existingSuperAdmins int64
		if err := tx.Model(&model.User{}).Where("is_super_admin = ? AND deleted_at IS NULL", true).Count(&existingSuperAdmins).Error; err != nil {
			return err
		}
		if existingSuperAdmins > 0 {
			return errors.New("a super administrator already exists")
		}
		var department model.Department
		if err := tx.Where("code = ? AND status = ?", "example-org", model.StatusEnabled).First(&department).Error; err != nil {
			return fmt.Errorf("load seed department: %w", err)
		}
		var role model.Role
		if err := tx.Where("code = ? AND status = ? AND is_system = ?", "super_admin", model.StatusEnabled, true).First(&role).Error; err != nil {
			return fmt.Errorf("load seed role: %w", err)
		}
		var job model.Job
		if err := tx.Where("code = ? AND status = ?", "system-admin", model.StatusEnabled).First(&job).Error; err != nil {
			return fmt.Errorf("load seed job: %w", err)
		}
		user := model.User{
			Username: input.Username, PasswordHash: string(hash), Nickname: input.Nickname,
			PrimaryDepartmentID: department.ID, Status: model.UserStatusActive, IsSuperAdmin: true,
			MustChangePassword: true, AuthVersion: 1,
		}
		if err := tx.Create(&user).Error; err != nil {
			return fmt.Errorf("create super administrator: %w", err)
		}
		if err := tx.Create(&model.UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
			return err
		}
		repository.Created(ctx, user.ID)
		return tx.Create(&model.UserJob{UserID: user.ID, JobID: job.ID}).Error
	})
}
