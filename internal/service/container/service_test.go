package container_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/service/container"
	"container-mgmt/internal/service/job"
	"container-mgmt/internal/testutil"
)

func newService() (*container.Service, *testutil.FakeContainerRepository, *testutil.FakeJobRepository, *testutil.FakeContainerRuntime) {
	repo := testutil.NewFakeContainerRepository()
	jobs := testutil.NewFakeJobRepository()
	rt := testutil.NewFakeContainerRuntime()
	resolver := container.RuntimeResolver{domain.RuntimeDocker: rt}
	pool := job.NewPool(4)
	return container.NewService(repo, jobs, resolver, "/data/uploads", pool), repo, jobs, rt
}

// awaitJob polls the fake job repository until the job reaches a terminal
// state, standing in for a client polling GET /jobs/{id}.
func awaitJob(t *testing.T, jobs *testutil.FakeJobRepository, id uuid.UUID) *domain.Job {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j := jobs.Snapshot(id)
		if j != nil && (j.Status == domain.JobStatusSucceeded || j.Status == domain.JobStatusFailed) {
			return j
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("job %s did not reach a terminal state in time", id)
	return nil
}

func TestService_CreateAsync_Success(t *testing.T) {
	svc, repo, jobs, rt := newService()
	rt.NextExternalRef = "docker-id-123"
	userID := uuid.New()

	j, err := svc.CreateAsync(context.Background(), userID, container.CreateInput{
		Name: "my-app", RuntimeType: domain.RuntimeDocker, Image: "alpine",
	})
	if err != nil {
		t.Fatalf("CreateAsync: %v", err)
	}
	if j.Type != domain.JobTypeContainerCreate {
		t.Errorf("job type = %q, want container_create", j.Type)
	}

	done := awaitJob(t, jobs, j.ID)
	if done.Status != domain.JobStatusSucceeded {
		t.Fatalf("job status = %q, want succeeded (error=%q)", done.Status, done.Error)
	}

	c, err := repo.GetByID(context.Background(), done.ResourceID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if c.Status != domain.ContainerStatusStopped {
		t.Errorf("Status = %q, want %q", c.Status, domain.ContainerStatusStopped)
	}
	if c.ExternalRef != "docker-id-123" {
		t.Errorf("ExternalRef = %q, want %q", c.ExternalRef, "docker-id-123")
	}
	if rt.CreateCalls != 1 {
		t.Errorf("runtime.Create called %d times, want 1", rt.CreateCalls)
	}
	events := repo.Events()
	if len(events) != 1 || events[0].Status != "success" {
		t.Errorf("events = %+v, want one successful create event", events)
	}
}

func TestService_CreateAsync_UnknownRuntime(t *testing.T) {
	svc, _, _, _ := newService()
	_, err := svc.CreateAsync(context.Background(), uuid.New(), container.CreateInput{
		Name: "x", RuntimeType: domain.RuntimeKubernetes, Image: "alpine",
	})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("CreateAsync(disabled runtime) error = %v, want ErrInvalidInput", err)
	}
}

func TestService_CreateAsync_RuntimeFailureMarksContainerError(t *testing.T) {
	svc, repo, jobs, rt := newService()
	rt.CreateErr = errors.New("no such image")
	userID := uuid.New()

	j, err := svc.CreateAsync(context.Background(), userID, container.CreateInput{
		Name: "my-app", RuntimeType: domain.RuntimeDocker, Image: "does-not-exist",
	})
	if err != nil {
		t.Fatalf("CreateAsync: %v", err)
	}
	done := awaitJob(t, jobs, j.ID)
	if done.Status != domain.JobStatusFailed {
		t.Fatalf("job status = %q, want failed", done.Status)
	}

	list, err := repo.ListByUser(context.Background(), userID, 10, 0)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 1 || list[0].Status != domain.ContainerStatusError {
		t.Errorf("stored container = %+v, want status=error", list)
	}
	events := repo.Events()
	if len(events) != 1 || events[0].Status != "failed" {
		t.Errorf("events = %+v, want one failed create event", events)
	}
}

func TestService_Get_ForbiddenForOtherUser(t *testing.T) {
	svc, repo, _, _ := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}

	_, err := svc.Get(context.Background(), uuid.New(), c.ID)
	if !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Get(wrong user) error = %v, want ErrForbidden", err)
	}
}

func TestService_Get_RefreshesStatusFromRuntime(t *testing.T) {
	svc, repo, _, rt := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped, ExternalRef: "ref-1"}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}
	rt.InspectStatus = domain.ContainerStatusRunning

	got, err := svc.Get(context.Background(), owner, c.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != domain.ContainerStatusRunning {
		t.Errorf("Status = %q, want %q (refreshed from runtime)", got.Status, domain.ContainerStatusRunning)
	}
}

func TestService_Get_RuntimeDisabledStillReturnsDBRecord(t *testing.T) {
	svc, repo, _, _ := newService()
	owner := uuid.New()
	// Container was created under k8s, which is not in the resolver map.
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeKubernetes, Status: domain.ContainerStatusStopped}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}

	got, err := svc.Get(context.Background(), owner, c.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != domain.ContainerStatusStopped {
		t.Errorf("Status = %q, want the DB status unchanged", got.Status)
	}
}

