// Package app owns the HTTP boundary for customer-facing APIs. App/member
// authentication belongs here and must not reuse the admin security realm.
package app

import "github.com/gin-gonic/gin"
import "gin-admin-api/internal/transport/http/middleware"

const Prefix = "/api/app/v1"

// RouteRegistrar is the app-facing counterpart of the admin registrar. The
// member module registers authentication here; product/order modules can
// register their customer use cases independently.
type RouteRegistrar func(*gin.RouterGroup)

type Dependencies struct {
	PublicModules        []RouteRegistrar
	AuthenticatedModules []RouteRegistrar
	// AuthenticateMember must be supplied by the member identity module. An
	// admin authenticator must never be injected into the app boundary.
	AuthenticateMember gin.HandlerFunc
}

func Register(router *gin.Engine, dependencies Dependencies) {
	group := router.Group(Prefix)
	for _, register := range dependencies.PublicModules {
		if register != nil {
			register(group.Group("", middleware.BodyLimit()))
		}
	}
	if dependencies.AuthenticateMember == nil {
		return
	}
	protected := group.Group("")
	protected.Use(dependencies.AuthenticateMember, middleware.BodyLimit())
	for _, register := range dependencies.AuthenticatedModules {
		if register != nil {
			register(protected)
		}
	}
}
