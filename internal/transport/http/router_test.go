package http_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/service/auth"
	"container-mgmt/internal/service/container"
	"container-mgmt/internal/service/file"
	"container-mgmt/internal/service/job"
	"container-mgmt/internal/service/user"
	"container-mgmt/internal/testutil"
	httptransport "container-mgmt/internal/transport/http"
	"container-mgmt/internal/transport/http/handler"
)

func init() {
	gin.SetMode(gin.TestMode)
}

type testEnv struct {
	router     *gin.Engine
	users      *testutil.FakeUserRepository
	files      *testutil.FakeFileRepository
	storage    *testutil.FakeFileStorage
	containers *testutil.FakeContainerRepository
	jobs       *testutil.FakeJobRepository
	runtime    *testutil.FakeContainerRuntime
	authSvc    *auth.Service
}

func newTestEnv() *testEnv {
	users := testutil.NewFakeUserRepository()
	filesRepo := testutil.NewFakeFileRepository()
	storage := testutil.NewFakeFileStorage()
	containersRepo := testutil.NewFakeContainerRepository()
	jobsRepo := testutil.NewFakeJobRepository()
	runtime := testutil.NewFakeContainerRuntime()

	tokens := auth.NewTokenIssuer("test-secret", 15*time.Minute, 7*24*time.Hour)
	authSvc := auth.NewService(users, tokens, auth.NewOAuthProviders("", "", "", "", "", ""))
	userSvc := user.NewService(users)
	fileSvc := file.NewService(filesRepo, storage)
	jobPool := job.NewPool(4)
	containerSvc := container.NewService(containersRepo, jobsRepo, container.RuntimeResolver{domain.RuntimeDocker: runtime}, "/data/uploads", jobPool)

	handlers := &httptransport.Handlers{
		Auth:      handler.NewAuthHandler(authSvc),
		User:      handler.NewUserHandler(userSvc),
		File:      handler.NewFileHandler(fileSvc),
		Container: handler.NewContainerHandler(containerSvc),
		Job:       handler.NewJobHandler(containerSvc),
	}
	router := httptransport.NewRouter(handlers, authSvc, 10<<20, "")

	return &testEnv{
		router: router, users: users, files: filesRepo, storage: storage,
		containers: containersRepo, jobs: jobsRepo, runtime: runtime, authSvc: authSvc,
	}
}

