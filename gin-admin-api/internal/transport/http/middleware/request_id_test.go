package middleware

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

func TestRequestIDOwnedByServer(t *testing.T) {
	router := gin.New()
	router.Use(RequestID())
	var last string
	for range 2 {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set(requestIDHeader, "client-supplied")
		router.ServeHTTP(w, req)
		id := w.Header().Get(requestIDHeader)
		if len(id) != 32 || id == last {
			t.Fatal("expected unique server identifier")
		}
		last = id
	}
}
