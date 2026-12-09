package middleware

import (
	"github.com/gin-gonic/gin"

	"github.com/nuonuo/nuonetdisk/internal/auth"
)

func Apply(r *gin.Engine, jwtService *auth.JWTService, sessions SessionAccounts, corsOrigins []string, rateLimitCfg RateLimitConfig) {
	r.Use(Recovery())
	r.Use(CORS(corsOrigins))
	r.Use(Logger())
	r.Use(RateLimit(rateLimitCfg))

	authMw := NewAuthMiddleware(jwtService, sessions)
	r.Use(authMw.RequireAuth())
	r.Use(UserRateLimit(rateLimitCfg))
}
