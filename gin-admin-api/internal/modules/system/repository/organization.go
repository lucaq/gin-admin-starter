package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gin-admin-api/internal/modules/system/model"
)

var (
	ErrOrganizationConflict    = errors.New("organization record conflicts with an existing record")
	ErrDepartmentCycle         = errors.New("department hierarchy contains a cycle")
	ErrDepartmentRootProtected = errors.New("root department is protected")
	ErrDepartmentHasChildren   = errors.New("department has children")
	ErrDepartmentReferenced    = errors.New("department is referenced")
	ErrJobReferenced           = errors.New("job is referenced")
)

type JobFilter struct {
	Keyword string
	Status  *model.CommonStatus
	Offset  int
	Limit   int
}

func (r *Repository) ListDepartments(ctx context.Context) ([]model.Department, error) {
	var departments []model.Department
	err := r.db.WithContext(ctx).Order("sort, id").Find(&departments).Error
	return departments, err
}

func (r *Repository) DepartmentDescendantIDs(ctx context.Context, departmentID uint64) ([]uint64, error) {
	departments, err := r.ListDepartments(ctx)
	if err != nil {
		return nil, fmt.Errorf("load department hierarchy: %w", err)
	}
	childrenByParent := make(map[uint64][]uint64)
	for _, department := range departments {
		if department.ParentID != nil {
			childrenByParent[*department.ParentID] = append(childrenByParent[*department.ParentID], department.ID)
		}
	}
	result := make([]uint64, 0)
	seen := map[uint64]struct{}{departmentID: {}}
	queue := append([]uint64(nil), childrenByParent[departmentID]...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
		queue = append(queue, childrenByParent[id]...)
	}
	return result, nil
}

func (r *Repository) CreateDepartment(ctx context.Context, department *model.Department) error {
	err := r.authority(ctx, func(tx *gorm.DB) error {
		if department.ParentID != nil {
			if err := lockDepartment(tx, *department.ParentID, nil); err != nil {
				return err
			}
		}
		if err := tx.Create(department).Error; err != nil {
			return err
		}
		Created(ctx, department.ID)
		return nil
	})
	return organizationWriteError(err)
}

func (r *Repository) UpdateDepartment(ctx context.Context, department model.Department) error {
	err := r.authority(ctx, func(tx *gorm.DB) error {
		var current model.Department
		if err := lockDepartment(tx, department.ID, &current); err != nil {
			return err
		}
		if current.ParentID == nil && department.ParentID != nil {
			return ErrDepartmentRootProtected
		}
		if department.ParentID != nil {
			if *department.ParentID == department.ID {
				return ErrDepartmentCycle
			}
			if err := ensureDepartmentParent(tx, department.ID, *department.ParentID); err != nil {
				return err
			}
		}
		if department.Status == model.StatusDisabled && current.Status != model.StatusDisabled {
			if err := ensureDepartmentCanDisable(tx, department.ID); err != nil {
				return err
			}
		}
		return tx.Model(&model.Department{}).Where("id = ?", department.ID).Updates(map[string]any{
			"parent_id": department.ParentID,
			"code":      department.Code,
			"name":      department.Name,
			"sort":      department.Sort,
			"status":    department.Status,
		}).Error
	})
	return organizationWriteError(err)
}

func (r *Repository) UpdateDepartmentStatus(ctx context.Context, id uint64, status model.CommonStatus) error {
	return r.authority(ctx, func(tx *gorm.DB) error {
		var department model.Department
		if err := lockDepartment(tx, id, &department); err != nil {
			return err
		}
		if status == model.StatusDisabled {
			if err := ensureDepartmentCanDisable(tx, id); err != nil {
				return err
			}
		}
		return tx.Model(&model.Department{}).Where("id = ?", id).Update("status", status).Error
	})
}

func (r *Repository) DeleteDepartment(ctx context.Context, id uint64) error {
	return r.authority(ctx, func(tx *gorm.DB) error {
		var department model.Department
		if err := lockDepartment(tx, id, &department); err != nil {
			return err
		}
		if department.ParentID == nil {
			return ErrDepartmentRootProtected
		}
		var children int64
		if err := tx.Model(&model.Department{}).Where("parent_id = ?", id).Count(&children).Error; err != nil {
			return err
		}
		if children > 0 {
			return ErrDepartmentHasChildren
		}
		var userReferences int64
		if err := tx.Model(&model.User{}).Where("primary_department_id = ?", id).Count(&userReferences).Error; err != nil {
			return err
		}
		var roleReferences int64
		if err := tx.Model(&model.RoleScopeDepartment{}).Where("department_id = ?", id).Count(&roleReferences).Error; err != nil {
			return err
		}
		if userReferences > 0 || roleReferences > 0 {
			return ErrDepartmentReferenced
		}
		return tx.Delete(&model.Department{}, id).Error
	})
}

