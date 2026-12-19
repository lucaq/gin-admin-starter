package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"

	platformcaptcha "gin-admin-api/internal/platform/captcha"
)

var (
	ErrCaptchaInvalid     = errors.New("captcha is invalid or expired")
	ErrCaptchaUnavailable = errors.New("captcha service is unavailable")
)

type CaptchaCache interface {
	Put(context.Context, string, string, time.Duration) error
	Take(context.Context, string) (string, error)
}

type CaptchaService struct {
	cache  CaptchaCache
	secret []byte
	ttl    time.Duration
	random io.Reader
}

type CaptchaChallenge struct {
	CaptchaID string `json:"captcha_id"`
	Image     string `json:"image"`
	ExpiresIn int64  `json:"expires_in"`
}

func NewCaptchaService(cache CaptchaCache, secret string, ttl time.Duration) *CaptchaService {
	return &CaptchaService{cache: cache, secret: []byte(secret), ttl: ttl, random: rand.Reader}
}

func (s *CaptchaService) Generate(ctx context.Context) (CaptchaChallenge, error) {
	if s == nil || s.cache == nil || len(s.secret) < 32 || s.ttl <= 0 {
		return CaptchaChallenge{}, ErrCaptchaUnavailable
	}
	expression, answer, err := arithmeticChallenge(s.random)
	if err != nil {
		return CaptchaChallenge{}, fmt.Errorf("%w: generate expression", ErrCaptchaUnavailable)
	}
	id, err := captchaIdentifier(s.random)
	if err != nil {
		return CaptchaChallenge{}, fmt.Errorf("%w: generate identifier", ErrCaptchaUnavailable)
	}
	imageBytes, err := platformcaptcha.Render(expression, s.random)
	if err != nil {
		return CaptchaChallenge{}, fmt.Errorf("%w: render image", ErrCaptchaUnavailable)
	}
	if err := s.cache.Put(ctx, id, s.digest(id, strconv.Itoa(answer)), s.ttl); err != nil {
		return CaptchaChallenge{}, fmt.Errorf("%w: store challenge", ErrCaptchaUnavailable)
	}
	return CaptchaChallenge{
		CaptchaID: id,
		Image:     "data:image/png;base64," + base64.StdEncoding.EncodeToString(imageBytes),
		ExpiresIn: int64(s.ttl.Seconds()),
	}, nil
}

func (s *CaptchaService) Verify(ctx context.Context, id, answer string) error {
	if s == nil || s.cache == nil || len(s.secret) < 32 {
		return ErrCaptchaUnavailable
	}
	id, answer = strings.TrimSpace(id), strings.TrimSpace(answer)
	if len(id) != 32 || len(answer) == 0 || len(answer) > 3 {
		return ErrCaptchaInvalid
	}
	if _, err := hex.DecodeString(id); err != nil {
		return ErrCaptchaInvalid
	}
	parsed, err := strconv.Atoi(answer)
	if err != nil || parsed < 0 || parsed > 81 {
		return ErrCaptchaInvalid
	}
	stored, err := s.cache.Take(ctx, id)
	if err != nil {
		return fmt.Errorf("%w: consume challenge", ErrCaptchaUnavailable)
	}
	if stored == "" {
		return ErrCaptchaInvalid
	}
	expected := s.digest(id, strconv.Itoa(parsed))
	if subtle.ConstantTimeCompare([]byte(stored), []byte(expected)) != 1 {
		return ErrCaptchaInvalid
	}
	return nil
}

func (s *CaptchaService) digest(id, answer string) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(id))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(answer))
	return hex.EncodeToString(mac.Sum(nil))
}

func arithmeticChallenge(random io.Reader) (string, int, error) {
	operation, err := secureInt(random, 3)
	if err != nil {
		return "", 0, err
	}
	left, err := secureInt(random, 9)
	if err != nil {
		return "", 0, err
	}
	right, err := secureInt(random, 9)
	if err != nil {
		return "", 0, err
	}
	left++
	right++
	switch operation {
	case 0:
		return fmt.Sprintf("%d + %d = ?", left, right), left + right, nil
	case 1:
		if left < right {
			left, right = right, left
		}
		return fmt.Sprintf("%d - %d = ?", left, right), left - right, nil
	default:
		return fmt.Sprintf("%d × %d = ?", left, right), left * right, nil
	}
}

func secureInt(random io.Reader, maximum int64) (int, error) {
	value, err := rand.Int(random, big.NewInt(maximum))
	if err != nil {
		return 0, err
	}
	return int(value.Int64()), nil
}

func captchaIdentifier(random io.Reader) (string, error) {
	value := make([]byte, 16)
	if _, err := io.ReadFull(random, value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}
