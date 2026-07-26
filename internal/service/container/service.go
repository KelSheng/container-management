package container

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/pkg/lock"
	"container-mgmt/internal/service/job"
)

// Service orchestrates container lifecycle operations against whichever
// backend (Docker or Kubernetes) the container was created with, dispatching
// through RuntimeResolver so callers never need to know which one is in use.
//
// Create and Remove talk to the runtime's SDK, which can take anywhere from
// milliseconds to tens of seconds (image pulls, volume provisioning, etc.),
// so both run asynchronously on the job pool: the exported *Async methods
// return a domain.Job immediately and the actual runtime call happens on a
// worker goroutine, with progress tracked through the jobs table.
//
// locks serializes every operation that touches a given container's runtime
// state (create/start/stop/remove) so that, for example, a start request
// can't race a remove that's already in flight for the same container.
type Service struct {
	containers domain.ContainerRepository
	jobs       domain.JobRepository
	runtimes   RuntimeResolver
	baseVolume string // host/base dir containing each user's upload folder
	pool       *job.Pool
	locks      *lock.KeyedMutex[uuid.UUID]
}

// RuntimeResolver maps a runtime type ("docker"/"k8s") to its implementation.
// Only backends enabled in config are present in the map.
type RuntimeResolver map[domain.RuntimeType]domain.ContainerRuntime

func (r RuntimeResolver) Resolve(t domain.RuntimeType) (domain.ContainerRuntime, error) {
	rt, ok := r[t]
	if !ok {
		return nil, fmt.Errorf("%w: runtime %q is not enabled", domain.ErrInvalidInput, t)
	}
	return rt, nil
}

func NewService(containers domain.ContainerRepository, jobs domain.JobRepository, runtimes RuntimeResolver, baseVolume string, pool *job.Pool) *Service {
	return &Service{
		containers: containers,
		jobs:       jobs,
		runtimes:   runtimes,
		baseVolume: baseVolume,
		pool:       pool,
		locks:      lock.New[uuid.UUID](),
	}
}

type CreateInput struct {
	Name        string
	RuntimeType domain.RuntimeType
	Image       string
	CPULimit    string
	MemoryLimit string
}

// CreateAsync validates the request and inserts a "creating" container row
// synchronously (so it shows up immediately in List/Get), then hands the
// actual runtime provisioning off to the job pool and returns the tracking
// Job right away.
func (s *Service) CreateAsync(ctx context.Context, userID uuid.UUID, in CreateInput) (*domain.Job, error) {
	if _, err := s.runtimes.Resolve(in.RuntimeType); err != nil {
		return nil, err
	}

	volumePath := fmt.Sprintf("%s/%s", s.baseVolume, userID.String())
	c := &domain.Container{
		UserID:            userID,
		Name:              in.Name,
		RuntimeType:       in.RuntimeType,
		Image:             in.Image,
		Status:            domain.ContainerStatusCreating,
		CPULimit:          in.CPULimit,
		MemoryLimit:       in.MemoryLimit,
		MountedVolumePath: volumePath,
	}
	if err := s.containers.Create(ctx, c); err != nil {
		return nil, err
	}

	j := &domain.Job{UserID: userID, Type: domain.JobTypeContainerCreate, Status: domain.JobStatusPending, ResourceID: c.ID}
	if err := s.jobs.Create(ctx, j); err != nil {
		return nil, err
	}

	// The container ID was just generated, so no other request can know
	// about it yet and this can't fail; holding the lock for the runtime
	// call's duration means a Start/Stop issued the instant the client
	// learns the ID can't race the still-in-flight creation.
	s.locks.TryLock(c.ID)

	name := fmt.Sprintf("u-%s-%s", userID.String(), uuid.NewString()[:8])
	spec := domain.ContainerSpec{Name: name, Image: in.Image, CPULimit: in.CPULimit, MemoryLimit: in.MemoryLimit, VolumePath: volumePath, MountPath: "/data"}

	// The background goroutine mutates its own copy of the job/container, not
	// the ones handed back to the caller, so the HTTP response can read j
	// concurrently with runCreate's updates without racing.
	bgJob, bgContainer := *j, *c
	err := s.pool.Submit(func(bgCtx context.Context) {
		defer s.locks.Unlock(c.ID)
		s.runCreate(bgCtx, &bgJob, &bgContainer, spec, in.RuntimeType)
	})
	if err != nil {
		s.locks.Unlock(c.ID)
		c.Status = domain.ContainerStatusError
		_ = s.containers.Update(ctx, c)
		j.Status = domain.JobStatusFailed
		j.Error = "service is shutting down"
		_ = s.jobs.Update(ctx, j)
		return nil, domain.ErrUnavailable
	}
	return j, nil
}

