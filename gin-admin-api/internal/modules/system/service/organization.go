package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

var (
	ErrDepartmentNotFound       = errors.New("department not found")
	ErrDepartmentConflict       = errors.New("department code already exists")
	ErrDepartmentParentNotFound = errors.New("parent department not found")
	ErrDepartmentCycle          = errors.New("department parent would create a cycle")
	ErrDepartmentRootProtected  = errors.New("root department is protected")
	ErrDepartmentHasChildren    = errors.New("department has child departments")
	ErrDepartmentInUse          = errors.New("department is referenced by users or roles")
	ErrJobNotFound              = errors.New("job not found")
	ErrJobConflict              = errors.New("job code already exists")
	ErrJobCodeImmutable         = errors.New("job code cannot be changed")
	ErrJobInUse                 = errors.New("job is referenced by users")
	ErrOrganizationValidation   = errors.New("organization input is invalid")
)

var organizationCodePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,63}$`)

type OrganizationRepository interface {
	dataScopeRepository
	ListDepartments(context.Context) ([]model.Department, error)
	DepartmentByID(context.Context, uint64) (model.Department, error)
	CreateDepartment(context.Context, *model.Department) error
	UpdateDepartment(context.Context, model.Department) error
	UpdateDepartmentStatus(context.Context, uint64, model.CommonStatus) error
	DeleteDepartment(context.Context, uint64) error
	ListJobs(context.Context, repository.JobFilter) ([]model.Job, int64, error)
	JobByID(context.Context, uint64) (model.Job, error)
	CreateJob(context.Context, *model.Job) error
	UpdateJob(context.Context, model.Job) error
	UpdateJobStatus(context.Context, uint64, model.CommonStatus) error
	DeleteJob(context.Context, uint64) error
}

type OrganizationService struct {
	repository OrganizationRepository
}

func NewOrganizationService(repo OrganizationRepository) *OrganizationService {
	return &OrganizationService{repository: repo}
}

type DepartmentInput struct {
	ParentID uint64
	Code     string
	Name     string
	Sort     int
	Enabled  bool
}

type DepartmentRecord struct {
	ID             uint64             `json:"id"`
	ParentID       uint64             `json:"parentId"`
	Code           string             `json:"code"`
	Name           string             `json:"name"`
	Sort           int                `json:"sort"`
	Enabled        bool               `json:"enabled"`
	Manageable     bool               `json:"manageable"`
	CanCreateChild bool               `json:"canCreateChild"`
	CreatedAt      time.Time          `json:"createdAt"`
	UpdatedAt      time.Time          `json:"updatedAt"`
	Children       []DepartmentRecord `json:"children,omitempty"`
}

type JobInput struct {
	Code        string
	Name        string
	Sort        int
	Enabled     bool
	Description string
}

type JobUpdateInput struct {
	Code        *string
	Name        string
	Sort        int
	Enabled     bool
	Description string
}

type JobRecord struct {
	ID          uint64    `json:"id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	Sort        int       `json:"sort"`
	Enabled     bool      `json:"enabled"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type JobPage struct {
	Items    []JobRecord `json:"items"`
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"pageSize"`
}

func (s *OrganizationService) Departments(ctx context.Context, actor model.User, keyword string, enabled *bool) ([]DepartmentRecord, error) {
	departments, err := s.repository.ListDepartments(ctx)
	if err != nil {
		return nil, err
	}
	var writable, creatable map[uint64]struct{}
	departments, writable, creatable, err = s.scopedDepartments(ctx, actor, departments)
	if err != nil {
		return nil, err
	}
	return buildDepartmentTree(departments, writable, creatable, strings.TrimSpace(keyword), enabled), nil
}

func (s *OrganizationService) CreateDepartment(ctx context.Context, actor model.User, input DepartmentInput) (DepartmentRecord, error) {
	if err := validateOrganizationName(input.Name); err != nil {
		return DepartmentRecord{}, err
	}
	code := strings.TrimSpace(input.Code)
	if code == "" {
		code = newDepartmentCode()
	} else if !organizationCodePattern.MatchString(code) {
		return DepartmentRecord{}, fmt.Errorf("%w: invalid department code", ErrOrganizationValidation)
	}
	if input.ParentID == 0 {
		if !actor.IsSuperAdmin {
			return DepartmentRecord{}, ErrForbidden
		}
	} else if s.authorizeDepartmentCreation(ctx, actor, input.ParentID) != nil {
		return DepartmentRecord{}, ErrForbidden
	}
	department := model.Department{
		ParentID: parentPointer(input.ParentID), Code: code, Name: strings.TrimSpace(input.Name),
		Sort: input.Sort, Status: commonStatus(input.Enabled),
	}
	if err := s.repository.CreateDepartment(ctx, &department); err != nil {
		return DepartmentRecord{}, translateDepartmentError(err, input.ParentID != 0)
	}
	record := departmentRecord(department)
	record.Manageable = true
	record.CanCreateChild = s.authorizeDepartmentCreation(ctx, actor, department.ID) == nil
	return record, nil
}

