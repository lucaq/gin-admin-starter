package handler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
)

type organizationHandlerRepository struct {
	job model.Job
}

func (*organizationHandlerRepository) RoleDataScopesByUserID(context.Context, uint64) ([]repository.RoleDataScope, error) {
	return []repository.RoleDataScope{{Type: model.DataScopeAll}}, nil
}
func (*organizationHandlerRepository) DepartmentDescendantIDs(context.Context, uint64) ([]uint64, error) {
	return nil, nil
}

func (*organizationHandlerRepository) ListDepartments(context.Context) ([]model.Department, error) {
	return nil, nil
}
func (*organizationHandlerRepository) DepartmentByID(context.Context, uint64) (model.Department, error) {
	return model.Department{}, repository.ErrNotFound
}
func (*organizationHandlerRepository) CreateDepartment(_ context.Context, department *model.Department) error {
	department.ID = 1
	return nil
}
func (*organizationHandlerRepository) UpdateDepartment(context.Context, model.Department) error {
	return nil
}
func (*organizationHandlerRepository) UpdateDepartmentStatus(context.Context, uint64, model.CommonStatus) error {
	return nil
}
func (*organizationHandlerRepository) DeleteDepartment(context.Context, uint64) error { return nil }
func (*organizationHandlerRepository) ListJobs(context.Context, repository.JobFilter) ([]model.Job, int64, error) {
	return nil, 0, nil
}
func (r *organizationHandlerRepository) JobByID(context.Context, uint64) (model.Job, error) {
	return r.job, nil
}
func (*organizationHandlerRepository) CreateJob(_ context.Context, job *model.Job) error {
	job.ID = 1
	return nil
}
func (*organizationHandlerRepository) UpdateJob(context.Context, model.Job) error { return nil }
func (*organizationHandlerRepository) UpdateJobStatus(context.Context, uint64, model.CommonStatus) error {
	return nil
}
func (*organizationHandlerRepository) DeleteJob(context.Context, uint64) error { return nil }

func TestCreateDepartmentUsesCamelCaseContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewOrganizationHandler(service.NewOrganizationService(&organizationHandlerRepository{}))
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("admin_principal", service.AdminPrincipal{User: model.User{ID: 1, IsSuperAdmin: true}})
		c.Next()
	})
	router.POST("/departments", handler.CreateDepartment)

	request := httptest.NewRequest(http.MethodPost, "/departments", bytes.NewBufferString(`{
		"parentId":0,"name":"示例组织","sort":1,"enabled":true
	}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	for _, fragment := range []string{`"parentId":0`, `"enabled":true`, `"createdAt"`} {
		if !strings.Contains(recorder.Body.String(), fragment) {
			t.Errorf("body = %s, want %s", recorder.Body.String(), fragment)
		}
	}
}

func TestUpdateJobRejectsChangingCode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &organizationHandlerRepository{job: model.Job{ID: 2, Code: "OPERATOR", Name: "运营专员"}}
	handler := NewOrganizationHandler(service.NewOrganizationService(repo))
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("admin_principal", service.AdminPrincipal{User: model.User{ID: 1, IsSuperAdmin: true}})
		c.Next()
	})
	router.PUT("/jobs/:id", handler.UpdateJob)

	request := httptest.NewRequest(http.MethodPut, "/jobs/2", bytes.NewBufferString(`{
		"code":"ADMIN","name":"运营专员","sort":1,"enabled":true
	}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), `"code":"JOB_CODE_IMMUTABLE"`) {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}
