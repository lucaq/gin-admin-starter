package service

import (
	"strings"
	"testing"
)

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		password string
		wantErr  bool
	}{
		{"StrongPass123", false},
		{strings.Repeat("a", 71) + "1", false},
		{strings.Repeat("a", 72) + "1", true},
		{strings.Repeat("中", 24) + "a1", true},
		{"short1", true},
		{"中文密码a1", true}, {"中文密码abc123", false}, {" 文本abc123 ", false},
		{strings.Repeat("😀", 7) + "a1", true},
		{"onlyletters", true},
		{"1234567890", true},
	}
	for _, test := range tests {
		if err := ValidatePassword(test.password, 10); (err != nil) != test.wantErr {
			t.Errorf("ValidatePassword(%q) error = %v", test.password, err)
		}
	}
}
