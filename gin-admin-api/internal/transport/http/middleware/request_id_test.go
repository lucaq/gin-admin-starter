package middleware

import "testing"

func TestValidRequestID(t *testing.T) {
	for _, value := range []string{"request-123", "trace_abc.42"} {
		if !validRequestID(value) {
			t.Errorf("validRequestID(%q) = false", value)
		}
	}
	for _, value := range []string{"", " request", "request\nspoof", string(make([]byte, 129))} {
		if validRequestID(value) {
			t.Errorf("validRequestID(%q) = true", value)
		}
	}
}
