package handler

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// applyPreviewHeaders hardens inline previews against active content (stored
// XSS). SVG and XML/HTML documents are sandboxed; other types only get nosniff.
func applyPreviewHeaders(c *gin.Context, mimeType string) {
	c.Header("X-Content-Type-Options", "nosniff")

	base := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	switch base {
	case "image/svg+xml", "text/html", "application/xhtml+xml", "application/xml", "text/xml":
		c.Header("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
	}
}
