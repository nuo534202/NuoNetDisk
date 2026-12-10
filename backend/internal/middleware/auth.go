package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/auth"
	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

type SessionAccounts interface {
	SessionAccount(ctx context.Context, userID, sessionID uuid.UUID) (string, bool, error)
}

type AuthMiddleware struct {
	sessions    SessionAccounts
	jwtService  *auth.JWTService
	publicPaths map[string]bool
}

func NewAuthMiddleware(jwtService *auth.JWTService, sessions SessionAccounts) *AuthMiddleware {
	return &AuthMiddleware{
		jwtService: jwtService,
		sessions:   sessions,
		publicPaths: map[string]bool{
			"POST /api/v1/auth/register": true,
			"POST /api/v1/auth/login":    true,
			"POST /api/v1/auth/refresh":  true,
		},
	}
}

func (m *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.Method + " " + c.Request.URL.Path

		// Share token endpoints are capability URLs: the token itself authorises
		// access, so they do not require a user JWT. Password-protected shares
		// enforce an additional access token at the service layer.
		if strings.HasPrefix(c.Request.URL.Path, "/api/v1/shares/token/") ||
			strings.HasPrefix(c.Request.URL.Path, "/api/v1/requests/token/") ||
			strings.HasPrefix(c.Request.URL.Path, "/webdav") {
			c.Next()
			return
		}

		if m.publicPaths[path] {
			c.Next()
			return
		}

		tokenString := ""

		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				tokenString = parts[1]
			}
		}

		if tokenString == "" && c.Request.Method == http.MethodGet {
			tokenString = c.Query("token")
		}

		if tokenString == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": gin.H{
					"code":    "MISSING_TOKEN",
					"message": "Authorization header or token query parameter is required",
				},
			})
			return
		}

		claims, err := m.jwtService.ValidateAccessToken(tokenString)
		if err != nil {
			code := "INVALID_TOKEN"
			if strings.Contains(err.Error(), "expired") {
				code = "TOKEN_EXPIRED"
			}
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": gin.H{
					"code":    code,
					"message": "Invalid or expired access token",
				},
			})
			return
		}

		if claims.SessionID == uuid.Nil || claims.UserID == uuid.Nil {
			httputil.RespondServiceError(c, model.ErrTokenRevoked)
			return
		}
		email, admin, err := m.sessions.SessionAccount(c.Request.Context(), claims.UserID, claims.SessionID)
		if err != nil {
			if errors.Is(err, model.ErrTokenRevoked) {
				httputil.RespondServiceError(c, model.ErrTokenRevoked)
			} else {
				httputil.RespondError(c, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Session validation is temporarily unavailable")
			}
			return
		}
		c.Set("user_id", claims.UserID.String())
		c.Set("session_id", claims.SessionID.String())
		c.Set("email", email)
		c.Set("is_admin", admin)
		c.Next()
	}
}
