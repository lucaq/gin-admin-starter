package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"gin-admin-api/internal/modules/system/model"
)

func TestPersistenceSecretsNeverMarshal(t *testing.T) {
	u := model.User{PasswordHash: "private-marker"}
	s := model.Session{RefreshTokenHash: "private-marker"}
	for _, x := range []any{u, &u, s, &s, []any{u, s}, map[string]any{"nested": []any{&u, &s}}} {
		b, err := json.Marshal(x)
		if err != nil || strings.Contains(string(b), "private-marker") || strings.Contains(string(b), "Hash") {
			t.Fatal("sensitive model field serialized")
		}
	}
}
