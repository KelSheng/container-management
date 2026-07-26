package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"container-mgmt/internal/config"
	"container-mgmt/internal/domain"
	"container-mgmt/internal/repository/filestorage"
	"container-mgmt/internal/repository/postgres"
	"container-mgmt/internal/service/auth"
	"container-mgmt/internal/service/container"
	dockerruntime "container-mgmt/internal/service/container/docker"
	k8sruntime "container-mgmt/internal/service/container/k8s"
	"container-mgmt/internal/service/file"
	"container-mgmt/internal/service/job"
	"container-mgmt/internal/service/user"
	httptransport "container-mgmt/internal/transport/http"
	"container-mgmt/internal/transport/http/handler"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// --- Infrastructure ---
	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	storage, err := filestorage.NewLocalFileStorage(cfg.FileStorageBaseDir)
	if err != nil {
		return err
	}

	// --- Repositories (data access, behind domain interfaces) ---
	userRepo := postgres.NewUserRepository(pool)
	fileRepo := postgres.NewFileRepository(pool)
	containerRepo := postgres.NewContainerRepository(pool)
	jobRepo := postgres.NewJobRepository(pool)

	// --- Container runtimes: only the backends enabled in config are wired in ---
	runtimes := container.RuntimeResolver{}
	if cfg.DockerEnabled {
		rt, err := dockerruntime.NewRuntime(cfg.DockerHost)
		if err != nil {
			return err
		}
		runtimes[domain.RuntimeDocker] = rt
	}
	if cfg.K8sEnabled {
		rt, err := k8sruntime.NewRuntime(cfg.K8sKubeconfig, cfg.K8sNamespace)
		if err != nil {
			return err
		}
		runtimes[domain.RuntimeKubernetes] = rt
	}

	// --- Services (business logic, constructor-injected with the above) ---
	oauthProviders := auth.NewOAuthProviders(
		cfg.OAuthGoogleClientID, cfg.OAuthGoogleClientSecret, cfg.OAuthGoogleRedirectURL,
		cfg.OAuthGitHubClientID, cfg.OAuthGitHubClientSecret, cfg.OAuthGitHubRedirectURL,
	)
	tokenIssuer := auth.NewTokenIssuer(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	authService := auth.NewService(userRepo, tokenIssuer, oauthProviders)
	userService := user.NewService(userRepo)
	fileService := file.NewService(fileRepo, storage)
	jobPool := job.NewPool(cfg.JobWorkers)
	containerService := container.NewService(containerRepo, jobRepo, runtimes, cfg.FileStorageBaseDir, jobPool)

	// --- HTTP transport ---
	handlers := &httptransport.Handlers{
		Auth:      handler.NewAuthHandler(authService),
		User:      handler.NewUserHandler(userService),
		File:      handler.NewFileHandler(fileService),
		Container: handler.NewContainerHandler(containerService),
		Job:       handler.NewJobHandler(containerService),
	}
	router := httptransport.NewRouter(handlers, authService, cfg.MaxUploadSizeBytes, "")

	srv := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: router,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server starting", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down: no longer accepting new HTTP connections")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		httpErr := srv.Shutdown(shutdownCtx)

		// Only after the HTTP server has stopped accepting new requests (so
		// no new jobs can be submitted) do we drain the job pool: wait for
		// in-flight container create/remove jobs to finish, up to the grace
		// period, then cancel their contexts so they can abort promptly.
		slog.Info("shutting down: waiting for in-flight jobs to finish", "grace_period", cfg.JobShutdownGraceTime)
		jobPool.Shutdown(cfg.JobShutdownGraceTime)
		slog.Info("shutdown complete")

		return httpErr
	}
}
