package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

type captchaCacheFake struct {
	values map[string]string
	ttl    time.Duration
	err    error
}

func (c *captchaCacheFake) Put(_ context.Context, id, digest string, ttl time.Duration) error {
	if c.err != nil {
		return c.err
	}
	if c.values == nil {
		c.values = map[string]string{}
	}
	c.values[id], c.ttl = digest, ttl
	return nil
}

func (c *captchaCacheFake) Take(_ context.Context, id string) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	value := c.values[id]
	delete(c.values, id)
	return value, nil
}

func TestCaptchaGenerateAndVerifyOnce(t *testing.T) {
	cache := &captchaCacheFake{}
	service := NewCaptchaService(cache, "12345678901234567890123456789012", 2*time.Minute)
	service.random = bytes.NewReader(bytes.Repeat([]byte{7, 3, 5, 11, 13, 17, 19, 23}, 1024))

	challenge, err := service.Generate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(challenge.CaptchaID) != 32 || challenge.ExpiresIn != 120 || cache.ttl != 2*time.Minute {
		t.Fatalf("challenge = %+v, ttl = %s", challenge, cache.ttl)
	}
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(challenge.Image, prefix) {
		t.Fatalf("image prefix = %q", challenge.Image[:min(len(challenge.Image), 32)])
	}
	imageBytes, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(challenge.Image, prefix))
	if err != nil || !bytes.HasPrefix(imageBytes, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("captcha is not PNG: %v", err)
	}

	answer := answerForDigest(t, "12345678901234567890123456789012", challenge.CaptchaID, cache.values[challenge.CaptchaID])
	if err := service.Verify(context.Background(), challenge.CaptchaID, answer); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if err := service.Verify(context.Background(), challenge.CaptchaID, answer); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("replayed Verify() error = %v", err)
	}
}

func TestCaptchaWrongAnswerConsumesChallenge(t *testing.T) {
	cache := &captchaCacheFake{}
	service := NewCaptchaService(cache, "12345678901234567890123456789012", time.Minute)
	service.random = bytes.NewReader(bytes.Repeat([]byte{2, 4, 6, 8, 10, 12, 14, 16}, 1024))
	challenge, err := service.Generate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	answer := answerForDigest(t, "12345678901234567890123456789012", challenge.CaptchaID, cache.values[challenge.CaptchaID])
	wrong := "0"
	if answer == wrong {
		wrong = "1"
	}
	if err := service.Verify(context.Background(), challenge.CaptchaID, wrong); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("wrong Verify() error = %v", err)
	}
	if err := service.Verify(context.Background(), challenge.CaptchaID, answer); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("consumed Verify() error = %v", err)
	}
}

func TestCaptchaCacheFailureFailsClosed(t *testing.T) {
	service := NewCaptchaService(&captchaCacheFake{err: errors.New("redis down")}, "12345678901234567890123456789012", time.Minute)
	service.random = bytes.NewReader(bytes.Repeat([]byte{1, 2, 3, 4}, 2048))
	if _, err := service.Generate(context.Background()); !errors.Is(err, ErrCaptchaUnavailable) {
		t.Fatalf("Generate() error = %v", err)
	}
	if err := service.Verify(context.Background(), strings.Repeat("a", 32), "1"); !errors.Is(err, ErrCaptchaUnavailable) {
		t.Fatalf("Verify() error = %v", err)
	}
}

func answerForDigest(t *testing.T, secret, id, digest string) string {
	t.Helper()
	for answer := 0; answer <= 81; answer++ {
		candidate := stringDigest(secret, id, answer)
		if hmac.Equal([]byte(candidate), []byte(digest)) {
			return strconv.Itoa(answer)
		}
	}
	t.Fatal("answer digest did not match expected range")
	return ""
}

func stringDigest(secret, id string, answer int) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(id))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(strconv.Itoa(answer)))
	return hex.EncodeToString(mac.Sum(nil))
}
