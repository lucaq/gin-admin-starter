package middleware

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/platform/authz"
	"gin-admin-api/internal/transport/http/response"
)

func RequirePermission(enforcer *authz.Enforcer, permission string) gin.HandlerFunc {
	return RequireAnyPermission(enforcer, permission)
}

// RequireAnyPermission protects shared reference-data reads used by more than
// one management workflow. At least one explicitly declared permission is
// still required; authentication alone never grants access.
func RequireAnyPermission(enforcer *authz.Enforcer, permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if enforcer == nil || !enforcer.Ready() {
			response.Error(c, http.StatusServiceUnavailable, "AUTHORIZATION_UNAVAILABLE", "authorization is temporarily unavailable")
			return
		}
		principal, ok := AdminPrincipal(c)
		if !ok {
			response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
			return
		}
		if principal.User.IsSuperAdmin {
			c.Next()
			return
		}
		subject := fmt.Sprintf("user:%d", principal.User.ID)
		for _, permission := range permissions {
			allowed, err := enforcer.Enforce(c.Request.Context(), subject, permission)
			if err != nil {
				response.Error(c, http.StatusServiceUnavailable, "AUTHORIZATION_UNAVAILABLE", "authorization unavailable")
				return
			}
			if allowed {
				c.Next()
				return
			}
		}
		response.Error(c, http.StatusForbidden, "FORBIDDEN", "permission denied")
	}
}

// RequireAuthorizationReady protects routes that do not require a specific
// action permission (for example account self-service). This ensures a failed
// projection rebuild also fails closed for super administrators and routes
// that would otherwise bypass Casbin.
func RequireAuthorizationReady(enforcer *authz.Enforcer) gin.HandlerFunc {
	return func(c *gin.Context) {
		if enforcer.Sync(c.Request.Context()) != nil || !enforcer.Ready() {
			response.Error(c, http.StatusServiceUnavailable, "AUTHORIZATION_UNAVAILABLE", "authorization is temporarily unavailable")
			return
		}
		c.Request = c.Request.WithContext(authz.WithRevision(c.Request.Context(), enforcer.Revision()))
		c.Next()
	}
}

func RequireSuperAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := AdminPrincipal(c)
		if !ok {
			response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
			return
		}
		if !principal.User.IsSuperAdmin {
			response.Error(c, http.StatusForbidden, "SUPER_ADMIN_REQUIRED", "super administrator permission is required")
			return
		}
		c.Next()
	}
}
