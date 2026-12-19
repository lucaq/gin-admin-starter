package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

type organizationRepositoryStub struct {
	departments         []model.Department
	jobs                []model.Job
	job                 model.Job
	listDepartmentsErr  error
	departmentErr       error
	createDepartmentErr error
	updateDepartmentErr error
	departmentStatusErr error
	deleteDepartmentErr error
	listJobsErr         error
	jobErr              error
	createJobErr        error
	updateJobErr        error
	jobStatusErr        error
	deleteJobErr        error
	updatedJob          *model.Job
}

func (s *organizationRepositoryStub) RoleDataScopesByUserID(context.Context, uint64) ([]repository.RoleDataScope, error) {
	return []repository.RoleDataScope{{Type: model.DataScopeAll}}, nil
}

func (s *organizationRepositoryStub) DepartmentDescendantIDs(context.Context, uint64) ([]uint64, error) {
	return nil, nil
}

func (s *organizationRepositoryStub) ListDepartments(context.Context) ([]model.Department, error) {
	return s.departments, s.listDepartmentsErr
}

func (s *organizationRepositoryStub) DepartmentByID(context.Context, uint64) (model.Department, error) {
	if s.departmentErr != nil {
		return model.Department{}, s.departmentErr
	}
	return s.departments[0], nil
}

func (s *organizationRepositoryStub) CreateDepartment(_ context.Context, department *model.Department) error {
	department.ID = 99
	return s.createDepartmentErr
}

func (s *organizationRepositoryStub) UpdateDepartment(context.Context, model.Department) error {
	return s.updateDepartmentErr
}

func (s *organizationRepositoryStub) UpdateDepartmentStatus(context.Context, uint64, model.CommonStatus) error {
	return s.departmentStatusErr
}

func (s *organizationRepositoryStub) DeleteDepartment(context.Context, uint64) error {
	return s.deleteDepartmentErr
}

func (s *organizationRepositoryStub) ListJobs(context.Context, repository.JobFilter) ([]model.Job, int64, error) {
	return s.jobs, int64(len(s.jobs)), s.listJobsErr
}

func (s *organizationRepositoryStub) JobByID(context.Context, uint64) (model.Job, error) {
	return s.job, s.jobErr
}

func (s *organizationRepositoryStub) CreateJob(_ context.Context, job *model.Job) error {
	job.ID = 88
	return s.createJobErr
}

func (s *organizationRepositoryStub) UpdateJob(_ context.Context, job model.Job) error {
	s.updatedJob = &job
	return s.updateJobErr
}

func (s *organizationRepositoryStub) UpdateJobStatus(context.Context, uint64, model.CommonStatus) error {
	return s.jobStatusErr
}

func (s *organizationRepositoryStub) DeleteJob(context.Context, uint64) error {
	return s.deleteJobErr
}

func TestDepartmentsBuildTreeAndKeepMatchingAncestors(t *testing.T) {
	rootID := uint64(1)
	repo := &organizationRepositoryStub{departments: []model.Department{
		{ID: 1, Code: "root", Name: "示例组织", Sort: 1, Status: model.StatusEnabled},
		{ID: 3, ParentID: &rootID, Code: "tech", Name: "技术中心", Sort: 2, Status: model.StatusEnabled},
		{ID: 2, ParentID: &rootID, Code: "ops", Name: "运营中心", Sort: 1, Status: model.StatusDisabled},
	}}
	items, err := NewOrganizationService(repo).Departments(context.Background(), model.User{IsSuperAdmin: true}, "技术", nil)
	if err != nil {
		t.Fatalf("Departments() error = %v", err)
	}
	if len(items) != 1 || items[0].ID != 1 || len(items[0].Children) != 1 || items[0].Children[0].ID != 3 {
		t.Fatalf("tree = %+v", items)
	}
	encoded, err := json.Marshal(items[0].Children[0])
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	for _, field := range []string{`"parentId":1`, `"createdAt"`, `"updatedAt"`} {
		if !contains(string(encoded), field) {
			t.Errorf("JSON %s does not contain %s", encoded, field)
		}
	}
}

