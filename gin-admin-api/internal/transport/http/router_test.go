package httptransport

import (
	"bytes"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/system/handler"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/platform/authz"
	platformlogger "gin-admin-api/internal/platform/logger"
	adminroutes "gin-admin-api/internal/transport/http/admin"
	approutes "gin-admin-api/internal/transport/http/app"
)

type readinessStub bool

func (r readinessStub) Ready() bool { return bool(r) }

func TestHealthAndReadiness(t *testing.T) {
	t.Setenv("ADMIN_JWT_SECRET", "12345678901234567890123456789012")
	t.Setenv("MEMBER_JWT_SECRET", "56789012345678901234567890123456")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	router, err := NewRouter(cfg, platformlogger.NewWithWriter("test", &bytes.Buffer{}), readinessStub(true))
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	for _, path := range []string{"/healthz", "/readyz"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, body = %s", path, response.Code, response.Body.String())
		}
		if response.Header().Get("X-Request-ID") == "" {
			t.Errorf("GET %s did not return request id", path)
		}
	}
	for _, path := range []string{"/api/admin/v1/ping", "/api/app/v1/ping", "/api/health", "/api/status", "/api/env"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", path, response.Code)
		}
	}
}

func TestReadinessIncludesAuthorizationProjection(t *testing.T) {
	t.Setenv("ADMIN_JWT_SECRET", "12345678901234567890123456789012")
	t.Setenv("MEMBER_JWT_SECRET", "56789012345678901234567890123456")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := authz.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(cfg, platformlogger.NewWithWriter("test", &bytes.Buffer{}), readinessStub(true), Dependencies{Admin: adminroutes.Dependencies{Authorizer: enforcer}})
	if err != nil {
		t.Fatal(err)
	}

	public := httptest.NewRecorder()
	router.ServeHTTP(public, httptest.NewRequest("GET", "/readyz", nil))
	if public.Code != 200 {
		t.Fatal("admin failure affected public readiness")
	}
	request := httptest.NewRequest(http.MethodGet, "/readyz/admin", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("unready projection status = %d", response.Code)
	}
	if err := enforcer.MarkReady(); err != nil {
		t.Fatal(err)
	}
	request = httptest.NewRequest(http.MethodGet, "/readyz/admin", nil)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("ready projection status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestLoginFailsClosedWhileAuthorizationProjectionIsUnready(t *testing.T) {
	t.Setenv("ADMIN_JWT_SECRET", "12345678901234567890123456789012")
	t.Setenv("MEMBER_JWT_SECRET", "56789012345678901234567890123456")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := authz.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(cfg, platformlogger.NewWithWriter("test", &bytes.Buffer{}), readinessStub(true), Dependencies{
		Admin: adminroutes.Dependencies{AuthHandler: &handler.AdminAuthHandler{}, AuthService: &service.AdminAuthService{}, Authorizer: enforcer},
	})
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/admin/v1/auth/login", strings.NewReader(`{"username":"operator","password":"`+rand.Text()+`"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), `"code":"AUTHORIZATION_UNAVAILABLE"`) {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestNotReady(t *testing.T) {
	t.Setenv("ADMIN_JWT_SECRET", "12345678901234567890123456789012")
	t.Setenv("MEMBER_JWT_SECRET", "56789012345678901234567890123456")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	router, err := NewRouter(cfg, platformlogger.NewWithWriter("test", &bytes.Buffer{}), readinessStub(false))
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"code":"NOT_READY"`) {
		t.Fatalf("body = %s", response.Body.String())
	}
}

func TestAdminAndAppModuleRoutesUseSeparatePrefixes(t *testing.T) {
	t.Setenv("ADMIN_JWT_SECRET", "12345678901234567890123456789012")
	t.Setenv("MEMBER_JWT_SECRET", "56789012345678901234567890123456")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := authz.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	if err := enforcer.MarkReady(); err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(cfg, platformlogger.NewWithWriter("test", &bytes.Buffer{}), readinessStub(true), Dependencies{
		Admin: adminroutes.Dependencies{AuthService: &service.AdminAuthService{}, Authorizer: enforcer, Modules: []adminroutes.RouteRegistrar{
			func(group *gin.RouterGroup) {
				group.GET("/catalog", func(c *gin.Context) { c.Status(http.StatusNoContent) })
			},
		}},
		App: approutes.Dependencies{PublicModules: []approutes.RouteRegistrar{
			func(group *gin.RouterGroup) {
				group.GET("/catalog", func(c *gin.Context) { c.Status(http.StatusNoContent) })
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/admin/v1/catalog", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("admin module status = %d, want protected route", response.Code)
	}
	for _, path := range []string{"/api/app/v1/catalog"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNoContent {
			t.Fatalf("GET %s status = %d", path, response.Code)
		}
	}
}

func TestAuthenticatedAppRoutesRequireMemberMiddleware(t *testing.T) {
	t.Setenv("ADMIN_JWT_SECRET", "12345678901234567890123456789012")
	t.Setenv("MEMBER_JWT_SECRET", "56789012345678901234567890123456")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	register := func(group *gin.RouterGroup) {
		group.GET("/orders", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	}
	withoutMemberAuth, err := NewRouter(cfg, platformlogger.NewWithWriter("test", &bytes.Buffer{}), readinessStub(true), Dependencies{
		App: approutes.Dependencies{AuthenticatedModules: []approutes.RouteRegistrar{register}},
	})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	withoutMemberAuth.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/app/v1/orders", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("app route without member auth status = %d, want 404", response.Code)
	}

	withMemberAuth, err := NewRouter(cfg, platformlogger.NewWithWriter("test", &bytes.Buffer{}), readinessStub(true), Dependencies{
		App: approutes.Dependencies{
			AuthenticateMember:   func(c *gin.Context) { c.Next() },
			AuthenticatedModules: []approutes.RouteRegistrar{register},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	withMemberAuth.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/app/v1/orders", nil))
	if response.Code != http.StatusNoContent {
		t.Fatalf("app route with member auth status = %d", response.Code)
	}
}
