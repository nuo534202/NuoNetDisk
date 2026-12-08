package tests

import (
	"os"
	"strings"
	"testing"

	"github.com/nuonuo/nuonetdisk/internal/config"
)

func configTestEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("JWT_SECRET", strings.Repeat("a", 32))
	t.Setenv("ADMIN_EMAIL", "admin@example.com")

	for _, key := range []string{
		"S3_ENDPOINT", "S3_ACCESS_KEY", "S3_SECRET_KEY", "S3_BUCKET", "S3_USE_SSL",
		"MINIO_ENDPOINT", "MINIO_ACCESS_KEY", "MINIO_SECRET_KEY", "MINIO_BUCKET", "MINIO_USE_SSL",
	} {
		os.Unsetenv(key)
	}
}

func TestConfigFallsBackToLegacyEnvNames(t *testing.T) {
	configTestEnv(t)

	t.Setenv("MINIO_ENDPOINT", "legacy:9000")
	t.Setenv("MINIO_ACCESS_KEY", "legacy-key")
	t.Setenv("MINIO_SECRET_KEY", "legacy-secret")
	t.Setenv("MINIO_BUCKET", "legacy-bucket")
	t.Setenv("MINIO_USE_SSL", "true")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.S3Endpoint != "legacy:9000" {
		t.Errorf("S3Endpoint = %q, want legacy:9000", cfg.S3Endpoint)
	}
	if cfg.S3AccessKey != "legacy-key" {
		t.Errorf("S3AccessKey = %q, want legacy-key", cfg.S3AccessKey)
	}
	if cfg.S3SecretKey != "legacy-secret" {
		t.Errorf("S3SecretKey = %q, want legacy-secret", cfg.S3SecretKey)
	}
	if cfg.S3Bucket != "legacy-bucket" {
		t.Errorf("S3Bucket = %q, want legacy-bucket", cfg.S3Bucket)
	}
	if !cfg.S3UseSSL {
		t.Error("S3UseSSL = false, want true via legacy MINIO_USE_SSL")
	}
}

func TestConfigPrefersS3EnvOverLegacy(t *testing.T) {
	configTestEnv(t)

	t.Setenv("MINIO_ENDPOINT", "legacy:9000")
	t.Setenv("MINIO_ACCESS_KEY", "legacy-key")
	t.Setenv("MINIO_SECRET_KEY", "legacy-secret")
	t.Setenv("S3_ENDPOINT", "rustfs:9000")
	t.Setenv("S3_ACCESS_KEY", "new-key")
	t.Setenv("S3_SECRET_KEY", "new-secret")
	t.Setenv("S3_BUCKET", "new-bucket")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.S3Endpoint != "rustfs:9000" {
		t.Errorf("S3Endpoint = %q, want rustfs:9000", cfg.S3Endpoint)
	}
	if cfg.S3AccessKey != "new-key" || cfg.S3SecretKey != "new-secret" {
		t.Errorf("S3 credentials = %q/%q, want new-key/new-secret", cfg.S3AccessKey, cfg.S3SecretKey)
	}
	if cfg.S3Bucket != "new-bucket" {
		t.Errorf("S3Bucket = %q, want new-bucket", cfg.S3Bucket)
	}
}

func TestConfigRejectsMissingCredentials(t *testing.T) {
	configTestEnv(t)

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected Load to fail without storage credentials")
	}
	if !strings.Contains(err.Error(), "S3_ACCESS_KEY") {
		t.Errorf("unexpected error: %v", err)
	}
}