func (s *OrganizationService) UpdateDepartment(ctx context.Context, actor model.User, id uint64, input DepartmentInput) (DepartmentRecord, error) {
	if id == 0 {
		return DepartmentRecord{}, ErrDepartmentNotFound
	}
	if err := validateOrganizationName(input.Name); err != nil {
		return DepartmentRecord{}, err
	}
	if err := s.authorizeDepartment(ctx, actor, id); err != nil {
		return DepartmentRecord{}, err
	}
	current, err := s.repository.DepartmentByID(ctx, id)
	if err != nil {
		return DepartmentRecord{}, translateDepartmentError(err, false)
	}
	currentParentID := uint64(0)
	if current.ParentID != nil {
		currentParentID = *current.ParentID
	}
	if input.ParentID != currentParentID {
		if input.ParentID == 0 {
			if !actor.IsSuperAdmin {
				return DepartmentRecord{}, ErrForbidden
			}
		} else if s.authorizeDepartmentCreation(ctx, actor, input.ParentID) != nil {
			return DepartmentRecord{}, ErrForbidden
		}
	}
	code := strings.TrimSpace(input.Code)
	if code == "" {
		code = current.Code
	} else if !organizationCodePattern.MatchString(code) {
		return DepartmentRecord{}, fmt.Errorf("%w: invalid department code", ErrOrganizationValidation)
	}
	current.ParentID = parentPointer(input.ParentID)
	current.Code = code
	current.Name = strings.TrimSpace(input.Name)
	current.Sort = input.Sort
	current.Status = commonStatus(input.Enabled)
	if err := s.repository.UpdateDepartment(ctx, current); err != nil {
		return DepartmentRecord{}, translateDepartmentError(err, input.ParentID != 0)
	}
	record := departmentRecord(current)
	record.Manageable = true
	record.CanCreateChild = s.authorizeDepartmentCreation(ctx, actor, current.ID) == nil
	return record, nil
}

func (s *OrganizationService) SetDepartmentStatus(ctx context.Context, actor model.User, id uint64, enabled bool) error {
	if id == 0 {
		return ErrDepartmentNotFound
	}
	if err := s.authorizeDepartment(ctx, actor, id); err != nil {
		return err
	}
	return translateDepartmentError(s.repository.UpdateDepartmentStatus(ctx, id, commonStatus(enabled)), false)
}

func (s *OrganizationService) DeleteDepartment(ctx context.Context, actor model.User, id uint64) error {
	if id == 0 {
		return ErrDepartmentNotFound
	}
	if err := s.authorizeDepartment(ctx, actor, id); err != nil {
		return err
	}
	return translateDepartmentError(s.repository.DeleteDepartment(ctx, id), false)
}

func (s *OrganizationService) authorizeDepartment(ctx context.Context, actor model.User, departmentID uint64) error {
	constraint, err := aggregateUserDataScope(ctx, s.repository, actor)
	if err != nil {
		return err
	}
	if constraint.All || containsUint64(constraint.DepartmentIDs, departmentID) {
		return nil
	}
	return ErrForbidden
}

func (s *OrganizationService) authorizeDepartmentCreation(ctx context.Context, actor model.User, parentID uint64) error {
	if actor.IsSuperAdmin {
		return nil
	}
	roleScopes, err := s.repository.RoleDataScopesByUserID(ctx, actor.ID)
	if err != nil {
		return err
	}
	for _, roleScope := range roleScopes {
		if roleScope.Type == model.DataScopeAll {
			return nil
		}
		if roleScope.Type != model.DataScopeDepartmentChild {
			continue
		}
		if parentID == actor.PrimaryDepartmentID {
			return nil
		}
		descendants, descendantErr := s.repository.DepartmentDescendantIDs(ctx, actor.PrimaryDepartmentID)
		if descendantErr != nil {
			return descendantErr
		}
		if containsUint64(descendants, parentID) {
			return nil
		}
	}
	return ErrForbidden
}

