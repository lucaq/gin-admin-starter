package middleware

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/transport/http/response"
)

// Read through the limit before binding. A JSON decoder may otherwise stop
// at the first complete value even on an oversized chunked request.
func BodyLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		r := c.Request
		if r.Body == nil || r.Body == http.NoBody {
			return
		}
		limit := int64(1 << 20)
		switch path := c.FullPath(); {
		case strings.HasSuffix(path, "/auth/login"), strings.HasSuffix(path, "/auth/refresh"):
			limit = 8192
		case strings.HasPrefix(path, "/api/admin/v1/tasks/"):
			limit = 4096
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
		if int64(len(data)) > limit || r.ContentLength > limit {
			response.Error(c, 413, "PAYLOAD_TOO_LARGE", "request body exceeds limit")
			return
		}
		if err != nil {
			response.Error(c, 400, "VALIDATION_ERROR", "invalid body")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
	}
}