func TestService_StartStop(t *testing.T) {
	svc, repo, _, rt := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped, ExternalRef: "ref-1"}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}

	started, err := svc.Start(context.Background(), owner, c.ID)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if started.Status != domain.ContainerStatusRunning {
		t.Errorf("Status after Start = %q, want running", started.Status)
	}
	if rt.StartCalls != 1 {
		t.Errorf("runtime.Start called %d times, want 1", rt.StartCalls)
	}

	stopped, err := svc.Stop(context.Background(), owner, c.ID)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if stopped.Status != domain.ContainerStatusStopped {
		t.Errorf("Status after Stop = %q, want stopped", stopped.Status)
	}
}

func TestService_Start_RuntimeFailureMarksError(t *testing.T) {
	svc, repo, _, rt := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped, ExternalRef: "ref-1"}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}
	rt.StartErr = errors.New("engine unavailable")

	_, err := svc.Start(context.Background(), owner, c.ID)
	if !errors.Is(err, domain.ErrRuntimeFailure) {
		t.Fatalf("Start error = %v, want ErrRuntimeFailure", err)
	}
	got, err := repo.GetByID(context.Background(), c.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.ContainerStatusError {
		t.Errorf("Status = %q, want error", got.Status)
	}
}

func TestService_Start_ConflictsWithInFlightRemove(t *testing.T) {
	svc, repo, jobs, rt := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped, ExternalRef: "ref-1"}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}

	// Block the runtime's Remove call so the container stays locked while we
	// try to Start it concurrently.
	release := make(chan struct{})
	rt.RemoveFunc = func() { <-release }

	j, err := svc.RemoveAsync(context.Background(), owner, c.ID)
	if err != nil {
		t.Fatalf("RemoveAsync: %v", err)
	}

	if _, err := svc.Start(context.Background(), owner, c.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("Start while remove in flight: error = %v, want ErrConflict", err)
	}

	close(release)
	awaitJob(t, jobs, j.ID)
}

func TestService_RemoveAsync(t *testing.T) {
	svc, repo, jobs, rt := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped, ExternalRef: "ref-1"}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}

	j, err := svc.RemoveAsync(context.Background(), owner, c.ID)
	if err != nil {
		t.Fatalf("RemoveAsync: %v", err)
	}
	if j.Type != domain.JobTypeContainerRemove {
		t.Errorf("job type = %q, want container_remove", j.Type)
	}

	done := awaitJob(t, jobs, j.ID)
	if done.Status != domain.JobStatusSucceeded {
		t.Fatalf("job status = %q, want succeeded (error=%q)", done.Status, done.Error)
	}
	if rt.RemoveCalls != 1 {
		t.Errorf("runtime.Remove called %d times, want 1", rt.RemoveCalls)
	}
	if _, err := repo.GetByID(context.Background(), c.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID after Remove error = %v, want ErrNotFound", err)
	}
}

func TestService_RemoveAsync_ForbiddenForOtherUser(t *testing.T) {
	svc, repo, _, _ := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}
	if _, err := svc.RemoveAsync(context.Background(), uuid.New(), c.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("RemoveAsync(wrong user) error = %v, want ErrForbidden", err)
	}
}

func TestService_RemoveAsync_ConflictsWithSecondRemove(t *testing.T) {
	svc, repo, jobs, rt := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped, ExternalRef: "ref-1"}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}

	release := make(chan struct{})
	rt.RemoveFunc = func() { <-release }

	j, err := svc.RemoveAsync(context.Background(), owner, c.ID)
	if err != nil {
		t.Fatalf("first RemoveAsync: %v", err)
	}

	if _, err := svc.RemoveAsync(context.Background(), owner, c.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second RemoveAsync while first in flight: error = %v, want ErrConflict", err)
	}

	close(release)
	awaitJob(t, jobs, j.ID)
}

func TestService_Logs(t *testing.T) {
	svc, repo, _, rt := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusRunning, ExternalRef: "ref-1"}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}
	rt.LogsOutput = "hello from container"

	logs, err := svc.Logs(context.Background(), owner, c.ID)
	if err != nil {
		t.Fatalf("Logs: %v", err)
	}
	if logs != "hello from container" {
		t.Errorf("Logs = %q, want %q", logs, "hello from container")
	}
}

func TestService_List_ClampsLimit(t *testing.T) {
	svc, repo, _, _ := newService()
	userID := uuid.New()
	for i := 0; i < 3; i++ {
		if err := repo.Create(context.Background(), &domain.Container{UserID: userID, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped}); err != nil {
			t.Fatalf("seed Create: %v", err)
		}
	}

	got, err := svc.List(context.Background(), userID, -1, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 3 {
		t.Errorf("List(limit<=0) returned %d, want 3", len(got))
	}
}

func TestService_GetJob_ForbiddenForOtherUser(t *testing.T) {
	svc, repo, _, rt := newService()
	owner := uuid.New()
	c := &domain.Container{UserID: owner, RuntimeType: domain.RuntimeDocker, Status: domain.ContainerStatusStopped, ExternalRef: "ref-1"}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed Create: %v", err)
	}
	rt.RemoveFunc = func() {}

	j, err := svc.RemoveAsync(context.Background(), owner, c.ID)
	if err != nil {
		t.Fatalf("RemoveAsync: %v", err)
	}

	if _, err := svc.GetJob(context.Background(), uuid.New(), j.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("GetJob(wrong user) error = %v, want ErrForbidden", err)
	}
}
