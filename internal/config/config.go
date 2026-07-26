package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	HTTPAddr string

	DatabaseURL string

	JWTSecret     string
	JWTAccessTTL  time.Duration
	JWTRefreshTTL time.Duration

	FileStorageBaseDir string
	MaxUploadSizeBytes int64

	DockerEnabled bool
	DockerHost    string // empty = use DOCKER_HOST / default socket

	K8sEnabled    bool
	K8sKubeconfig string // empty = in-cluster config
	K8sNamespace  string

	DefaultCPULimit    string
	DefaultMemoryLimit string

	JobWorkers           int
	JobShutdownGraceTime time.Duration

	OAuthGoogleClientID     string
	OAuthGoogleClientSecret string
	OAuthGoogleRedirectURL  string

	OAuthGitHubClientID     string
	OAuthGitHubClientSecret string
	OAuthGitHubRedirectURL  string
}

func Load() (*Config, error) {
	cfg := &Config{
		HTTPAddr:                getEnv("HTTP_ADDR", ":8080"),
		DatabaseURL:             os.Getenv("DATABASE_URL"),
		JWTSecret:               os.Getenv("JWT_SECRET"),
		JWTAccessTTL:            getDuration("JWT_ACCESS_TTL", 15*time.Minute),
		JWTRefreshTTL:           getDuration("JWT_REFRESH_TTL", 7*24*time.Hour),
		FileStorageBaseDir:      getEnv("FILE_STORAGE_BASE_DIR", "./data/uploads"),
		MaxUploadSizeBytes:      getInt64("MAX_UPLOAD_SIZE_BYTES", 100*1024*1024), // 100MB
		DockerEnabled:           getBool("DOCKER_ENABLED", true),
		DockerHost:              os.Getenv("DOCKER_HOST"),
		K8sEnabled:              getBool("K8S_ENABLED", false),
		K8sKubeconfig:           os.Getenv("K8S_KUBECONFIG"),
		K8sNamespace:            getEnv("K8S_NAMESPACE", "default"),
		DefaultCPULimit:         getEnv("DEFAULT_CPU_LIMIT", "1"),
		DefaultMemoryLimit:      getEnv("DEFAULT_MEMORY_LIMIT", "512m"),
		JobWorkers:              getInt("JOB_WORKERS", 4),
		JobShutdownGraceTime:    getDuration("JOB_SHUTDOWN_GRACE_TIME", 30*time.Second),
		OAuthGoogleClientID:     os.Getenv("OAUTH_GOOGLE_CLIENT_ID"),
		OAuthGoogleClientSecret: os.Getenv("OAUTH_GOOGLE_CLIENT_SECRET"),
		OAuthGoogleRedirectURL:  os.Getenv("OAUTH_GOOGLE_REDIRECT_URL"),
		OAuthGitHubClientID:     os.Getenv("OAUTH_GITHUB_CLIENT_ID"),
		OAuthGitHubClientSecret: os.Getenv("OAUTH_GITHUB_CLIENT_SECRET"),
		OAuthGitHubRedirectURL:  os.Getenv("OAUTH_GITHUB_REDIRECT_URL"),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET is required")
	}
	if !cfg.DockerEnabled && !cfg.K8sEnabled {
		return nil, fmt.Errorf("at least one of DOCKER_ENABLED or K8S_ENABLED must be true")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func getInt64(key string, fallback int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	var n int64
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
		return fallback
	}
	return n
}

func getInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	var n int
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
		return fallback
	}
	return n
}

func getBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "TRUE"
}
