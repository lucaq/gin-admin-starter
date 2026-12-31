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
	ErrDictionaryConflict   = errors.New("dictionary record conflicts with an existing record")
	ErrDictionaryReferenced = errors.New("dictionary type has items")
)

type DictionaryTypeFilter struct {
	Keyword string
	Status  *model.CommonStatus
}

func (r *Repository) ListDictionaryTypes(ctx context.Context, filter DictionaryTypeFilter) ([]model.DictionaryType, error) {
	query := r.db.WithContext(ctx).Model(&model.DictionaryType{})
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		pattern := "%" + keyword + "%"
		query = query.Where("code LIKE ? OR name LIKE ? OR description LIKE ?", pattern, pattern, pattern)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	var items []model.DictionaryType
	if err := query.Order("id").Find(&items).Error; err != nil {
		return nil, fmt.Errorf("list dictionary types: %w", err)
	}
	return items, nil
}

func (r *Repository) DictionaryTypeByID(ctx context.Context, id uint64) (model.DictionaryType, error) {
	var item model.DictionaryType
	if err := r.db.WithContext(ctx).First(&item, id).Error; err != nil {
		return model.DictionaryType{}, normalizeNotFound(err)
	}
	return item, nil
}

func (r *Repository) DictionaryTypeByCode(ctx context.Context, code string) (model.DictionaryType, error) {
	var item model.DictionaryType
	if err := r.db.WithContext(ctx).Where("code = ?", code).First(&item).Error; err != nil {
		return model.DictionaryType{}, normalizeNotFound(err)
	}
	return item, nil
}

func (r *Repository) CreateDictionaryType(ctx context.Context, item *model.DictionaryType) error {
	return dictionaryWriteError(r.protected(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(item).Error; err != nil {
			return err
		}
		Created(ctx, item.ID)
		return nil
	}))
}

func (r *Repository) UpdateDictionaryType(ctx context.Context, item model.DictionaryType) error {
	err := r.protected(ctx, func(tx *gorm.DB) error {
		var current model.DictionaryType
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, item.ID).Error; err != nil {
			return normalizeNotFound(err)
		}
		return tx.Model(&current).Updates(map[string]any{
			"code": item.Code, "name": item.Name, "status": item.Status, "description": item.Description,
		}).Error
	})
	return dictionaryWriteError(err)
}

func (r *Repository) DeleteDictionaryType(ctx context.Context, id uint64) error {
	return r.protected(ctx, func(tx *gorm.DB) error {
		var item model.DictionaryType
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&item, id).Error; err != nil {
			return normalizeNotFound(err)
		}
		var references int64
		if err := tx.Model(&model.DictionaryItem{}).Where("type_id = ?", id).Count(&references).Error; err != nil {
			return err
		}
		if references > 0 {
			return ErrDictionaryReferenced
		}
		return tx.Delete(&item).Error
	})
}

func (r *Repository) ListDictionaryItems(ctx context.Context, typeID uint64, includeDisabled bool) ([]model.DictionaryItem, error) {
	query := r.db.WithContext(ctx).Where("type_id = ?", typeID)
	if !includeDisabled {
		query = query.Where("status = ?", model.StatusEnabled)
	}
	var items []model.DictionaryItem
	if err := query.Order("sort, id").Find(&items).Error; err != nil {
		return nil, fmt.Errorf("list dictionary items: %w", err)
	}
	return items, nil
}

func (r *Repository) ActiveDictionaryItemsByCode(ctx context.Context, code string) ([]model.DictionaryItem, error) {
	var items []model.DictionaryItem
	err := r.db.WithContext(ctx).
		Table("admin_dictionary_items i").
		Select("i.*").
		Joins("JOIN admin_dictionary_types t ON t.id = i.type_id AND t.status = ?", model.StatusEnabled).
		Where("t.code = ? AND i.status = ?", code, model.StatusEnabled).
		Order("i.sort, i.id").
		Find(&items).Error
	if err != nil {
		return nil, fmt.Errorf("list active dictionary items: %w", err)
	}
	return items, nil
}

func (r *Repository) DictionaryValueEnabled(ctx context.Context, code, value string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Table("admin_dictionary_items i").
		Joins("JOIN admin_dictionary_types t ON t.id = i.type_id AND t.status = ?", model.StatusEnabled).
		Where("t.code = ? AND i.value = ? AND i.status = ?", code, value, model.StatusEnabled).
		Count(&count).Error
	return count > 0, err
}

func (r *Repository) DictionaryItemByID(ctx context.Context, id uint64) (model.DictionaryItem, error) {
	var item model.DictionaryItem
	if err := r.db.WithContext(ctx).First(&item, id).Error; err != nil {
		return model.DictionaryItem{}, normalizeNotFound(err)
	}
	return item, nil
}

func (r *Repository) CreateDictionaryItem(ctx context.Context, item *model.DictionaryItem) error {
	err := r.protected(ctx, func(tx *gorm.DB) error {
		var dictionaryType model.DictionaryType
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&dictionaryType, item.TypeID).Error; err != nil {
			return normalizeNotFound(err)
		}
		if item.IsDefault {
			if err := tx.Model(&model.DictionaryItem{}).Where("type_id = ?", item.TypeID).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		if err := tx.Create(item).Error; err != nil {
			return err
		}
		Created(ctx, item.ID)
		return nil
	})
	return dictionaryWriteError(err)
}

func (r *Repository) UpdateDictionaryItem(ctx context.Context, item model.DictionaryItem) error {
	err := r.protected(ctx, func(tx *gorm.DB) error {
		var current model.DictionaryItem
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, item.ID).Error; err != nil {
			return normalizeNotFound(err)
		}
		if current.TypeID != item.TypeID {
			return ErrDictionaryConflict
		}
		if item.IsDefault {
			if err := tx.Model(&model.DictionaryItem{}).
				Where("type_id = ? AND id <> ?", item.TypeID, item.ID).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Model(&current).Updates(map[string]any{
			"label": item.Label, "value": item.Value, "sort": item.Sort, "color": item.Color,
			"is_default": item.IsDefault, "status": item.Status, "description": item.Description,
		}).Error
	})
	return dictionaryWriteError(err)
}

func (r *Repository) DeleteDictionaryItem(ctx context.Context, id uint64) error {
	return r.protected(ctx, func(tx *gorm.DB) error {
		result := tx.Delete(&model.DictionaryItem{}, id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func dictionaryWriteError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrDictionaryConflict
	}
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
		return ErrDictionaryConflict
	}
	return fmt.Errorf("write dictionary record: %w", err)
}