func (s *OrganizationService) scopedDepartments(ctx context.Context, actor model.User, departments []model.Department) ([]model.Department, map[uint64]struct{}, map[uint64]struct{}, error) {
	constraint, err := aggregateUserDataScope(ctx, s.repository, actor)
	if err != nil {
		return nil, nil, nil, err
	}
	if constraint.All {
		writable := make(map[uint64]struct{}, len(departments))
		for _, department := range departments {
			writable[department.ID] = struct{}{}
		}
		return departments, writable, writable, nil
	}
	byID := make(map[uint64]model.Department, len(departments))
	visible := make(map[uint64]struct{}, len(constraint.DepartmentIDs))
	for _, department := range departments {
		byID[department.ID] = department
	}
	for _, departmentID := range constraint.DepartmentIDs {
		current, exists := byID[departmentID]
		for exists {
			if _, seen := visible[current.ID]; seen {
				break
			}
			visible[current.ID] = struct{}{}
			if current.ParentID == nil {
				break
			}
			current, exists = byID[*current.ParentID]
		}
	}
	result := make([]model.Department, 0, len(visible))
	for _, department := range departments {
		if _, exists := visible[department.ID]; exists {
			result = append(result, department)
		}
	}
	creatable := make(map[uint64]struct{})
	for _, department := range result {
		if s.authorizeDepartmentCreation(ctx, actor, department.ID) == nil {
			creatable[department.ID] = struct{}{}
		}
	}
	return result, writableDepartmentSet(constraint.DepartmentIDs), creatable, nil
}

func writableDepartmentSet(ids []uint64) map[uint64]struct{} {
	result := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		result[id] = struct{}{}
	}
	return result
}

func (s *OrganizationService) Jobs(ctx context.Context, keyword string, enabled *bool, page, pageSize int) (JobPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	var status *model.CommonStatus
	if enabled != nil {
		value := commonStatus(*enabled)
		status = &value
	}
	jobs, total, err := s.repository.ListJobs(ctx, repository.JobFilter{
		Keyword: keyword, Status: status, Offset: (page - 1) * pageSize, Limit: pageSize,
	})
	if err != nil {
		return JobPage{}, err
	}
	items := make([]JobRecord, 0, len(jobs))
	for _, job := range jobs {
		items = append(items, jobRecord(job))
	}
	return JobPage{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *OrganizationService) CreateJob(ctx context.Context, input JobInput) (JobRecord, error) {
	if err := validateJobInput(input.Code, input.Name, input.Description); err != nil {
		return JobRecord{}, err
	}
	job := model.Job{
		Code: strings.TrimSpace(input.Code), Name: strings.TrimSpace(input.Name), Sort: input.Sort,
		Status: commonStatus(input.Enabled), Description: strings.TrimSpace(input.Description),
	}
	if err := s.repository.CreateJob(ctx, &job); err != nil {
		return JobRecord{}, translateJobError(err)
	}
	return jobRecord(job), nil
}

func (s *OrganizationService) UpdateJob(ctx context.Context, id uint64, input JobUpdateInput) (JobRecord, error) {
	if id == 0 {
		return JobRecord{}, ErrJobNotFound
	}
	job, err := s.repository.JobByID(ctx, id)
	if err != nil {
		return JobRecord{}, translateJobError(err)
	}
	if input.Code != nil && strings.TrimSpace(*input.Code) != job.Code {
		return JobRecord{}, ErrJobCodeImmutable
	}
	if err := validateJobInput(job.Code, input.Name, input.Description); err != nil {
		return JobRecord{}, err
	}
	job.Name = strings.TrimSpace(input.Name)
	job.Sort = input.Sort
	job.Status = commonStatus(input.Enabled)
	job.Description = strings.TrimSpace(input.Description)
	if err := s.repository.UpdateJob(ctx, job); err != nil {
		return JobRecord{}, translateJobError(err)
	}
	return jobRecord(job), nil
}

func (s *OrganizationService) SetJobStatus(ctx context.Context, id uint64, enabled bool) error {
	if id == 0 {
		return ErrJobNotFound
	}
	return translateJobError(s.repository.UpdateJobStatus(ctx, id, commonStatus(enabled)))
}

func (s *OrganizationService) DeleteJob(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrJobNotFound
	}
	return translateJobError(s.repository.DeleteJob(ctx, id))
}