func TestCreateDepartmentGeneratesCodeAndTranslatesMissingParent(t *testing.T) {
	repo := &organizationRepositoryStub{}
	result, err := NewOrganizationService(repo).CreateDepartment(context.Background(), model.User{IsSuperAdmin: true}, DepartmentInput{
		Name: "运营中心", Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateDepartment() error = %v", err)
	}
	if result.ID != 99 || result.Code == "" || !result.Enabled {
		t.Fatalf("result = %+v", result)
	}

	repo.createDepartmentErr = repository.ErrNotFound
	_, err = NewOrganizationService(repo).CreateDepartment(context.Background(), model.User{IsSuperAdmin: true}, DepartmentInput{
		ParentID: 404, Name: "运营中心", Enabled: true,
	})
	if !errors.Is(err, ErrDepartmentParentNotFound) {
		t.Fatalf("error = %v, want ErrDepartmentParentNotFound", err)
	}
}

func TestDepartmentDeleteErrorsRemainStable(t *testing.T) {
	tests := []struct {
		repositoryError error
		want            error
	}{
		{repository.ErrDepartmentRootProtected, ErrDepartmentRootProtected},
		{repository.ErrDepartmentHasChildren, ErrDepartmentHasChildren},
		{repository.ErrDepartmentReferenced, ErrDepartmentInUse},
		{repository.ErrNotFound, ErrDepartmentNotFound},
	}
	for _, test := range tests {
		repo := &organizationRepositoryStub{deleteDepartmentErr: test.repositoryError}
		err := NewOrganizationService(repo).DeleteDepartment(context.Background(), model.User{IsSuperAdmin: true}, 3)
		if !errors.Is(err, test.want) {
			t.Errorf("DeleteDepartment() error = %v, want %v", err, test.want)
		}
	}
}

func TestUpdateJobRejectsCodeChange(t *testing.T) {
	repo := &organizationRepositoryStub{job: model.Job{ID: 2, Code: "OPERATOR", Name: "运营专员"}}
	changed := "ADMIN"
	_, err := NewOrganizationService(repo).UpdateJob(context.Background(), 2, JobUpdateInput{
		Code: &changed, Name: "运营专员", Enabled: true,
	})
	if !errors.Is(err, ErrJobCodeImmutable) {
		t.Fatalf("UpdateJob() error = %v, want ErrJobCodeImmutable", err)
	}
	if repo.updatedJob != nil {
		t.Fatalf("repository update called with %+v", repo.updatedJob)
	}
}

func TestUpdateJobPreservesCodeWhenOmitted(t *testing.T) {
	repo := &organizationRepositoryStub{job: model.Job{
		ID: 2, Code: "OPERATOR", Name: "运营专员", CreatedAt: time.Now(),
	}}
	result, err := NewOrganizationService(repo).UpdateJob(context.Background(), 2, JobUpdateInput{
		Name: "高级运营专员", Sort: 3, Enabled: true, Description: "负责运营",
	})
	if err != nil {
		t.Fatalf("UpdateJob() error = %v", err)
	}
	if result.Code != "OPERATOR" || result.Name != "高级运营专员" || repo.updatedJob == nil {
		t.Fatalf("result = %+v, updated = %+v", result, repo.updatedJob)
	}
}

func TestDeleteJobRejectsUserReference(t *testing.T) {
	repo := &organizationRepositoryStub{deleteJobErr: repository.ErrJobReferenced}
	err := NewOrganizationService(repo).DeleteJob(context.Background(), 2)
	if !errors.Is(err, ErrJobInUse) {
		t.Fatalf("DeleteJob() error = %v, want ErrJobInUse", err)
	}
}

func contains(value, fragment string) bool {
	for i := 0; i+len(fragment) <= len(value); i++ {
		if value[i:i+len(fragment)] == fragment {
			return true
		}
	}
	return false
}
