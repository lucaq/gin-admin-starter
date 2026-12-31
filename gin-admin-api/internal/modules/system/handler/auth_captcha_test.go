package handler

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/service"
)

type handlerCaptchaCache struct {
	values map[string]string
}

func (c *handlerCaptchaCache) Put(_ context.Context, id, digest string, _ time.Duration) error {
	if c.values == nil {
		c.values = map[string]string{}
	}
	c.values[id] = digest
	return nil
}

func (c *handlerCaptchaCache) Take(_ context.Context, id string) (string, error) {
	value := c.values[id]
	delete(c.values, id)
	return value, nil
}

func TestCaptchaEndpointAndInvalidLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "12345678901234567890123456789012"
	cache := &handlerCaptchaCache{}
	captchaService := service.NewCaptchaService(cache, secret, time.Minute)
	handler := NewAdminAuthHandler(&service.AdminAuthService{}, nil, captchaService)
	router := gin.New()
	router.GET("/captcha", handler.Captcha)
	router.POST("/login", handler.Login)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/captcha", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("GET captcha status = %d, body = %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("Cache-Control = %q", response.Header().Get("Cache-Control"))
	}
	var envelope struct {
		Data service.CaptchaChallenge `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	correct := captchaAnswer(t, secret, envelope.Data.CaptchaID, cache.values[envelope.Data.CaptchaID])
	password := rand.Text()
	wrong := (correct + 1) % 82
	payload := fmt.Sprintf(`{"username":"operator","password":%q,"captcha_id":%q,"captcha_answer":%q}`, password, envelope.Data.CaptchaID, strconv.Itoa(wrong))
	response = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"CAPTCHA_INVALID"`) {
		t.Fatalf("wrong captcha status = %d, body = %s", response.Code, response.Body.String())
	}

	payload = fmt.Sprintf(`{"username":"operator","password":%q,"captcha_id":%q,"captcha_answer":%q}`, password, envelope.Data.CaptchaID, strconv.Itoa(correct))
	response = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"CAPTCHA_INVALID"`) {
		t.Fatalf("replayed captcha status = %d, body = %s", response.Code, response.Body.String())
	}
}

func captchaAnswer(t *testing.T, secret, id, digest string) int {
	t.Helper()
	for answer := 0; answer <= 81; answer++ {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(id))
		_, _ = mac.Write([]byte{0})
		_, _ = mac.Write([]byte(strconv.Itoa(answer)))
		if hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(digest)) {
			return answer
		}
	}
	t.Fatal("captcha digest did not contain an answer from 0 to 81")
	return 0
}