func buildDepartmentTree(departments []model.Department, writable, creatable map[uint64]struct{}, keyword string, enabled *bool) []DepartmentRecord {
	children := make(map[uint64][]model.Department)
	for _, department := range departments {
		parentID := uint64(0)
		if department.ParentID != nil {
			parentID = *department.ParentID
		}
		children[parentID] = append(children[parentID], department)
	}
	for parentID := range children {
		slices.SortStableFunc(children[parentID], func(a, b model.Department) int {
			if a.Sort != b.Sort {
				return a.Sort - b.Sort
			}
			if a.ID < b.ID {
				return -1
			}
			if a.ID > b.ID {
				return 1
			}
			return 0
		})
	}
	query := strings.ToLower(keyword)
	visiting := make(map[uint64]bool)
	var build func(uint64) []DepartmentRecord
	build = func(parentID uint64) []DepartmentRecord {
		items := make([]DepartmentRecord, 0, len(children[parentID]))
		for _, department := range children[parentID] {
			if visiting[department.ID] {
				continue
			}
			visiting[department.ID] = true
			nested := build(department.ID)
			delete(visiting, department.ID)
			matches := (query == "" || strings.Contains(strings.ToLower(department.Name), query) || strings.Contains(strings.ToLower(department.Code), query)) &&
				(enabled == nil || (department.Status == model.StatusEnabled) == *enabled)
			if !matches && len(nested) == 0 {
				continue
			}
			record := departmentRecord(department)
			_, record.Manageable = writable[department.ID]
			_, record.CanCreateChild = creatable[department.ID]
			record.Children = nested
			items = append(items, record)
		}
		return items
	}
	return build(0)
}

func departmentRecord(department model.Department) DepartmentRecord {
	parentID := uint64(0)
	if department.ParentID != nil {
		parentID = *department.ParentID
	}
	return DepartmentRecord{
		ID: department.ID, ParentID: parentID, Code: department.Code, Name: department.Name, Sort: department.Sort,
		Enabled: department.Status == model.StatusEnabled, CreatedAt: department.CreatedAt, UpdatedAt: department.UpdatedAt,
	}
}

func jobRecord(job model.Job) JobRecord {
	return JobRecord{
		ID: job.ID, Code: job.Code, Name: job.Name, Sort: job.Sort, Enabled: job.Status == model.StatusEnabled,
		Description: job.Description, CreatedAt: job.CreatedAt, UpdatedAt: job.UpdatedAt,
	}
}

func translateDepartmentError(err error, parentOperation bool) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repository.ErrOrganizationConflict):
		return ErrDepartmentConflict
	case errors.Is(err, repository.ErrDepartmentCycle):
		return ErrDepartmentCycle
	case errors.Is(err, repository.ErrDepartmentRootProtected):
		return ErrDepartmentRootProtected
	case errors.Is(err, repository.ErrDepartmentHasChildren):
		return ErrDepartmentHasChildren
	case errors.Is(err, repository.ErrDepartmentReferenced):
		return ErrDepartmentInUse
	case errors.Is(err, repository.ErrNotFound) && parentOperation:
		return ErrDepartmentParentNotFound
	case errors.Is(err, repository.ErrNotFound):
		return ErrDepartmentNotFound
	default:
		return err
	}
}

func translateJobError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repository.ErrOrganizationConflict):
		return ErrJobConflict
	case errors.Is(err, repository.ErrJobReferenced):
		return ErrJobInUse
	case errors.Is(err, repository.ErrNotFound):
		return ErrJobNotFound
	default:
		return err
	}
}

func validateOrganizationName(name string) error {
	length := utf8.RuneCountInString(strings.TrimSpace(name))
	if length == 0 || length > 100 {
		return fmt.Errorf("%w: name must contain 1 to 100 characters", ErrOrganizationValidation)
	}
	return nil
}

func validateJobInput(code, name, description string) error {
	if err := validateOrganizationName(name); err != nil {
		return err
	}
	if !organizationCodePattern.MatchString(strings.TrimSpace(code)) {
		return fmt.Errorf("%w: invalid job code", ErrOrganizationValidation)
	}
	if utf8.RuneCountInString(strings.TrimSpace(description)) > 500 {
		return fmt.Errorf("%w: description must contain no more than 500 characters", ErrOrganizationValidation)
	}
	return nil
}

func commonStatus(enabled bool) model.CommonStatus {
	if enabled {
		return model.StatusEnabled
	}
	return model.StatusDisabled
}

func parentPointer(parentID uint64) *uint64 {
	if parentID == 0 {
		return nil
	}
	return &parentID
}

func newDepartmentCode() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("dept-%d", time.Now().UTC().UnixNano())
	}
	return "dept-" + hex.EncodeToString(buffer)
}