func (r *Repository) ListJobs(ctx context.Context, filter JobFilter) ([]model.Job, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Job{})
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		pattern := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR code LIKE ?", pattern, pattern)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var jobs []model.Job
	if err := query.Order("sort, id").Offset(filter.Offset).Limit(filter.Limit).Find(&jobs).Error; err != nil {
		return nil, 0, err
	}
	return jobs, total, nil
}

func (r *Repository) JobByID(ctx context.Context, id uint64) (model.Job, error) {
	var job model.Job
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&job).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.Job{}, ErrNotFound
		}
		return model.Job{}, err
	}
	return job, nil
}

func (r *Repository) CreateJob(ctx context.Context, job *model.Job) error {
	return organizationWriteError(r.protected(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(job).Error; err != nil {
			return err
		}
		Created(ctx, job.ID)
		return nil
	}))
}

func (r *Repository) UpdateJob(ctx context.Context, job model.Job) error {
	return r.protected(ctx, func(tx *gorm.DB) error {
		var current model.Job
		if err := lockJob(tx, job.ID, &current); err != nil {
			return err
		}
		if job.Status == model.StatusDisabled && current.Status != model.StatusDisabled {
			if err := ensureJobCanDisable(tx, job.ID); err != nil {
				return err
			}
		}
		return tx.Model(&model.Job{}).Where("id = ?", job.ID).Updates(map[string]any{
			"name":        job.Name,
			"sort":        job.Sort,
			"status":      job.Status,
			"description": job.Description,
		}).Error
	})
}

func (r *Repository) UpdateJobStatus(ctx context.Context, id uint64, status model.CommonStatus) error {
	return r.protected(ctx, func(tx *gorm.DB) error {
		if err := lockJob(tx, id, nil); err != nil {
			return err
		}
		if status == model.StatusDisabled {
			if err := ensureJobCanDisable(tx, id); err != nil {
				return err
			}
		}
		return tx.Model(&model.Job{}).Where("id = ?", id).Update("status", status).Error
	})
}

func ensureDepartmentCanDisable(tx *gorm.DB, id uint64) error {
	var activeChildren int64
	if err := tx.Model(&model.Department{}).Where("parent_id = ? AND status = ?", id, model.StatusEnabled).Count(&activeChildren).Error; err != nil {
		return err
	}
	var activeUsers int64
	if err := tx.Model(&model.User{}).Where("primary_department_id = ? AND status = ? AND deleted_at IS NULL", id, model.UserStatusActive).Count(&activeUsers).Error; err != nil {
		return err
	}
	if activeChildren > 0 || activeUsers > 0 {
		return ErrDepartmentReferenced
	}
	return nil
}

func ensureJobCanDisable(tx *gorm.DB, id uint64) error {
	var activeReferences int64
	if err := tx.Table("admin_user_jobs uj").
		Joins("JOIN admin_users u ON u.id = uj.user_id AND u.status = ? AND u.deleted_at IS NULL", model.UserStatusActive).
		Where("uj.job_id = ?", id).Count(&activeReferences).Error; err != nil {
		return err
	}
	if activeReferences > 0 {
		return ErrJobReferenced
	}
	return nil
}

func (r *Repository) DeleteJob(ctx context.Context, id uint64) error {
	return r.protected(ctx, func(tx *gorm.DB) error {
		var job model.Job
		if err := lockJob(tx, id, &job); err != nil {
			return err
		}
		var references int64
		if err := tx.Model(&model.UserJob{}).Where("job_id = ?", id).Count(&references).Error; err != nil {
			return err
		}
		if references > 0 {
			return ErrJobReferenced
		}
		return tx.Delete(&job).Error
	})
}

func lockJob(tx *gorm.DB, id uint64, destination *model.Job) error {
	job := destination
	if job == nil {
		job = &model.Job{}
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(job, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

func lockDepartment(tx *gorm.DB, id uint64, destination *model.Department) error {
	department := destination
	if department == nil {
		department = &model.Department{}
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(department, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

func ensureDepartmentParent(tx *gorm.DB, departmentID, parentID uint64) error {
	visited := map[uint64]struct{}{departmentID: {}}
	currentID := parentID
	for {
		if _, exists := visited[currentID]; exists {
			return ErrDepartmentCycle
		}
		visited[currentID] = struct{}{}
		var current model.Department
		if err := lockDepartment(tx, currentID, &current); err != nil {
			return err
		}
		if current.ParentID == nil {
			return nil
		}
		currentID = *current.ParentID
	}
}

func organizationWriteError(err error) error {
	if err == nil {
		return nil
	}
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
		return ErrOrganizationConflict
	}
	return fmt.Errorf("write organization record: %w", err)
}
