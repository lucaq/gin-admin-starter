// Package admin owns the HTTP boundary for back-office APIs. Only admin
// authentication and authorization middleware may be mounted in this group.
package admin

import (
	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/handler"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/platform/authz"
	appmiddleware "gin-admin-api/internal/transport/http/middleware"
)

const Prefix = "/api/admin/v1"

// RouteRegistrar lets a business module expose its admin use cases without
// moving the module's model, repository or domain rules into the transport
// layer. A module can provide a separate app registrar for customer use cases.
type RouteRegistrar func(*gin.RouterGroup)

type Dependencies struct {
	AuthHandler         *handler.AdminAuthHandler
	UserHandler         *handler.UserHandler
	RoleHandler         *handler.RoleHandler
	PermissionHandler   *handler.PermissionHandler
	OrganizationHandler *handler.OrganizationHandler
	DictionaryHandler   *handler.DictionaryHandler
	MonitoringHandler   *handler.MonitoringHandler
	AuthService         *service.AdminAuthService
	AuditService        *service.AuditService
	Authorizer          *authz.Enforcer
	Modules             []RouteRegistrar
}

func Register(router *gin.Engine, dependencies Dependencies) {
	group := router.Group(Prefix)
	registerSystemRoutes(group, dependencies)
	if dependencies.AuthService == nil || dependencies.Authorizer == nil {
		return
	}
	business := group.Group("")
	business.Use(appmiddleware.RequireAuthorizationReady(dependencies.Authorizer), appmiddleware.AuthenticateAdmin(dependencies.AuthService), appmiddleware.BodyLimit())
	for _, register := range dependencies.Modules {
		if register != nil {
			register(business)
		}
	}
}

func registerSystemRoutes(admin *gin.RouterGroup, dependencies Dependencies) {
	if dependencies.AuthHandler == nil || dependencies.AuthService == nil || dependencies.Authorizer == nil {
		return
	}
	auth := admin.Group("/auth")
	auth.GET("/captcha", dependencies.AuthHandler.Captcha)
	auth.POST("/login", appmiddleware.RequireAuthorizationReady(dependencies.Authorizer), appmiddleware.BodyLimit(), dependencies.AuthHandler.Login)
	auth.POST("/refresh", appmiddleware.RequireAuthorizationReady(dependencies.Authorizer), appmiddleware.BodyLimit(), dependencies.AuthHandler.Refresh)

	protected := auth.Group("")
	protected.Use(appmiddleware.RequireAuthorizationReady(dependencies.Authorizer), appmiddleware.AuthenticateAdmin(dependencies.AuthService), appmiddleware.BodyLimit())
	protected.DELETE("/logout", dependencies.AuthHandler.Logout)
	protected.GET("/me", dependencies.AuthHandler.Me)
	protected.GET("/menus", dependencies.AuthHandler.Menus)
	protected.PATCH("/profile", audit(dependencies, "account:profile", "account"), dependencies.AuthHandler.UpdateProfile)
	protected.PUT("/password", audit(dependencies, "account:password", "account"), dependencies.AuthHandler.ChangePassword)
	protected.GET("/security", dependencies.AuthHandler.Security)
	protected.GET("/sessions", dependencies.AuthHandler.Sessions)
	protected.DELETE("/sessions/:id", dependencies.AuthHandler.RevokeSession)
	protected.GET("/login-logs", dependencies.AuthHandler.LoginLogs)

	management := admin.Group("")
	management.Use(appmiddleware.RequireAuthorizationReady(dependencies.Authorizer), appmiddleware.AuthenticateAdmin(dependencies.AuthService), appmiddleware.BodyLimit())
	registerUserRoutes(management, dependencies)
	registerRoleRoutes(management, dependencies)
	registerPermissionRoutes(management, dependencies)
	registerOrganizationRoutes(management, dependencies)
	registerDictionaryRoutes(management, dependencies)
	registerMonitoringRoutes(management, dependencies)
}

