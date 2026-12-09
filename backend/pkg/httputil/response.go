package httputil

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type ErrorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func RespondJSON(c *gin.Context, status int, data interface{}) {
	c.JSON(status, data)
}

func RespondError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, ErrorResponse{
		Error: struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}{
			Code:    code,
			Message: message,
		},
	})
}

func RespondServiceError(c *gin.Context, err error) {
	if err == nil {
		return
	}

	status, code := ServiceErrorStatus(err)
	switch code {
	case "NOT_FOUND":
		RespondError(c, status, code, "The requested resource was not found")
	case "DUPLICATE":
		RespondError(c, status, code, "A resource with the same identifier already exists")
	case "CONFLICT":
		RespondError(c, status, code, "The request conflicts with the current state")
	case "FORBIDDEN":
		RespondError(c, status, code, "You do not have permission to perform this action")
	case "INVALID_INPUT":
		RespondError(c, status, code, "The request contains invalid input")
	case "FILE_TOO_LARGE":
		RespondError(c, status, code, "The file exceeds the maximum upload size")
	case "RATE_LIMITED":
		RespondError(c, status, code, "Too many requests. Please try again later.")
	case "TOKEN_EXPIRED":
		RespondError(c, status, code, "The token has expired")
	case "TOKEN_REVOKED":
		RespondError(c, status, code, "The token has been revoked")
	case "UNAUTHENTICATED":
		RespondError(c, status, code, "Invalid email or password")
	case "RESTORE_PARENT_FIRST":
		RespondError(c, status, code, "Restore the parent folder first")
	case "QUOTA_EXCEEDED":
		RespondError(c, status, code, "This upload exceeds your storage quota")
	case "INCORRECT_PASSWORD":
		RespondError(c, status, code, "The current password is incorrect")
	case "SHARE_LOCKED":
		RespondError(c, status, code, "This share requires a password")
	default:
		RespondError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal error occurred")
	}
}

// ServiceErrorStatus maps a domain error to the HTTP status and machine-readable
// error code returned by the API. It is also used by batch endpoints to report
// per-item failures.
func ServiceErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, model.ErrNotFound):
		return http.StatusNotFound, "NOT_FOUND"
	case errors.Is(err, model.ErrDuplicate):
		return http.StatusConflict, "DUPLICATE"
	case errors.Is(err, model.ErrConflict):
		return http.StatusConflict, "CONFLICT"
	case errors.Is(err, model.ErrForbidden):
		return http.StatusForbidden, "FORBIDDEN"
	case errors.Is(err, model.ErrInvalidInput):
		return http.StatusBadRequest, "INVALID_INPUT"
	case errors.Is(err, model.ErrFileTooLarge):
		return http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE"
	case errors.Is(err, model.ErrRateLimited):
		return http.StatusTooManyRequests, "RATE_LIMITED"
	case errors.Is(err, model.ErrTokenExpired):
		return http.StatusUnauthorized, "TOKEN_EXPIRED"
	case errors.Is(err, model.ErrTokenRevoked):
		return http.StatusUnauthorized, "TOKEN_REVOKED"
	case errors.Is(err, model.ErrUnauthenticated):
		return http.StatusUnauthorized, "UNAUTHENTICATED"
	case errors.Is(err, model.ErrRestoreParent):
		return http.StatusConflict, "RESTORE_PARENT_FIRST"
	case errors.Is(err, model.ErrQuotaExceeded):
		return http.StatusConflict, "QUOTA_EXCEEDED"
	case errors.Is(err, model.ErrIncorrectPassword):
		return http.StatusForbidden, "INCORRECT_PASSWORD"
	case errors.Is(err, model.ErrShareLocked):
		return http.StatusUnauthorized, "SHARE_LOCKED"
	default:
		return http.StatusInternalServerError, "INTERNAL_ERROR"
	}
}

// ContentDisposition builds a safe Content-Disposition header value. Using
// mime.FormatMediaType prevents header injection and encodes non-ASCII names
// with the RFC 5987 filename* parameter.
func ContentDisposition(disposition, filename string) string {
	if disposition == "" {
		disposition = "attachment"
	}
	value := mime.FormatMediaType(disposition, map[string]string{"filename": filename})
	if value == "" {
		return disposition
	}
	return value
}

func RespondStream(c *gin.Context, status int, contentType string, reader io.Reader) {
	c.Status(status)
	c.Header("Content-Type", contentType)
	io.Copy(c.Writer, reader)
}
