package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

var (
	ErrDictionaryNotFound        = errors.New("dictionary not found")
	ErrDictionaryItemNotFound    = errors.New("dictionary item not found")
	ErrDictionaryConflict        = errors.New("dictionary code or value already exists")
	ErrDictionaryReferenced      = errors.New("dictionary type still has items")
	ErrDictionaryCodeImmutable   = errors.New("dictionary code cannot be changed")
	ErrSystemDictionaryProtected = errors.New("system dictionary cannot be disabled or deleted")
	ErrDictionaryValidation      = errors.New("dictionary input is invalid")
)

var (
	dictionaryCodePattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
	dictionaryColorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

type DictionaryRepository interface {
	ListDictionaryTypes(context.Context, repository.DictionaryTypeFilter) ([]model.DictionaryType, error)
	DictionaryTypeByID(context.Context, uint64) (model.DictionaryType, error)
	DictionaryTypeByCode(context.Context, string) (model.DictionaryType, error)
	CreateDictionaryType(context.Context, *model.DictionaryType) error
	UpdateDictionaryType(context.Context, model.DictionaryType) error
	DeleteDictionaryType(context.Context, uint64) error
	ListDictionaryItems(context.Context, uint64, bool) ([]model.DictionaryItem, error)
	ActiveDictionaryItemsByCode(context.Context, string) ([]model.DictionaryItem, error)
	DictionaryValueEnabled(context.Context, string, string) (bool, error)
	DictionaryItemByID(context.Context, uint64) (model.DictionaryItem, error)
	CreateDictionaryItem(context.Context, *model.DictionaryItem) error
	UpdateDictionaryItem(context.Context, model.DictionaryItem) error
	DeleteDictionaryItem(context.Context, uint64) error
}

type DictionaryService struct {
	repository DictionaryRepository
}

func NewDictionaryService(repo DictionaryRepository) *DictionaryService {
	return &DictionaryService{repository: repo}
}

type DictionaryTypeInput struct {
	Code        string
	Name        string
	Enabled     bool
	Description string
}

type DictionaryTypeRecord struct {
	ID          uint64    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Enabled     bool      `json:"enabled"`
	System      bool      `json:"system"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type DictionaryItemInput struct {
	Label       string
	Value       string
	Sort        int
	Color       string
	Default     bool
	Enabled     bool
	Description string
}

type DictionaryItemRecord struct {
	ID          uint64    `json:"id"`
	TypeID      uint64    `json:"typeId"`
	Label       string    `json:"label"`
	Value       string    `json:"value"`
	Sort        int       `json:"sort"`
	Color       string    `json:"color"`
	Default     bool      `json:"default"`
	Enabled     bool      `json:"enabled"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (s *DictionaryService) Types(ctx context.Context, keyword string, enabled *bool) ([]DictionaryTypeRecord, error) {
	var status *model.CommonStatus
	if enabled != nil {
		value := commonStatus(*enabled)
		status = &value
	}
	items, err := s.repository.ListDictionaryTypes(ctx, repository.DictionaryTypeFilter{Keyword: keyword, Status: status})
	if err != nil {
		return nil, err
	}
	result := make([]DictionaryTypeRecord, 0, len(items))
	for _, item := range items {
		result = append(result, dictionaryTypeRecord(item))
	}
	return result, nil
}

func (s *DictionaryService) CreateType(ctx context.Context, input DictionaryTypeInput) (DictionaryTypeRecord, error) {
	item, err := validatedDictionaryType(input)
	if err != nil {
		return DictionaryTypeRecord{}, err
	}
	if err := s.repository.CreateDictionaryType(ctx, &item); err != nil {
		return DictionaryTypeRecord{}, translateDictionaryError(err)
	}
	return dictionaryTypeRecord(item), nil
}

func (s *DictionaryService) UpdateType(ctx context.Context, id uint64, input DictionaryTypeInput) (DictionaryTypeRecord, error) {
	current, err := s.repository.DictionaryTypeByID(ctx, id)
	if err != nil {
		return DictionaryTypeRecord{}, translateDictionaryError(err)
	}
	item, err := validatedDictionaryType(input)
	if err != nil {
		return DictionaryTypeRecord{}, err
	}
	if item.Code != current.Code {
		return DictionaryTypeRecord{}, ErrDictionaryCodeImmutable
	}
	if current.IsSystem && !input.Enabled {
		return DictionaryTypeRecord{}, ErrSystemDictionaryProtected
	}
	item.ID, item.IsSystem, item.CreatedAt = current.ID, current.IsSystem, current.CreatedAt
	if err := s.repository.UpdateDictionaryType(ctx, item); err != nil {
		return DictionaryTypeRecord{}, translateDictionaryError(err)
	}
	return dictionaryTypeRecord(item), nil
}

func (s *DictionaryService) DeleteType(ctx context.Context, id uint64) error {
	current, err := s.repository.DictionaryTypeByID(ctx, id)
	if err != nil {
		return translateDictionaryError(err)
	}
	if current.IsSystem {
		return ErrSystemDictionaryProtected
	}
	return translateDictionaryError(s.repository.DeleteDictionaryType(ctx, id))
}

func (s *DictionaryService) Items(ctx context.Context, typeID uint64, includeDisabled bool) ([]DictionaryItemRecord, error) {
	if _, err := s.repository.DictionaryTypeByID(ctx, typeID); err != nil {
		return nil, translateDictionaryError(err)
	}
	items, err := s.repository.ListDictionaryItems(ctx, typeID, includeDisabled)
	if err != nil {
		return nil, err
	}
	return dictionaryItemRecords(items), nil
}

func (s *DictionaryService) ActiveItems(ctx context.Context, code string) ([]DictionaryItemRecord, error) {
	code = strings.TrimSpace(code)
	if !dictionaryCodePattern.MatchString(code) {
		return nil, ErrDictionaryValidation
	}
	typeRecord, err := s.repository.DictionaryTypeByCode(ctx, code)
	if err != nil || typeRecord.Status != model.StatusEnabled {
		if err == nil || errors.Is(err, repository.ErrNotFound) {
			return nil, ErrDictionaryNotFound
		}
		return nil, err
	}
	items, err := s.repository.ActiveDictionaryItemsByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return dictionaryItemRecords(items), nil
}

func (s *DictionaryService) ValueEnabled(ctx context.Context, code, value string) (bool, error) {
	code, value = strings.TrimSpace(code), strings.TrimSpace(value)
	if !dictionaryCodePattern.MatchString(code) || value == "" {
		return false, ErrDictionaryValidation
	}
	return s.repository.DictionaryValueEnabled(ctx, code, value)
}

func (s *DictionaryService) CreateItem(ctx context.Context, typeID uint64, input DictionaryItemInput) (DictionaryItemRecord, error) {
	if _, err := s.repository.DictionaryTypeByID(ctx, typeID); err != nil {
		return DictionaryItemRecord{}, translateDictionaryError(err)
	}
	item, err := validatedDictionaryItem(input)
	if err != nil {
		return DictionaryItemRecord{}, err
	}
	item.TypeID = typeID
	if err := s.repository.CreateDictionaryItem(ctx, &item); err != nil {
		return DictionaryItemRecord{}, translateDictionaryError(err)
	}
	return dictionaryItemRecord(item), nil
}

func (s *DictionaryService) UpdateItem(ctx context.Context, id uint64, input DictionaryItemInput) (DictionaryItemRecord, error) {
	current, err := s.repository.DictionaryItemByID(ctx, id)
	if err != nil {
		return DictionaryItemRecord{}, translateDictionaryItemError(err)
	}
	item, err := validatedDictionaryItem(input)
	if err != nil {
		return DictionaryItemRecord{}, err
	}
	dictionaryType, err := s.repository.DictionaryTypeByID(ctx, current.TypeID)
	if err != nil {
		return DictionaryItemRecord{}, translateDictionaryError(err)
	}
	if protectedSystemDictionaryItem(dictionaryType.Code, current.Value) && (item.Value != current.Value || !input.Enabled) {
		return DictionaryItemRecord{}, ErrSystemDictionaryProtected
	}
	item.ID, item.TypeID, item.CreatedAt = current.ID, current.TypeID, current.CreatedAt
	if err := s.repository.UpdateDictionaryItem(ctx, item); err != nil {
		return DictionaryItemRecord{}, translateDictionaryItemError(err)
	}
	return dictionaryItemRecord(item), nil
}

func (s *DictionaryService) DeleteItem(ctx context.Context, id uint64) error {
	current, err := s.repository.DictionaryItemByID(ctx, id)
	if err != nil {
		return translateDictionaryItemError(err)
	}
	dictionaryType, err := s.repository.DictionaryTypeByID(ctx, current.TypeID)
	if err != nil {
		return translateDictionaryError(err)
	}
	if protectedSystemDictionaryItem(dictionaryType.Code, current.Value) {
		return ErrSystemDictionaryProtected
	}
	return translateDictionaryItemError(s.repository.DeleteDictionaryItem(ctx, id))
}

func protectedSystemDictionaryItem(code, value string) bool {
	if code != "sys_user_gender" {
		return false
	}
	switch value {
	case "男", "女", "未设置":
		return true
	default:
		return false
	}
}

func validatedDictionaryType(input DictionaryTypeInput) (model.DictionaryType, error) {
	input.Code, input.Name, input.Description = strings.TrimSpace(input.Code), strings.TrimSpace(input.Name), strings.TrimSpace(input.Description)
	if !dictionaryCodePattern.MatchString(input.Code) || !validDictionaryText(input.Name, 100) || utf8.RuneCountInString(input.Description) > 500 {
		return model.DictionaryType{}, ErrDictionaryValidation
	}
	return model.DictionaryType{Code: input.Code, Name: input.Name, Status: commonStatus(input.Enabled), Description: input.Description}, nil
}

func validatedDictionaryItem(input DictionaryItemInput) (model.DictionaryItem, error) {
	input.Label, input.Value = strings.TrimSpace(input.Label), strings.TrimSpace(input.Value)
	input.Color, input.Description = strings.TrimSpace(input.Color), strings.TrimSpace(input.Description)
	if !validDictionaryText(input.Label, 100) || !validDictionaryText(input.Value, 100) || input.Sort < 0 || input.Sort > 999999 ||
		(input.Color != "" && !dictionaryColorPattern.MatchString(input.Color)) || utf8.RuneCountInString(input.Description) > 500 {
		return model.DictionaryItem{}, ErrDictionaryValidation
	}
	return model.DictionaryItem{
		Label: input.Label, Value: input.Value, Sort: input.Sort, Color: input.Color,
		IsDefault: input.Default, Status: commonStatus(input.Enabled), Description: input.Description,
	}, nil
}

func validDictionaryText(value string, maximum int) bool {
	length := utf8.RuneCountInString(value)
	return length > 0 && length <= maximum
}

func dictionaryTypeRecord(item model.DictionaryType) DictionaryTypeRecord {
	return DictionaryTypeRecord{
		ID: item.ID, Code: item.Code, Name: item.Name, Enabled: item.Status == model.StatusEnabled,
		System: item.IsSystem, Description: item.Description, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
	}
}

func dictionaryItemRecords(items []model.DictionaryItem) []DictionaryItemRecord {
	result := make([]DictionaryItemRecord, 0, len(items))
	for _, item := range items {
		result = append(result, dictionaryItemRecord(item))
	}
	return result
}

func dictionaryItemRecord(item model.DictionaryItem) DictionaryItemRecord {
	return DictionaryItemRecord{
		ID: item.ID, TypeID: item.TypeID, Label: item.Label, Value: item.Value, Sort: item.Sort,
		Color: item.Color, Default: item.IsDefault, Enabled: item.Status == model.StatusEnabled,
		Description: item.Description, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
	}
}

func translateDictionaryError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repository.ErrNotFound):
		return ErrDictionaryNotFound
	case errors.Is(err, repository.ErrDictionaryConflict):
		return ErrDictionaryConflict
	case errors.Is(err, repository.ErrDictionaryReferenced):
		return ErrDictionaryReferenced
	default:
		return fmt.Errorf("dictionary operation: %w", err)
	}
}

func translateDictionaryItemError(err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return ErrDictionaryItemNotFound
	}
	return translateDictionaryError(err)
}
