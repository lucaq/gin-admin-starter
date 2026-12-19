package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/service"
)

func TestAdminPrincipalDoesNotAcceptAnotherRealmPrincipal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	type memberPrincipal struct {
		MemberID uint64
	}

	router := gin.New()
	router.GET("/admin", func(c *gin.Context) {
		c.Set(adminPrincipalContextKey, memberPrincipal{MemberID: 1})
		if _, ok := AdminPrincipal(c); ok {
			c.Status(http.StatusNoContent)
			return
		}
		c.Status(http.StatusUnauthorized)
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestAdminPrincipalReadsOnlyAdminPrincipal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/admin", func(c *gin.Context) {
		c.Set(adminPrincipalContextKey, service.AdminPrincipal{User: model.User{ID: 42}})
		principal, ok := AdminPrincipal(c)
		if !ok || principal.User.ID != 42 {
			c.Status(http.StatusUnauthorized)
			return
		}
		c.Status(http.StatusNoContent)
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
	}
}

func TestForcedPasswordChangeGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		method, path string
		required     bool
		want         int
	}{
		{"GET", "/api/admin/v1/auth/me", true, 204},
		{"GET", "/api/admin/v1/auth/menus", true, 204},
		{"PUT", "/api/admin/v1/auth/password", true, 204},
		{"DELETE", "/api/admin/v1/auth/logout", true, 204},
		{"GET", "/api/admin/v1/users", true, 403},
		{"POST", "/api/admin/v1/business", true, 403},
		{"PATCH", "/api/admin/v1/auth/profile", true, 403},
		{"GET", "/api/admin/v1/auth/security", true, 403},
		{"GET", "/api/admin/v1/auth/sessions", true, 403},
		{"GET", "/api/admin/v1/auth/login-logs", true, 403},
		{"GET", "/api/admin/v1/auth/password", true, 403},
		{"GET", "/api/admin/v1/users", false, 204},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			router := gin.New()
			router.Handle(tt.method, tt.path, func(c *gin.Context) {
				if allowPasswordChangeRequest(c, service.AdminPrincipal{User: model.User{MustChangePassword: tt.required}}) {
					c.Status(http.StatusNoContent)
				}
			})
			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest(tt.method, tt.path, nil))
			if res.Code != tt.want || (tt.want == 403 && !strings.Contains(res.Body.String(), "MUST_CHANGE_PASSWORD")) {
				t.Fatalf("status/body = %d %s; want %d", res.Code, res.Body, tt.want)
			}
		})
	}
}
