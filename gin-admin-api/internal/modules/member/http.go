package member

import (
	"errors"
	"net/http"
	"strings"

	"gin-admin-api/internal/transport/http/response"
	"github.com/gin-gonic/gin"
)

const principalKey = "member_principal"

func respondError(c *gin.Context, e error) {
	switch {
	case errors.Is(e, ErrInvalid):
		response.Error(c, http.StatusUnauthorized, "SESSION_INVALID", "member credentials or session invalid")
	case errors.Is(e, ErrRateLimited):
		response.Error(c, http.StatusTooManyRequests, "RATE_LIMITED", "too many login attempts")
	default:
		response.Error(c, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "member authentication unavailable")
	}
}
func (s *Service) RegisterPublic(g *gin.RouterGroup) {
	g.POST("/auth/login", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var form struct {
			Username string `json:"username" binding:"required,max=64"`
			Password string `json:"password" binding:"required,max=72"`
		}
		if c.ShouldBindJSON(&form) != nil {
			response.Error(c, 400, "VALIDATION_ERROR", "invalid login request")
			return
		}
		pair, e := s.Login(c.Request.Context(), form.Username, form.Password, c.ClientIP())
		if e != nil {
			respondError(c, e)
			return
		}
		response.OK(c, pair)
	})
	g.POST("/auth/refresh", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var form struct {
			RefreshToken string `json:"refresh_token" binding:"required,max=512"`
		}
		if c.ShouldBindJSON(&form) != nil {
			response.Error(c, 400, "VALIDATION_ERROR", "invalid refresh request")
			return
		}
		pair, e := s.Refresh(c.Request.Context(), form.RefreshToken)
		if e != nil {
			respondError(c, e)
			return
		}
		response.OK(c, pair)
	})
}
func (s *Service) AuthenticateMember(c *gin.Context) {
	scheme, raw, ok := strings.Cut(c.GetHeader("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(raw) == "" {
		respondError(c, ErrInvalid)
		return
	}
	p, e := s.Authenticate(c.Request.Context(), strings.TrimSpace(raw))
	if e != nil {
		respondError(c, e)
		return
	}
	c.Set(principalKey, p)
	c.Next()
}
func MemberPrincipal(c *gin.Context) (Principal, bool) {
	p, ok := c.Get(principalKey)
	if !ok {
		return Principal{}, false
	}
	value, ok := p.(Principal)
	return value, ok
}
func (s *Service) RegisterAuthenticated(g *gin.RouterGroup) {
	g.DELETE("/auth/logout", func(c *gin.Context) {
		p, ok := MemberPrincipal(c)
		if !ok {
			respondError(c, ErrInvalid)
			return
		}
		if e := s.Logout(c.Request.Context(), p); e != nil {
			respondError(c, e)
			return
		}
		response.NoContent(c)
	})
	g.GET("/auth/me", func(c *gin.Context) {
		p, ok := MemberPrincipal(c)
		if !ok {
			respondError(c, ErrInvalid)
			return
		}
		response.OK(c, gin.H{"id": p.MemberID})
	})
}