func (s *Service) runCreate(ctx context.Context, j *domain.Job, c *domain.Container, spec domain.ContainerSpec, runtimeType domain.RuntimeType) {
	j.Status = domain.JobStatusRunning
	_ = s.jobs.Update(ctx, j)

	rt, err := s.runtimes.Resolve(runtimeType)
	if err == nil {
		var externalRef string
		externalRef, err = rt.Create(ctx, spec)
		if err == nil {
			c.ExternalRef = externalRef
			c.Status = domain.ContainerStatusStopped
		}
	}
	s.recordEvent(ctx, c.ID, "create", err)

	if err != nil {
		c.Status = domain.ContainerStatusError
		_ = s.containers.Update(ctx, c)
		j.Status = domain.JobStatusFailed
		j.Error = err.Error()
		_ = s.jobs.Update(ctx, j)
		return
	}

	if err := s.containers.Update(ctx, c); err != nil {
		j.Status = domain.JobStatusFailed
		j.Error = err.Error()
		_ = s.jobs.Update(ctx, j)
		return
	}
	j.Status = domain.JobStatusSucceeded
	_ = s.jobs.Update(ctx, j)
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*domain.Container, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.containers.ListByUser(ctx, userID, limit, offset)
}

func (s *Service) Get(ctx context.Context, userID, containerID uuid.UUID) (*domain.Container, error) {
	c, err := s.ownedContainer(ctx, userID, containerID)
	if err != nil {
		return nil, err
	}

	rt, err := s.runtimes.Resolve(c.RuntimeType)
	if err != nil {
		return c, nil // DB record still useful even if runtime disabled
	}
	if status, err := rt.Inspect(ctx, c.ExternalRef); err == nil {
		c.Status = status
	}
	return c, nil
}

// GetJob returns a job the given user owns, for status polling.
func (s *Service) GetJob(ctx context.Context, userID, jobID uuid.UUID) (*domain.Job, error) {
	j, err := s.jobs.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if j.UserID != userID {
		return nil, domain.ErrForbidden
	}
	return j, nil
}

func (s *Service) Start(ctx context.Context, userID, containerID uuid.UUID) (*domain.Container, error) {
	if !s.locks.TryLock(containerID) {
		return nil, fmt.Errorf("%w: container has another operation in progress", domain.ErrConflict)
	}
	defer s.locks.Unlock(containerID)
	return s.transition(ctx, userID, containerID, "start", domain.ContainerStatusRunning, func(rt domain.ContainerRuntime, ref string) error {
		return rt.Start(ctx, ref)
	})
}

func (s *Service) Stop(ctx context.Context, userID, containerID uuid.UUID) (*domain.Container, error) {
	if !s.locks.TryLock(containerID) {
		return nil, fmt.Errorf("%w: container has another operation in progress", domain.ErrConflict)
	}
	defer s.locks.Unlock(containerID)
	return s.transition(ctx, userID, containerID, "stop", domain.ContainerStatusStopped, func(rt domain.ContainerRuntime, ref string) error {
		return rt.Stop(ctx, ref)
	})
}

