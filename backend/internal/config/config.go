package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ServerPort  string
	DatabaseURL string

	S3Endpoint  string
	S3AccessKey string
	S3SecretKey string
	S3Bucket    string
	S3UseSSL    bool

	JWTSecret        string
	JWTAccessExpiry  time.Duration
	JWTRefreshExpiry time.Duration

	MaxUploadSize int64

	RateLimitAuth    int
	RateLimitGeneral int

	MaxShareTTL               time.Duration
	RecycleBinExpiry          time.Duration
	RecycleBinCleanupInterval time.Duration

	AdminEmail    string
	AdminPassword string

	CORSAllowedOrigins []string

	LogLevel string
}

func Load() (*Config, error) {
	cfg := &Config{
		ServerPort:                getEnv("SERVER_PORT", "8080"),
		DatabaseURL:               os.Getenv("DATABASE_URL"),
		S3Endpoint:                getEnvFallback("S3_ENDPOINT", "MINIO_ENDPOINT", "localhost:9000"),
		S3AccessKey:               getEnvFallback("S3_ACCESS_KEY", "MINIO_ACCESS_KEY", ""),
		S3SecretKey:               getEnvFallback("S3_SECRET_KEY", "MINIO_SECRET_KEY", ""),
		S3Bucket:                  getEnvFallback("S3_BUCKET", "MINIO_BUCKET", "nuonetdisk"),
		S3UseSSL:                  getEnvBoolFallback("S3_USE_SSL", "MINIO_USE_SSL", false),
		JWTSecret:                 os.Getenv("JWT_SECRET"),
		JWTAccessExpiry:           getEnvDuration("JWT_ACCESS_EXPIRY", 15*time.Minute),
		JWTRefreshExpiry:          getEnvDuration("JWT_REFRESH_EXPIRY", 720*time.Hour),
		MaxUploadSize:             getEnvInt64("MAX_UPLOAD_SIZE", 100*1024*1024),
		RateLimitAuth:             getEnvInt("RATE_LIMIT_AUTH", 10),
		RateLimitGeneral:          getEnvInt("RATE_LIMIT_GENERAL", 100),
		AdminEmail:                os.Getenv("ADMIN_EMAIL"),
		AdminPassword:             getEnv("ADMIN_PASSWORD", "admin123"),
		MaxShareTTL:               getEnvDuration("MAX_SHARE_TTL", 168*time.Hour),
		RecycleBinExpiry:          getEnvDuration("RECYCLE_BIN_EXPIRY", 720*time.Hour),
		RecycleBinCleanupInterval: getEnvDuration("RECYCLE_BIN_CLEANUP_INTERVAL", 24*time.Hour),
		CORSAllowedOrigins:        getEnvSlice("CORS_ALLOWED_ORIGINS", []string{"*"}),
		LogLevel:                  getEnv("LOG_LEVEL", "info"),
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func MustLoad() *Config {
	cfg, err := Load()
	if err != nil {
		panic(fmt.Sprintf("failed to load config: %v", err))
	}
	return cfg
}

func (c *Config) Validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.S3AccessKey == "" {
		return fmt.Errorf("S3_ACCESS_KEY is required (or legacy MINIO_ACCESS_KEY)")
	}
	if c.S3SecretKey == "" {
		return fmt.Errorf("S3_SECRET_KEY is required (or legacy MINIO_SECRET_KEY)")
	}
	if c.JWTSecret == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters")
	}
	if c.MaxUploadSize <= 0 {
		return fmt.Errorf("MAX_UPLOAD_SIZE must be positive")
	}
	if c.RecycleBinExpiry <= 0 || c.RecycleBinCleanupInterval <= 0 {
		return fmt.Errorf("recycle bin expiry and cleanup interval must be positive")
	}
	if c.MaxShareTTL <= 0 {
		return fmt.Errorf("MAX_SHARE_TTL must be positive")
	}
	if c.RateLimitAuth <= 0 {
		return fmt.Errorf("RATE_LIMIT_AUTH must be positive")
	}
	if c.RateLimitGeneral <= 0 {
		return fmt.Errorf("RATE_LIMIT_GENERAL must be positive")
	}
	return nil
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getEnvBool(key string, defaultVal bool) bool {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	b, err := strconv.ParseBool(val)
	if err != nil {
		return defaultVal
	}
	return b
}

// getEnvFallback reads the primary S3_* variable and falls back to the legacy
// MinIO_* name so existing deployments keep working after the storage move.
func getEnvFallback(primary, legacy, defaultVal string) string {
	if val := os.Getenv(primary); val != "" {
		return val
	}
	if val := os.Getenv(legacy); val != "" {
		return val
	}
	return defaultVal
}

func getEnvBoolFallback(primary, legacy string, defaultVal bool) bool {
	if os.Getenv(primary) != "" {
		return getEnvBool(primary, defaultVal)
	}
	if os.Getenv(legacy) != "" {
		return getEnvBool(legacy, defaultVal)
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return defaultVal
	}
	return i
}

func getEnvInt64(key string, defaultVal int64) int64 {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	i, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return defaultVal
	}
	return i
}

func getEnvDuration(key string, defaultVal time.Duration) time.Duration {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	d, err := time.ParseDuration(val)
	if err != nil {
		return defaultVal
	}
	return d
}

func getEnvSlice(key string, defaultVal []string) []string {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	parts := strings.Split(val, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}
