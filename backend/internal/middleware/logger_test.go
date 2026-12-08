package middleware

import "testing"

func TestRedactSensitivePaths(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"/api/v1/shares/abc123", "/api/v1/shares/:token"},
		{"/api/v1/shares/token/secret-token", "/api/v1/shares/token/:token"},
		{"/api/v1/shares/token/secret-token/files/abc/download", "/api/v1/shares/token/:token/files/abc/download"},
		{"/api/v1/files/abc123", "/api/v1/files/abc123"},
		{"/api/v1/shares", "/api/v1/shares"},
	}
	for _, tt := range tests {
		if got := redactSensitivePaths(tt.input); got != tt.want {
			t.Errorf("redactSensitivePaths(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
