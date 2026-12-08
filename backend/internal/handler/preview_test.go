package handler

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestApplyPreviewHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		mimeType string
		wantCSP  bool
	}{
		{"image/png", false},
		{"application/pdf", false},
		{"video/mp4", false},
		{"image/svg+xml", true},
		{"text/html; charset=utf-8", true},
		{"application/xhtml+xml", true},
		{"text/xml", true},
	}

	for _, tt := range tests {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		applyPreviewHeaders(ctx, tt.mimeType)

		if got := ctx.Writer.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q", tt.mimeType, got)
		}
		csp := ctx.Writer.Header().Get("Content-Security-Policy")
		if tt.wantCSP && !strings.Contains(csp, "sandbox") {
			t.Errorf("%s: expected sandbox CSP, got %q", tt.mimeType, csp)
		}
		if !tt.wantCSP && csp != "" {
			t.Errorf("%s: unexpected CSP %q", tt.mimeType, csp)
		}
	}
}