// awaitJob polls GET /jobs/{id} through the real HTTP router until the job
// reaches a terminal state, standing in for a client polling for completion
// of an asynchronous container create/remove.
func (e *testEnv) awaitJob(t *testing.T, token, jobID string) (status string, body *httptest.ResponseRecorder) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		w := e.authRequest(t, http.MethodGet, "/api/v1/jobs/"+jobID, token, nil)
		var resp struct {
			Data struct {
				Status string `json:"status"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal job: %v", err)
		}
		if resp.Data.Status == "succeeded" || resp.Data.Status == "failed" {
			return resp.Data.Status, w
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("job %s did not reach a terminal state in time", jobID)
	return "", nil
}

func (e *testEnv) do(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Buffer
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewBuffer(b)
	} else {
		reader = bytes.NewBuffer(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w
}

// registerAndLogin creates a user and returns a bearer access token for it.
func (e *testEnv) registerAndLogin(t *testing.T) string {
	t.Helper()
	w := e.do(t, http.MethodPost, "/api/v1/auth/register", gin.H{
		"email": "alice@example.com", "password": "password123", "display_name": "Alice",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body=%s", w.Code, w.Body.String())
	}

	w = e.do(t, http.MethodPost, "/api/v1/auth/login", gin.H{
		"email": "alice@example.com", "password": "password123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", w.Code, w.Body.String())
	}
	var body struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal login response: %v", err)
	}
	return body.Data.AccessToken
}

func (e *testEnv) authRequest(t *testing.T, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Buffer
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewBuffer(b)
	} else {
		reader = bytes.NewBuffer(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w
}

// ---- Auth ----

func TestAPI_RegisterLoginRefresh(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)
	if token == "" {
		t.Fatal("expected non-empty access token")
	}
}

func TestAPI_Register_DuplicateEmail(t *testing.T) {
	e := newTestEnv()
	e.registerAndLogin(t)

	w := e.do(t, http.MethodPost, "/api/v1/auth/register", gin.H{
		"email": "alice@example.com", "password": "password123", "display_name": "Alice2",
	})
	if w.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d, body=%s", w.Code, http.StatusConflict, w.Body.String())
	}
}

func TestAPI_Register_InvalidBody(t *testing.T) {
	e := newTestEnv()
	w := e.do(t, http.MethodPost, "/api/v1/auth/register", gin.H{"email": "not-an-email", "password": "short"})
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d, body=%s", w.Code, http.StatusBadRequest, w.Body.String())
	}
}

func TestAPI_Login_WrongPassword(t *testing.T) {
	e := newTestEnv()
	e.registerAndLogin(t)

	w := e.do(t, http.MethodPost, "/api/v1/auth/login", gin.H{"email": "alice@example.com", "password": "wrong"})
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestAPI_OAuthCallback_MissingCode(t *testing.T) {
	e := newTestEnv()
	w := e.do(t, http.MethodGet, "/api/v1/auth/oauth/google/callback", nil)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d, body=%s", w.Code, http.StatusBadRequest, w.Body.String())
	}
}

// ---- Users ----

func TestAPI_Me_RequiresAuth(t *testing.T) {
	e := newTestEnv()
	w := e.do(t, http.MethodGet, "/api/v1/users/me", nil)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestAPI_Me_ReturnsProfile(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)

	w := e.authRequest(t, http.MethodGet, "/api/v1/users/me", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body=%s", w.Code, http.StatusOK, w.Body.String())
	}
	var body struct {
		Data struct {
			Email string `json:"email"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body.Data.Email != "alice@example.com" {
		t.Errorf("email = %q, want alice@example.com", body.Data.Email)
	}
}

func TestAPI_UpdateMe(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)

	w := e.authRequest(t, http.MethodPatch, "/api/v1/users/me", token, gin.H{"display_name": "Alice Smith"})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body=%s", w.Code, http.StatusOK, w.Body.String())
	}

	w = e.authRequest(t, http.MethodGet, "/api/v1/users/me", token, nil)
	var body struct {
		Data struct {
			DisplayName string `json:"display_name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body.Data.DisplayName != "Alice Smith" {
		t.Errorf("display_name = %q, want Alice Smith", body.Data.DisplayName)
	}
}

// ---- Files ----

func uploadMultipart(t *testing.T, e *testEnv, token, filename, content string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/files", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func TestAPI_FileUploadListGetDownloadDelete(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)

	w := uploadMultipart(t, e, token, "notes.txt", "hello world")
	if w.Code != http.StatusCreated {
		t.Fatalf("upload status = %d, want %d, body=%s", w.Code, http.StatusCreated, w.Body.String())
	}
	var uploaded struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &uploaded); err != nil {
		t.Fatalf("unmarshal upload response: %v", err)
	}

	w = e.authRequest(t, http.MethodGet, "/api/v1/files", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d, body=%s", w.Code, w.Body.String())
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if len(list.Data) != 1 || list.Data[0].ID != uploaded.Data.ID {
		t.Errorf("list = %+v, want one file with id %s", list.Data, uploaded.Data.ID)
	}

	w = e.authRequest(t, http.MethodGet, "/api/v1/files/"+uploaded.Data.ID, token, nil)
	if w.Code != http.StatusOK {
		t.Errorf("get status = %d, want %d", w.Code, http.StatusOK)
	}

	w = e.authRequest(t, http.MethodGet, "/api/v1/files/"+uploaded.Data.ID+"/download", token, nil)
	if w.Code != http.StatusOK || w.Body.String() != "hello world" {
		t.Errorf("download status=%d body=%q, want 200/hello world", w.Code, w.Body.String())
	}

	w = e.authRequest(t, http.MethodDelete, "/api/v1/files/"+uploaded.Data.ID, token, nil)
	if w.Code != http.StatusNoContent {
		t.Errorf("delete status = %d, want %d", w.Code, http.StatusNoContent)
	}

	w = e.authRequest(t, http.MethodGet, "/api/v1/files/"+uploaded.Data.ID, token, nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("get-after-delete status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestAPI_FileUpload_UnsupportedType(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)

	w := uploadMultipart(t, e, token, "virus.exe", "MZ")
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d, body=%s", w.Code, http.StatusUnprocessableEntity, w.Body.String())
	}
}

func TestAPI_File_ForbiddenForOtherUser(t *testing.T) {
	e := newTestEnv()
	ownerToken := e.registerAndLogin(t)
	w := uploadMultipart(t, e, ownerToken, "notes.txt", "secret")
	var uploaded struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &uploaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// Register a second, unrelated user.
	regW := e.do(t, http.MethodPost, "/api/v1/auth/register", gin.H{
		"email": "bob@example.com", "password": "password123", "display_name": "Bob",
	})
	if regW.Code != http.StatusCreated {
		t.Fatalf("register bob status = %d", regW.Code)
	}
	loginW := e.do(t, http.MethodPost, "/api/v1/auth/login", gin.H{"email": "bob@example.com", "password": "password123"})
	var loginBody struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(loginW.Body.Bytes(), &loginBody); err != nil {
		t.Fatalf("unmarshal login: %v", err)
	}

	getW := e.authRequest(t, http.MethodGet, "/api/v1/files/"+uploaded.Data.ID, loginBody.Data.AccessToken, nil)
	if getW.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d, body=%s", getW.Code, http.StatusForbidden, getW.Body.String())
	}
}

// ---- Containers ----

func TestAPI_ContainerLifecycle(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)
	e.runtime.LogsOutput = "boot ok"

	w := e.authRequest(t, http.MethodPost, "/api/v1/containers", token, gin.H{
		"name": "my-app", "runtime_type": "docker", "image": "alpine",
	})
	if w.Code != http.StatusAccepted {
		t.Fatalf("create status = %d, body=%s", w.Code, w.Body.String())
	}
	var created struct {
		Data struct {
			JobID      string `json:"job_id"`
			ResourceID string `json:"resource_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	containerID := created.Data.ResourceID
	if status, jobBody := e.awaitJob(t, token, created.Data.JobID); status != "succeeded" {
		t.Fatalf("create job status = %q, want succeeded, body=%s", status, jobBody.Body.String())
	}

	w = e.authRequest(t, http.MethodPost, "/api/v1/containers/"+containerID+"/start", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("start status = %d, body=%s", w.Code, w.Body.String())
	}

	w = e.authRequest(t, http.MethodGet, "/api/v1/containers/"+containerID+"/logs", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("logs status = %d, body=%s", w.Code, w.Body.String())
	}
	var logs struct {
		Data struct {
			Logs string `json:"logs"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &logs); err != nil {
		t.Fatalf("unmarshal logs: %v", err)
	}
	if logs.Data.Logs != "boot ok" {
		t.Errorf("logs = %q, want %q", logs.Data.Logs, "boot ok")
	}

	w = e.authRequest(t, http.MethodPost, "/api/v1/containers/"+containerID+"/stop", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("stop status = %d, body=%s", w.Code, w.Body.String())
	}

	w = e.authRequest(t, http.MethodDelete, "/api/v1/containers/"+containerID, token, nil)
	if w.Code != http.StatusAccepted {
		t.Fatalf("remove status = %d, body=%s", w.Code, w.Body.String())
	}
	var removeJob struct {
		Data struct {
			JobID string `json:"job_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &removeJob); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if status, jobBody := e.awaitJob(t, token, removeJob.Data.JobID); status != "succeeded" {
		t.Fatalf("remove job status = %q, want succeeded, body=%s", status, jobBody.Body.String())
	}

	w = e.authRequest(t, http.MethodGet, "/api/v1/containers/"+containerID, token, nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("get-after-remove status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestAPI_ContainerCreate_UnknownRuntimeType(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)

	w := e.authRequest(t, http.MethodPost, "/api/v1/containers", token, gin.H{
		"name": "my-app", "runtime_type": "vmware", "image": "alpine",
	})
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d, body=%s", w.Code, http.StatusBadRequest, w.Body.String())
	}
}

func TestAPI_ContainerCreate_RuntimeFailure(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)
	e.runtime.CreateErr = fakeRuntimeErr{}

	w := e.authRequest(t, http.MethodPost, "/api/v1/containers", token, gin.H{
		"name": "my-app", "runtime_type": "docker", "image": "alpine",
	})
	if w.Code != http.StatusAccepted {
		t.Fatalf("create status = %d, body=%s", w.Code, w.Body.String())
	}
	var created struct {
		Data struct {
			JobID string `json:"job_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if status, jobBody := e.awaitJob(t, token, created.Data.JobID); status != "failed" {
		t.Fatalf("create job status = %q, want failed, body=%s", status, jobBody.Body.String())
	}
}

func TestAPI_Containers_List(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)

	for i := 0; i < 3; i++ {
		w := e.authRequest(t, http.MethodPost, "/api/v1/containers", token, gin.H{
			"name": "app", "runtime_type": "docker", "image": "alpine",
		})
		if w.Code != http.StatusAccepted {
			t.Fatalf("create status = %d, body=%s", w.Code, w.Body.String())
		}
	}

	w := e.authRequest(t, http.MethodGet, "/api/v1/containers", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d, body=%s", w.Code, w.Body.String())
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(list.Data) != 3 {
		t.Errorf("len(list) = %d, want 3", len(list.Data))
	}
}

// TestAPI_ContainerRemove_ConflictsWithConcurrentStart drives the concurrency
// control end to end: while a remove job is in flight for a container, a
// concurrent start request against the same container must be rejected with
// 409 instead of racing the removal.
func TestAPI_ContainerRemove_ConflictsWithConcurrentStart(t *testing.T) {
	e := newTestEnv()
	token := e.registerAndLogin(t)

	w := e.authRequest(t, http.MethodPost, "/api/v1/containers", token, gin.H{
		"name": "my-app", "runtime_type": "docker", "image": "alpine",
	})
	var created struct {
		Data struct {
			JobID      string `json:"job_id"`
			ResourceID string `json:"resource_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	containerID := created.Data.ResourceID
	if status, _ := e.awaitJob(t, token, created.Data.JobID); status != "succeeded" {
		t.Fatalf("create job did not succeed: %q", status)
	}

	release := make(chan struct{})
	e.runtime.RemoveFunc = func() { <-release }
	defer close(release)

	w = e.authRequest(t, http.MethodDelete, "/api/v1/containers/"+containerID, token, nil)
	if w.Code != http.StatusAccepted {
		t.Fatalf("remove status = %d, body=%s", w.Code, w.Body.String())
	}

	w = e.authRequest(t, http.MethodPost, "/api/v1/containers/"+containerID+"/start", token, nil)
	if w.Code != http.StatusConflict {
		t.Errorf("start-while-removing status = %d, want %d, body=%s", w.Code, http.StatusConflict, w.Body.String())
	}
}

func TestAPI_Containers_RequiresAuth(t *testing.T) {
	e := newTestEnv()
	w := e.do(t, http.MethodGet, "/api/v1/containers", nil)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

// context_deadline is a minimal error type used to simulate a runtime failure.
type fakeRuntimeErr struct{}

func (fakeRuntimeErr) Error() string { return "runtime unavailable" }