func registerDictionaryRoutes(group *gin.RouterGroup, dependencies Dependencies) {
	if dependencies.DictionaryHandler == nil {
		return
	}
	dictionaries := group.Group("/dictionaries")
	dictionaries.GET("/values/:code", dependencies.DictionaryHandler.ActiveItems)
	dictionaries.GET("", appmiddleware.RequireAnyPermission(dependencies.Authorizer, "dict:list", "dict:add", "dict:edit", "dict:del"), dependencies.DictionaryHandler.Types)
	dictionaries.POST("", appmiddleware.RequirePermission(dependencies.Authorizer, "dict:add"), audit(dependencies, "dictionary:create", "dictionary"), dependencies.DictionaryHandler.CreateType)
	dictionaries.PUT("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "dict:edit"), audit(dependencies, "dictionary:update", "dictionary"), dependencies.DictionaryHandler.UpdateType)
	dictionaries.DELETE("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "dict:del"), audit(dependencies, "dictionary:delete", "dictionary"), dependencies.DictionaryHandler.DeleteType)
	dictionaries.GET("/:id/items", appmiddleware.RequireAnyPermission(dependencies.Authorizer, "dict:list", "dict:add", "dict:edit", "dict:del"), dependencies.DictionaryHandler.Items)
	dictionaries.POST("/:id/items", appmiddleware.RequirePermission(dependencies.Authorizer, "dict:add"), audit(dependencies, "dictionary-item:create", "dictionary_item"), dependencies.DictionaryHandler.CreateItem)
	dictionaryItems := group.Group("/dictionary-items")
	dictionaryItems.PUT("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "dict:edit"), audit(dependencies, "dictionary-item:update", "dictionary_item"), dependencies.DictionaryHandler.UpdateItem)
	dictionaryItems.DELETE("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "dict:del"), audit(dependencies, "dictionary-item:delete", "dictionary_item"), dependencies.DictionaryHandler.DeleteItem)
}

func registerUserRoutes(group *gin.RouterGroup, dependencies Dependencies) {
	if dependencies.UserHandler == nil {
		return
	}
	users := group.Group("/users")
	users.GET("", appmiddleware.RequireAnyPermission(dependencies.Authorizer, "user:list", "user:add", "user:edit", "user:del", "user:reset"), dependencies.UserHandler.List)
	users.GET("/:id", appmiddleware.RequireAnyPermission(dependencies.Authorizer, "user:list", "user:add", "user:edit", "user:del", "user:reset"), dependencies.UserHandler.Detail)
	users.POST("", appmiddleware.RequirePermission(dependencies.Authorizer, "user:add"), audit(dependencies, "user:create", "user"), dependencies.UserHandler.Create)
	users.PUT("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "user:edit"), audit(dependencies, "user:update", "user"), dependencies.UserHandler.Update)
	users.PATCH("/:id/status", appmiddleware.RequirePermission(dependencies.Authorizer, "user:edit"), audit(dependencies, "user:status", "user"), dependencies.UserHandler.SetStatus)
	users.DELETE("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "user:del"), audit(dependencies, "user:delete", "user"), dependencies.UserHandler.Delete)
	users.POST("/:id/reset-password", appmiddleware.RequirePermission(dependencies.Authorizer, "user:reset"), audit(dependencies, "user:reset-password", "user"), dependencies.UserHandler.ResetPassword)
}

func registerRoleRoutes(group *gin.RouterGroup, dependencies Dependencies) {
	if dependencies.RoleHandler == nil {
		return
	}
	roles := group.Group("/roles")
	roles.GET("", appmiddleware.RequireAnyPermission(dependencies.Authorizer, "roles:list", "roles:add", "roles:edit", "roles:del", "user:add", "user:edit"), dependencies.RoleHandler.List)
	roles.GET("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "roles:list"), dependencies.RoleHandler.Get)
	roles.POST("", appmiddleware.RequirePermission(dependencies.Authorizer, "roles:add"), audit(dependencies, "role:create", "role"), dependencies.RoleHandler.Create)
	roles.PUT("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "roles:edit"), audit(dependencies, "role:update", "role"), dependencies.RoleHandler.Update)
	roles.PATCH("/:id/status", appmiddleware.RequirePermission(dependencies.Authorizer, "roles:edit"), audit(dependencies, "role:status", "role"), dependencies.RoleHandler.SetStatus)
	roles.PUT("/:id/permissions", appmiddleware.RequirePermission(dependencies.Authorizer, "roles:edit"), audit(dependencies, "role:permissions", "role"), dependencies.RoleHandler.ReplacePermissions)
	roles.DELETE("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "roles:del"), audit(dependencies, "role:delete", "role"), dependencies.RoleHandler.Delete)
}

func registerPermissionRoutes(group *gin.RouterGroup, dependencies Dependencies) {
	if dependencies.PermissionHandler == nil {
		return
	}
	nodes := group.Group("/permission-nodes")
	nodes.GET("", appmiddleware.RequireAnyPermission(dependencies.Authorizer, "menu:list", "menu:add", "menu:edit", "menu:del", "roles:list", "roles:edit"), dependencies.PermissionHandler.List)
	nodes.GET("/tree", appmiddleware.RequireAnyPermission(dependencies.Authorizer, "menu:list", "menu:add", "menu:edit", "menu:del", "roles:list", "roles:edit"), dependencies.PermissionHandler.Tree)
	nodes.POST("", appmiddleware.RequirePermission(dependencies.Authorizer, "menu:add"), appmiddleware.RequireSuperAdmin(), audit(dependencies, "permission:create", "permission"), dependencies.PermissionHandler.Create)
	nodes.PUT("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "menu:edit"), appmiddleware.RequireSuperAdmin(), audit(dependencies, "permission:update", "permission"), dependencies.PermissionHandler.Update)
	nodes.PATCH("/:id/status", appmiddleware.RequirePermission(dependencies.Authorizer, "menu:edit"), appmiddleware.RequireSuperAdmin(), audit(dependencies, "permission:status", "permission"), dependencies.PermissionHandler.SetStatus)
	nodes.DELETE("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "menu:del"), appmiddleware.RequireSuperAdmin(), audit(dependencies, "permission:delete", "permission"), dependencies.PermissionHandler.Delete)
}

func registerOrganizationRoutes(group *gin.RouterGroup, dependencies Dependencies) {
	if dependencies.OrganizationHandler == nil {
		return
	}
	departments := group.Group("/departments")
	departments.GET("", appmiddleware.RequireAnyPermission(dependencies.Authorizer, "dept:list", "dept:add", "dept:edit", "dept:del", "user:add", "user:edit", "roles:add", "roles:edit"), dependencies.OrganizationHandler.Departments)
	departments.POST("", appmiddleware.RequirePermission(dependencies.Authorizer, "dept:add"), audit(dependencies, "department:create", "department"), dependencies.OrganizationHandler.CreateDepartment)
	departments.PUT("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "dept:edit"), audit(dependencies, "department:update", "department"), dependencies.OrganizationHandler.UpdateDepartment)
	departments.PATCH("/:id/status", appmiddleware.RequirePermission(dependencies.Authorizer, "dept:edit"), audit(dependencies, "department:status", "department"), dependencies.OrganizationHandler.SetDepartmentStatus)
	departments.DELETE("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "dept:del"), audit(dependencies, "department:delete", "department"), dependencies.OrganizationHandler.DeleteDepartment)

	jobs := group.Group("/jobs")
	jobs.GET("", appmiddleware.RequireAnyPermission(dependencies.Authorizer, "job:list", "job:add", "job:edit", "job:del", "user:add", "user:edit"), dependencies.OrganizationHandler.Jobs)
	jobs.POST("", appmiddleware.RequirePermission(dependencies.Authorizer, "job:add"), audit(dependencies, "job:create", "job"), dependencies.OrganizationHandler.CreateJob)
	jobs.PUT("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "job:edit"), audit(dependencies, "job:update", "job"), dependencies.OrganizationHandler.UpdateJob)
	jobs.PATCH("/:id/status", appmiddleware.RequirePermission(dependencies.Authorizer, "job:edit"), audit(dependencies, "job:status", "job"), dependencies.OrganizationHandler.SetJobStatus)
	jobs.DELETE("/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "job:del"), audit(dependencies, "job:delete", "job"), dependencies.OrganizationHandler.DeleteJob)
}

func registerMonitoringRoutes(group *gin.RouterGroup, dependencies Dependencies) {
	if dependencies.MonitoringHandler == nil {
		return
	}
	group.GET("/sessions", appmiddleware.RequirePermission(dependencies.Authorizer, "online:kick"), dependencies.MonitoringHandler.OnlineSessions)
	group.DELETE("/sessions/:id", appmiddleware.RequirePermission(dependencies.Authorizer, "online:kick"), audit(dependencies, "session:kick", "session"), dependencies.MonitoringHandler.ForceLogout)
	group.GET("/operation-logs", appmiddleware.RequirePermission(dependencies.Authorizer, "log:list"), dependencies.MonitoringHandler.OperationLogs)
}

func audit(dependencies Dependencies, action, resourceType string) gin.HandlerFunc {
	if dependencies.AuditService == nil {
		return func(c *gin.Context) { c.Next() }
	}
	return appmiddleware.Audit(dependencies.AuditService, action, resourceType)
}
