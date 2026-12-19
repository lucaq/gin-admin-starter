package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/platform/authz"
)

func TestRequirePermissionFailsClosedBeforeSuperAdminBypass(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enforcer, err := authz.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/protected", func(c *gin.Context) {
		c.Set(adminPrincipalContextKey, service.AdminPrincipal{User: model.User{ID: 1, IsSuperAdmin: true}})
		c.Next()
	}, RequirePermission(enforcer, "user:list"), func(c *gin.Context) { c.Status(http.StatusNoContent) })

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/protected", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestRequireAnyPermissionAllowsAnExplicitAlternative(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enforcer, err := authz.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	if err := enforcer.ReplaceProjection(
		[][]string{{"role:operator", "user:edit"}},
		[][]string{{"user:42", "role:operator"}},
	); err != nil {
		t.Fatal(err)
	}
	if err := enforcer.MarkReady(); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(adminPrincipalContextKey, service.AdminPrincipal{User: model.User{ID: 42}})
		c.Next()
	})
	router.GET("/references", RequireAnyPermission(enforcer, "roles:list", "user:edit"), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/references", nil))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
}

func TestRequireAuthorizationReady(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enforcer, err := authz.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/protected", RequireAuthorizationReady(enforcer), func(c *gin.Context) { c.Status(http.StatusNoContent) })

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/protected", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("unready status = %d", response.Code)
	}
	if err := enforcer.MarkReady(); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/protected", nil))
	if response.Code != http.StatusNoContent {
		t.Fatalf("ready status = %d", response.Code)
	}
}

func TestRequireSuperAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name       string
		superAdmin bool
		wantStatus int
	}{
		{name: "ordinary user", wantStatus: http.StatusForbidden},
		{name: "super administrator", superAdmin: true, wantStatus: http.StatusNoContent},
	} {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			router.GET("/protected", func(c *gin.Context) {
				c.Set(adminPrincipalContextKey, service.AdminPrincipal{User: model.User{ID: 1, IsSuperAdmin: test.superAdmin}})
				c.Next()
			}, RequireSuperAdmin(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/protected", nil))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
		})
	}
}
