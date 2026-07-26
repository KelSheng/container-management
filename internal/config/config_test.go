package config

import (
	"testing"
	"time"
)

// clearAllEnv resets every env var config.Load reads, then callers set only
// what their scenario needs — prevents leakage between test cases/tests.
func clearAllEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"HTTP_ADDR", "DATABASE_URL", "JWT_SECRET", "JWT_ACCESS_TTL", "JWT_REFRESH_TTL",
		"FILE_STORAGE_BASE_DIR", "MAX_UPLOAD_SIZE_BYTES", "DOCKER_ENABLED", "DOCKER_HOST",
		"K8S_ENABLED", "K8S_KUBECONFIG", "K8S_NAMESPACE", "DEFAULT_CPU_LIMIT", "DEFAULT_MEMORY_LIMIT",
		"OAUTH_GOOGLE_CLIENT_ID", "OAUTH_GOOGLE_CLIENT_SECRET", "OAUTH_GOOGLE_REDIRECT_URL",
		"OAUTH_GITHUB_CLIENT_ID", "OAUTH_GITHUB_CLIENT_SECRET", "OAUTH_GITHUB_REDIRECT_URL",
	}
	for _, k := range keys {
		t.Setenv(k, "")
	}
}

func TestLoad_MissingDatabaseURL(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("JWT_SECRET", "secret")

	if _, err := Load(); err == nil {
		t.Error("Load() with no DATABASE_URL should error")
	}
}

func TestLoad_MissingJWTSecret(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("DATABASE_URL", "postgres://localhost/db")

	if _, err := Load(); err == nil {
		t.Error("Load() with no JWT_SECRET should error")
	}
}

func TestLoad_NoRuntimeBackendEnabled(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("DOCKER_ENABLED", "false")
	t.Setenv("K8S_ENABLED", "false")

	if _, err := Load(); err == nil {
		t.Error("Load() with both DOCKER_ENABLED and K8S_ENABLED false should error")
	}
}

func TestLoad_DefaultsApplied(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("JWT_SECRET", "secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.JWTAccessTTL != 15*time.Minute {
		t.Errorf("JWTAccessTTL = %v, want 15m", cfg.JWTAccessTTL)
	}
	if cfg.JWTRefreshTTL != 7*24*time.Hour {
		t.Errorf("JWTRefreshTTL = %v, want 168h", cfg.JWTRefreshTTL)
	}
	if cfg.MaxUploadSizeBytes != 100*1024*1024 {
		t.Errorf("MaxUploadSizeBytes = %d, want 100MB", cfg.MaxUploadSizeBytes)
	}
	if !cfg.DockerEnabled {
		t.Error("DockerEnabled default should be true")
	}
	if cfg.K8sEnabled {
		t.Error("K8sEnabled default should be false")
	}
	if cfg.K8sNamespace != "default" {
		t.Errorf("K8sNamespace = %q, want default", cfg.K8sNamespace)
	}
}

func TestLoad_OverridesFromEnv(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("JWT_ACCESS_TTL", "5m")
	t.Setenv("MAX_UPLOAD_SIZE_BYTES", "1024")
	t.Setenv("DOCKER_ENABLED", "false")
	t.Setenv("K8S_ENABLED", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPAddr != ":9090" {
		t.Errorf("HTTPAddr = %q, want :9090", cfg.HTTPAddr)
	}
	if cfg.JWTAccessTTL != 5*time.Minute {
		t.Errorf("JWTAccessTTL = %v, want 5m", cfg.JWTAccessTTL)
	}
	if cfg.MaxUploadSizeBytes != 1024 {
		t.Errorf("MaxUploadSizeBytes = %d, want 1024", cfg.MaxUploadSizeBytes)
	}
	if cfg.DockerEnabled {
		t.Error("DockerEnabled should be false")
	}
	if !cfg.K8sEnabled {
		t.Error("K8sEnabled should be true")
	}
}

func TestLoad_InvalidDurationFallsBackToDefault(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("JWT_ACCESS_TTL", "not-a-duration")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.JWTAccessTTL != 15*time.Minute {
		t.Errorf("JWTAccessTTL = %v, want default 15m when env value is invalid", cfg.JWTAccessTTL)
	}
}

func TestLoad_InvalidIntFallsBackToDefault(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("MAX_UPLOAD_SIZE_BYTES", "not-a-number")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.MaxUploadSizeBytes != 100*1024*1024 {
		t.Errorf("MaxUploadSizeBytes = %d, want default 100MB when env value is invalid", cfg.MaxUploadSizeBytes)
	}
}

func TestLoad_BoolParsing(t *testing.T) {
	cases := map[string]bool{"1": true, "true": true, "TRUE": true, "0": false, "false": false, "garbage": false}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			clearAllEnv(t)
			t.Setenv("DATABASE_URL", "postgres://localhost/db")
			t.Setenv("JWT_SECRET", "secret")
			t.Setenv("DOCKER_ENABLED", in)
			t.Setenv("K8S_ENABLED", "true") // keep at least one backend enabled regardless of DOCKER_ENABLED

			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.DockerEnabled != want {
				t.Errorf("DOCKER_ENABLED=%q -> DockerEnabled = %v, want %v", in, cfg.DockerEnabled, want)
			}
		})
	}
}
