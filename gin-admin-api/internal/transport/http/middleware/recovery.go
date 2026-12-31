package middleware

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/transport/http/response"
)

func Recovery(log *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, recovered any) {
		// Never serialize the recovered value: a panic may contain request data,
		// credentials, or another secret supplied by an upstream dependency.
		log.ErrorContext(c.Request.Context(), "panic recovered",
			"request_id", response.RequestID(c),
			"panic_type", fmt.Sprintf("%T", recovered),
		)
		response.Error(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	})
}