// RemoveAsync validates ownership and claims the container's lock
// synchronously (so a concurrent start/stop is rejected immediately with a
// 409 instead of racing the removal), marks it "removing", then hands the
// actual runtime teardown off to the job pool and returns the tracking Job.
func (s *Service) RemoveAsync(ctx context.Context, userID, containerID uuid.UUID) (*domain.Job, error) {
	c, err := s.ownedContainer(ctx, userID, containerID)
	if err != nil {
		return nil, err
	}
	if _, err := s.runtimes.Resolve(c.RuntimeType); err != nil {
		return nil, err
	}

	if !s.locks.TryLock(containerID) {
		return nil, fmt.Errorf("%w: container has another operation in progress", domain.ErrConflict)
	}

	c.Status = domain.ContainerStatusRemoving
	if err := s.containers.Update(ctx, c); err != nil {
		s.locks.Unlock(containerID)
		return nil, err
	}

	j := &domain.Job{UserID: userID, Type: domain.JobTypeContainerRemove, Status: domain.JobStatusPending, ResourceID: containerID}
	if err := s.jobs.Create(ctx, j); err != nil {
		s.locks.Unlock(containerID)
		return nil, err
	}

	// See CreateAsync: the background goroutine gets its own copy of the job
	// so mutating it can't race the caller reading the one returned below.
	bgJob := *j
	err = s.pool.Submit(func(bgCtx context.Context) {
		defer s.locks.Unlock(containerID)
		s.runRemove(bgCtx, &bgJob, c)
	})
	if err != nil {
		s.locks.Unlock(containerID)
		j.Status = domain.JobStatusFailed
		j.Error = "service is shutting down"
		_ = s.jobs.Update(ctx, j)
		return nil, domain.ErrUnavailable
	}
	return j, nil
}

func (s *Service) runRemove(ctx context.Context, j *domain.Job, c *domain.Container) {
	j.Status = domain.JobStatusRunning
	_ = s.jobs.Update(ctx, j)

	rt, err := s.runtimes.Resolve(c.RuntimeType)
	if err == nil {
		err = rt.Remove(ctx, c.ExternalRef)
	}
	s.recordEvent(ctx, c.ID, "remove", err)

	if err != nil {
		c.Status = domain.ContainerStatusError
		_ = s.containers.Update(ctx, c)
		j.Status = domain.JobStatusFailed
		j.Error = err.Error()
		_ = s.jobs.Update(ctx, j)
		return
	}

	if err := s.containers.Delete(ctx, c.ID); err != nil {
		j.Status = domain.JobStatusFailed
		j.Error = err.Error()
		_ = s.jobs.Update(ctx, j)
		return
	}
	j.Status = domain.JobStatusSucceeded
	_ = s.jobs.Update(ctx, j)
}

func (s *Service) Logs(ctx context.Context, userID, containerID uuid.UUID) (string, error) {
	c, err := s.ownedContainer(ctx, userID, containerID)
	if err != nil {
		return "", err
	}
	rt, err := s.runtimes.Resolve(c.RuntimeType)
	if err != nil {
		return "", err
	}
	return rt.Logs(ctx, c.ExternalRef)
}

func (s *Service) transition(
	ctx context.Context, userID, containerID uuid.UUID, action string, nextStatus domain.ContainerStatus,
	call func(domain.ContainerRuntime, string) error,
) (*domain.Container, error) {
	c, err := s.ownedContainer(ctx, userID, containerID)
	if err != nil {
		return nil, err
	}
	rt, err := s.runtimes.Resolve(c.RuntimeType)
	if err != nil {
		return nil, err
	}

	err = call(rt, c.ExternalRef)
	s.recordEvent(ctx, c.ID, action, err)
	if err != nil {
		c.Status = domain.ContainerStatusError
		_ = s.containers.Update(ctx, c)
		return nil, fmt.Errorf("%w: %v", domain.ErrRuntimeFailure, err)
	}

	c.Status = nextStatus
	if err := s.containers.Update(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) ownedContainer(ctx context.Context, userID, containerID uuid.UUID) (*domain.Container, error) {
	c, err := s.containers.GetByID(ctx, containerID)
	if err != nil {
		return nil, err
	}
	if c.UserID != userID {
		return nil, domain.ErrForbidden
	}
	return c, nil
}

func (s *Service) recordEvent(ctx context.Context, containerID uuid.UUID, action string, err error) {
	status := "success"
	msg := ""
	if err != nil {
		status = "failed"
		msg = err.Error()
	}
	_ = s.containers.RecordEvent(ctx, &domain.ContainerEvent{
		ContainerID: containerID,
		Action:      action,
		Status:      status,
		Message:     msg,
	})
}
