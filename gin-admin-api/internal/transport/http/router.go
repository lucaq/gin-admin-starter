package httptransport

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/config"
	adminroutes "gin-admin-api/internal/transport/http/admin"
	approutes "gin-admin-api/internal/transport/http/app"
	appmiddleware "gin-admin-api/internal/transport/http/middleware"
	"gin-admin-api/internal/transport/http/response"
)

type Readiness interface {
	Ready() bool
}

type Dependencies struct {
	Admin adminroutes.Dependencies
	App   approutes.Dependencies
}

func NewRouter(cfg config.Config, log *slog.Logger, readiness Readiness, dependencies ...Dependencies) (*gin.Engine, error) {
	if cfg.App.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	router := gin.New()
	if err := router.SetTrustedProxies(cfg.App.TrustedProxies); err != nil {
		return nil, err
	}
	router.Use(appmiddleware.RequestID())
	router.Use(appmiddleware.Recovery(log))
	router.Use(appmiddleware.AccessLog(log))
	router.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.App.AllowedOrigins,
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowHeaders:     []string{"Authorization", "Content-Type", "X-Request-ID", "X-Request-Mode", "Idempotency-Key"},
		ExposeHeaders:    []string{"X-Request-ID", "X-Session-Cleanup"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	var deps Dependencies
	if len(dependencies) > 0 {
		deps = dependencies[0]
	}
	registerProbes(router, readiness, deps)
	adminroutes.Register(router, deps.Admin)
	approutes.Register(router, deps.App)

	router.NoRoute(func(c *gin.Context) {
		response.Error(c, http.StatusNotFound, "NOT_FOUND", "resource not found")
	})
	return router, nil
}

func registerProbes(router *gin.Engine, readiness Readiness, dependencies Dependencies) {
	router.GET("/healthz", func(c *gin.Context) {
		response.OK(c, gin.H{"status": "ok"})
	})
	router.GET("/readyz", func(c *gin.Context) {
		if readiness == nil || !readiness.Ready() {
			response.Error(c, 503, "NOT_READY", "service dependencies are not ready")
			return
		}
		response.OK(c, gin.H{"status": "ready"})
	})
	router.GET("/readyz/admin", func(c *gin.Context) {
		authorizationReady := false
		if dependencies.Admin.Authorizer != nil {
			authorizationReady = dependencies.Admin.Authorizer.Sync(c.Request.Context()) == nil && dependencies.Admin.Authorizer.Ready()
		}
		if readiness == nil || !readiness.Ready() || !authorizationReady {
			response.Error(c, http.StatusServiceUnavailable, "NOT_READY", "service dependencies are not ready")
			return
		}
		response.OK(c, gin.H{"status": "ready"})
	})
}
