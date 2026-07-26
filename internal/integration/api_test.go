//go:build integration

// Package integration end-to-ends the real HTTP router against a real
// Postgres (via testcontainers-go) and real local-disk file storage. The
// only thing faked is the container runtime backend (Docker/K8s), since
// exercising an actual container engine is out of scope for this suite —
// domain.ContainerRuntime is already covered by its own contract via the
// fake in unit tests, and this suite's job is to prove the HTTP -> service
// -> repository -> Postgres wiring is correct end to end.
//
// Run with:
//
//	go test -tags=integration ./internal/integration/...
//
// First-time setup: add testcontainers-go to go.mod (see
// internal/repository/postgres/testmain_test.go for the exact commands).
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	tc "github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/repository/filestorage"
	"container-mgmt/internal/repository/postgres"
	"container-mgmt/internal/service/auth"
	"container-mgmt/internal/service/container"
	"container-mgmt/internal/service/file"
	"container-mgmt/internal/service/job"
	"container-mgmt/internal/service/user"
	"container-mgmt/internal/testutil"
	httptransport "container-mgmt/internal/transport/http"
	"container-mgmt/internal/transport/http/handler"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()

	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("container_mgmt_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		tc.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		panic("start postgres container: " + err.Error())
	}
	defer func() {
		if err := pgContainer.Terminate(ctx); err != nil {
			panic("terminate postgres container: " + err.Error())
		}
	}()

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		panic("get connection string: " + err.Error())
	}
	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		panic("connect to test postgres: " + err.Error())
	}
	defer pool.Close()

	for _, name := range []string{"0001_init.up.sql", "0002_jobs.up.sql"} {
		sql, err := os.ReadFile(migrationPath(name))
		if err != nil {
			panic("read migration: " + err.Error())
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			panic("apply migration " + name + ": " + err.Error())
		}
	}

	testPool = pool
	os.Exit(m.Run())
}

func migrationPath(name string) string {
	_, thisFile, _, _ := runtime.Caller(0)
	// this file lives at internal/integration/api_test.go
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations", name)
}

func truncateAll(t *testing.T) {
	t.Helper()
	_, err := testPool.Exec(context.Background(),
		"TRUNCATE TABLE jobs, container_events, containers, files, users RESTART IDENTITY CASCADE")
	if err != nil {
		t.Fatalf("truncateAll: %v", err)
	}
}

// newTestServer wires the real HTTP router against the real Postgres pool
// and a temp-dir-backed LocalFileStorage, with only the container runtime
// faked (see package doc).
func newTestServer(t *testing.T) (*gin.Engine, *testutil.FakeContainerRuntime) {
	t.Helper()
	truncateAll(t)

	userRepo := postgres.NewUserRepository(testPool)
	fileRepo := postgres.NewFileRepository(testPool)
	containerRepo := postgres.NewContainerRepository(testPool)
	jobRepo := postgres.NewJobRepository(testPool)

	storage, err := filestorage.NewLocalFileStorage(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalFileStorage: %v", err)
	}
	runtime := testutil.NewFakeContainerRuntime()

	tokens := auth.NewTokenIssuer("integration-test-secret", 15*time.Minute, 7*24*time.Hour)
	authSvc := auth.NewService(userRepo, tokens, auth.NewOAuthProviders("", "", "", "", "", ""))
	userSvc := user.NewService(userRepo)
	fileSvc := file.NewService(fileRepo, storage)
	jobPool := job.NewPool(4)
	containerSvc := container.NewService(containerRepo, jobRepo, container.RuntimeResolver{domain.RuntimeDocker: runtime}, "/data/uploads", jobPool)

	handlers := &httptransport.Handlers{
		Auth:      handler.NewAuthHandler(authSvc),
		User:      handler.NewUserHandler(userSvc),
		File:      handler.NewFileHandler(fileSvc),
		Container: handler.NewContainerHandler(containerSvc),
		Job:       handler.NewJobHandler(containerSvc),
	}
	router := httptransport.NewRouter(handlers, authSvc, 10<<20, "")
	return router, runtime
}

