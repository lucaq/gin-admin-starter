package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/transport/http/response"
)

const adminPrincipalContextKey = "admin_principal"

func AuthenticateAdmin(authService *service.AdminAuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		authorization := c.GetHeader("Authorization")
		parts := strings.SplitN(authorization, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
			return
		}
		principal, err := authService.Authenticate(c.Request.Context(), strings.TrimSpace(parts[1]), c.GetHeader("X-Request-Mode") == "background")
		if errors.Is(err, service.ErrSessionUnavailable) {
			response.Error(c, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "session service is unavailable")
			return
		}
		if err != nil {
			response.Error(c, http.StatusUnauthorized, "SESSION_INVALID", "session is invalid or expired")
			return
		}
		c.Set(adminPrincipalContextKey, principal)
		if !allowPasswordChangeRequest(c, principal) {
			return
		}
		c.Next()
	}
}

func AdminPrincipal(c *gin.Context) (service.AdminPrincipal, bool) {
	value, exists := c.Get(adminPrincipalContextKey)
	if !exists {
		return service.AdminPrincipal{}, false
	}
	principal, ok := value.(service.AdminPrincipal)
	return principal, ok
}

// The default is to deny all authenticated admin operations until the
// initial/reset password has been changed. Only bootstrap, password change
// and logout are exempt; app/member authentication is a separate realm.
func allowPasswordChangeRequest(c *gin.Context, principal service.AdminPrincipal) bool {
	if !principal.User.MustChangePassword {
		return true
	}
	switch c.Request.Method + " " + c.FullPath() {
	case "GET /api/admin/v1/auth/me", "GET /api/admin/v1/auth/menus",
		"PUT /api/admin/v1/auth/password", "DELETE /api/admin/v1/auth/logout":
		return true
	default:
		response.Error(c, http.StatusForbidden, "MUST_CHANGE_PASSWORD", "change your password before using admin APIs")
		return false
	}
}
