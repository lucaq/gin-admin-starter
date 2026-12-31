package middleware

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestNoRawPanicOrPath(t *testing.T) {
	old, mode := gin.DefaultErrorWriter, gin.Mode()
	defer func() { gin.DefaultErrorWriter = old; gin.SetMode(mode) }()
	for _, env := range []string{gin.DebugMode, gin.ReleaseMode} {
		gin.SetMode(env)
		var out bytes.Buffer
		gin.DefaultErrorWriter = &out
		log := slog.New(slog.NewTextHandler(&out, nil))
		router := gin.New()
		router.Use(RequestID(), Recovery(log), AccessLog(log))
		router.GET("/panic", func(c *gin.Context) { panic("secret-marker") })
		for path, status := range map[string]int{"/panic": 500, "/secret-marker": 404} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest("GET", path, nil)
			req.Header.Set("Cookie", "secret-marker")
			router.ServeHTTP(w, req)
			if strings.Contains(out.String()+w.Body.String(), "secret-marker") || w.Code != status || w.Header().Get("X-Request-ID") == "" {
				t.Fatal("unsafe response or log")
			}
		}
	}
}

func TestActualBodyLimit(t *testing.T) {
	for path, limit := range map[string]int{"/api/admin/v1/users": 1 << 20, "/api/admin/v1/tasks/jobs/x": 4096, "/api/admin/v1/auth/login": 8192, "/api/app/v1/auth/refresh": 8192} {
		router := gin.New()
		calls := 0
		router.POST(path, BodyLimit(), func(c *gin.Context) { calls++; c.Status(204) })
		for _, chunked := range []bool{false, true} {
			for n := limit - 1; n <= limit+1; n++ {
				req := httptest.NewRequest("POST", path, strings.NewReader("{}"+strings.Repeat(" ", n-2)))
				if chunked {
					req.ContentLength = -1
					req.TransferEncoding = []string{"chunked"}
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				if n > limit && (w.Code != 413 || !strings.Contains(w.Body.String(), "PAYLOAD_TOO_LARGE")) || n <= limit && w.Code != 204 {
					t.Fatalf("%s %d %d", path, n, w.Code)
				}
			}
		}
		if calls != 4 {
			t.Fatal("oversized request reached handler")
		}
	}
}