// awaitJob polls GET /jobs/{id} through the real HTTP router until the job
// reaches a terminal state.
func awaitJob(t *testing.T, router *gin.Engine, token, jobID string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		w := doJSON(t, router, http.MethodGet, "/api/v1/jobs/"+jobID, token, nil)
		var resp struct {
			Data struct {
				Status string `json:"status"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal job: %v", err)
		}
		if resp.Data.Status == "succeeded" || resp.Data.Status == "failed" {
			return resp.Data.Status
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %s did not reach a terminal state in time", jobID)
	return ""
}

func doJSON(t *testing.T, router *gin.Engine, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Buffer
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewBuffer(b)
	} else {
		reader = bytes.NewBuffer(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// TestAPI_FullUserJourney drives register -> login -> profile -> file
// upload/download/delete -> container create/start/stop/remove through the
// real HTTP router, real Postgres, and real disk storage, verifying that
// state actually persists across independent requests (i.e. through the DB,
// not just in-process memory).
func TestAPI_FullUserJourney(t *testing.T) {
	router, runtime := newTestServer(t)

	// Register + login.
	w := doJSON(t, router, http.MethodPost, "/api/v1/auth/register", "", gin.H{
		"email": "alice@example.com", "password": "password123", "display_name": "Alice",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body=%s", w.Code, w.Body.String())
	}

	w = doJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", gin.H{
		"email": "alice@example.com", "password": "password123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", w.Code, w.Body.String())
	}
	var loginResp struct {
		Data struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("unmarshal login: %v", err)
	}
	token := loginResp.Data.AccessToken

	// Profile round-trips through Postgres.
	w = doJSON(t, router, http.MethodGet, "/api/v1/users/me", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("me status = %d, body=%s", w.Code, w.Body.String())
	}

	// Refresh token issued at login must still be valid against the DB-backed user.
	w = doJSON(t, router, http.MethodPost, "/api/v1/auth/refresh", "", gin.H{"refresh_token": loginResp.Data.RefreshToken})
	if w.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, body=%s", w.Code, w.Body.String())
	}

	// File upload writes to real disk and a real files row.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", "notes.txt")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write([]byte("hello from integration test")); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/files", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	uploadW := httptest.NewRecorder()
	router.ServeHTTP(uploadW, req)
	if uploadW.Code != http.StatusCreated {
		t.Fatalf("upload status = %d, body=%s", uploadW.Code, uploadW.Body.String())
	}
	var uploaded struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(uploadW.Body.Bytes(), &uploaded); err != nil {
		t.Fatalf("unmarshal upload: %v", err)
	}

	w = doJSON(t, router, http.MethodGet, "/api/v1/files/"+uploaded.Data.ID+"/download", token, nil)
	if w.Code != http.StatusOK || w.Body.String() != "hello from integration test" {
		t.Fatalf("download status=%d body=%q", w.Code, w.Body.String())
	}

	w = doJSON(t, router, http.MethodDelete, "/api/v1/files/"+uploaded.Data.ID, token, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete file status = %d", w.Code)
	}

	// Container lifecycle persists status transitions through Postgres. Create
	// and Remove are asynchronous: they return a job ID immediately and the
	// actual runtime call happens on a background worker, so the test polls
	// GET /jobs/{id} to observe completion, just like a real client would.
	runtime.LogsOutput = "container booted"
	w = doJSON(t, router, http.MethodPost, "/api/v1/containers", token, gin.H{
		"name": "my-app", "runtime_type": "docker", "image": "alpine",
	})
	if w.Code != http.StatusAccepted {
		t.Fatalf("create container status = %d, body=%s", w.Code, w.Body.String())
	}
	var created struct {
		Data struct {
			JobID      string `json:"job_id"`
			ResourceID string `json:"resource_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created container: %v", err)
	}
	containerID := created.Data.ResourceID
	if status := awaitJob(t, router, token, created.Data.JobID); status != "succeeded" {
		t.Fatalf("create job status = %q, want succeeded", status)
	}

	w = doJSON(t, router, http.MethodPost, "/api/v1/containers/"+containerID+"/start", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("start status = %d, body=%s", w.Code, w.Body.String())
	}

	// A brand-new request (simulating a different connection) must see the
	// status transition that was committed to Postgres by the previous call.
	w = doJSON(t, router, http.MethodGet, "/api/v1/containers/"+containerID, token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get status = %d, body=%s", w.Code, w.Body.String())
	}
	var got struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal container: %v", err)
	}
	if got.Data.Status != string(domain.ContainerStatusRunning) {
		t.Errorf("persisted status = %q, want running", got.Data.Status)
	}

	w = doJSON(t, router, http.MethodDelete, "/api/v1/containers/"+containerID, token, nil)
	if w.Code != http.StatusAccepted {
		t.Fatalf("remove status = %d, body=%s", w.Code, w.Body.String())
	}
	var removed struct {
		Data struct {
			JobID string `json:"job_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &removed); err != nil {
		t.Fatalf("unmarshal remove job: %v", err)
	}
	if status := awaitJob(t, router, token, removed.Data.JobID); status != "succeeded" {
		t.Fatalf("remove job status = %q, want succeeded", status)
	}
}

// TestAPI_DataIsolatedAcrossUsers verifies row-level ownership checks work
// against the real database (not just an in-memory fake).
func TestAPI_DataIsolatedAcrossUsers(t *testing.T) {
	router, _ := newTestServer(t)

	registerAndLogin := func(email string) string {
		doJSON(t, router, http.MethodPost, "/api/v1/auth/register", "", gin.H{
			"email": email, "password": "password123", "display_name": "User",
		})
		w := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", gin.H{"email": email, "password": "password123"})
		var resp struct {
			Data struct {
				AccessToken string `json:"access_token"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal login: %v", err)
		}
		return resp.Data.AccessToken
	}

	aliceToken := registerAndLogin("alice2@example.com")
	bobToken := registerAndLogin("bob2@example.com")

	w := doJSON(t, router, http.MethodPost, "/api/v1/containers", aliceToken, gin.H{
		"name": "alices-app", "runtime_type": "docker", "image": "alpine",
	})
	var created struct {
		Data struct {
			ResourceID string `json:"resource_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	w = doJSON(t, router, http.MethodGet, "/api/v1/containers/"+created.Data.ResourceID, bobToken, nil)
	if w.Code != http.StatusForbidden {
		t.Errorf("bob viewing alice's container: status = %d, want %d", w.Code, http.StatusForbidden)
	}
}
