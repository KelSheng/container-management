// Package testutil provides in-memory fakes for the domain repository/runtime
// interfaces so service- and handler-level tests can run without any real
// database, filesystem, or container backend.
package testutil

import (
	"bytes"
	"context"
	"io"
	"sync"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
)

// ---- UserRepository ----

type FakeUserRepository struct {
	mu    sync.Mutex
	users map[uuid.UUID]*domain.User

	// CreateErr / GetByIDErr / etc. force the next matching call to fail,
	// letting tests exercise the service layer's error-propagation paths.
	CreateErr error
	UpdateErr error
}

func NewFakeUserRepository() *FakeUserRepository {
	return &FakeUserRepository{users: map[uuid.UUID]*domain.User{}}
}

func (f *FakeUserRepository) Create(ctx context.Context, u *domain.User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.CreateErr != nil {
		return f.CreateErr
	}
	u.ID = uuid.New()
	cp := *u
	f.users[u.ID] = &cp
	return nil
}

func (f *FakeUserRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (f *FakeUserRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Email == email {
			cp := *u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (f *FakeUserRepository) GetByOAuthSubject(ctx context.Context, provider, subjectID string) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.OAuthProvider == provider && u.OAuthSubjectID == subjectID {
			cp := *u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (f *FakeUserRepository) Update(ctx context.Context, u *domain.User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.UpdateErr != nil {
		return f.UpdateErr
	}
	if _, ok := f.users[u.ID]; !ok {
		return domain.ErrNotFound
	}
	cp := *u
	f.users[u.ID] = &cp
	return nil
}

// Seed inserts a user with a fixed ID for setup convenience, bypassing Create.
func (f *FakeUserRepository) Seed(u *domain.User) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	cp := *u
	f.users[u.ID] = &cp
}

// ---- FileRepository ----

type FakeFileRepository struct {
	mu    sync.Mutex
	files map[uuid.UUID]*domain.File

	CreateErr error
}

func NewFakeFileRepository() *FakeFileRepository {
	return &FakeFileRepository{files: map[uuid.UUID]*domain.File{}}
}

func (f *FakeFileRepository) Create(ctx context.Context, file *domain.File) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.CreateErr != nil {
		return f.CreateErr
	}
	file.ID = uuid.New()
	cp := *file
	f.files[file.ID] = &cp
	return nil
}

func (f *FakeFileRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	file, ok := f.files[id]
	if !ok || file.Status == domain.FileStatusDeleted {
		return nil, domain.ErrNotFound
	}
	cp := *file
	return &cp, nil
}

func (f *FakeFileRepository) ListByUser(ctx context.Context, userID uuid.UUID, contentType string, limit, offset int) ([]*domain.File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*domain.File
	for _, file := range f.files {
		if file.UserID != userID || file.Status == domain.FileStatusDeleted {
			continue
		}
		if contentType != "" && file.ContentType != contentType {
			continue
		}
		cp := *file
		out = append(out, &cp)
	}
	if offset < len(out) {
		out = out[offset:]
	} else {
		out = nil
	}
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}

func (f *FakeFileRepository) Delete(ctx context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	file, ok := f.files[id]
	if !ok {
		return domain.ErrNotFound
	}
	file.Status = domain.FileStatusDeleted
	return nil
}

// ---- ContainerRepository ----

type FakeContainerRepository struct {
	mu         sync.Mutex
	containers map[uuid.UUID]*domain.Container
	events     []*domain.ContainerEvent

	CreateErr error
	UpdateErr error
}

func NewFakeContainerRepository() *FakeContainerRepository {
	return &FakeContainerRepository{containers: map[uuid.UUID]*domain.Container{}}
}

func (f *FakeContainerRepository) Create(ctx context.Context, c *domain.Container) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.CreateErr != nil {
		return f.CreateErr
	}
	c.ID = uuid.New()
	cp := *c
	f.containers[c.ID] = &cp
	return nil
}

func (f *FakeContainerRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.containers[id]
	if !ok || c.Status == domain.ContainerStatusRemoved {
		return nil, domain.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (f *FakeContainerRepository) ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*domain.Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*domain.Container
	for _, c := range f.containers {
		if c.UserID != userID || c.Status == domain.ContainerStatusRemoved {
			continue
		}
		cp := *c
		out = append(out, &cp)
	}
	if offset < len(out) {
		out = out[offset:]
	} else {
		out = nil
	}
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}

func (f *FakeContainerRepository) Update(ctx context.Context, c *domain.Container) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.UpdateErr != nil {
		return f.UpdateErr
	}
	if _, ok := f.containers[c.ID]; !ok {
		return domain.ErrNotFound
	}
	cp := *c
	f.containers[c.ID] = &cp
	return nil
}

func (f *FakeContainerRepository) Delete(ctx context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.containers[id]
	if !ok {
		return domain.ErrNotFound
	}
	c.Status = domain.ContainerStatusRemoved
	return nil
}

func (f *FakeContainerRepository) RecordEvent(ctx context.Context, e *domain.ContainerEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	e.ID = uuid.New()
	f.events = append(f.events, e)
	return nil
}

func (f *FakeContainerRepository) Events() []*domain.ContainerEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]*domain.ContainerEvent, len(f.events))
	copy(out, f.events)
	return out
}

// ---- JobRepository ----

type FakeJobRepository struct {
	mu   sync.Mutex
	jobs map[uuid.UUID]*domain.Job

	CreateErr error
	UpdateErr error
}

func NewFakeJobRepository() *FakeJobRepository {
	return &FakeJobRepository{jobs: map[uuid.UUID]*domain.Job{}}
}

func (f *FakeJobRepository) Create(ctx context.Context, j *domain.Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.CreateErr != nil {
		return f.CreateErr
	}
	j.ID = uuid.New()
	cp := *j
	f.jobs[j.ID] = &cp
	return nil
}

func (f *FakeJobRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *j
	return &cp, nil
}

func (f *FakeJobRepository) Update(ctx context.Context, j *domain.Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.UpdateErr != nil {
		return f.UpdateErr
	}
	if _, ok := f.jobs[j.ID]; !ok {
		return domain.ErrNotFound
	}
	cp := *j
	f.jobs[j.ID] = &cp
	return nil
}

// Snapshot returns a copy of the job as currently stored, for test assertions.
func (f *FakeJobRepository) Snapshot(id uuid.UUID) *domain.Job {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok {
		return nil
	}
	cp := *j
	return &cp
}

// ---- FileStorage ----

type FakeFileStorage struct {
	mu            sync.Mutex
	objects       map[string][]byte
	SaveErr       error
	OpenErr       error
	DeleteErr     error
	LastSavedPath string
	DeleteCalls   int
}

func NewFakeFileStorage() *FakeFileStorage {
	return &FakeFileStorage{objects: map[string][]byte{}}
}

func (s *FakeFileStorage) Save(ctx context.Context, userID uuid.UUID, filename string, r io.Reader) (string, string, int64, error) {
	if s.SaveErr != nil {
		return "", "", 0, s.SaveErr
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return "", "", 0, err
	}
	path := userID.String() + "/" + uuid.NewString() + "_" + filename
	s.mu.Lock()
	s.objects[path] = data
	s.LastSavedPath = path
	s.mu.Unlock()
	return path, "fakechecksum", int64(len(data)), nil
}

func (s *FakeFileStorage) Open(ctx context.Context, storedPath string) (io.ReadCloser, error) {
	if s.OpenErr != nil {
		return nil, s.OpenErr
	}
	s.mu.Lock()
	data, ok := s.objects[storedPath]
	s.mu.Unlock()
	if !ok {
		return nil, domain.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *FakeFileStorage) Delete(ctx context.Context, storedPath string) error {
	if s.DeleteErr != nil {
		return s.DeleteErr
	}
	s.mu.Lock()
	delete(s.objects, storedPath)
	s.DeleteCalls++
	s.mu.Unlock()
	return nil
}

// Exists reports whether an object was ever saved (and not deleted) under storedPath.
func (s *FakeFileStorage) Exists(storedPath string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.objects[storedPath]
	return ok
}

// ---- ContainerRuntime ----

type FakeContainerRuntime struct {
	mu sync.Mutex

	CreateErr  error
	StartErr   error
	StopErr    error
	RemoveErr  error
	InspectErr error
	LogsErr    error

	NextExternalRef string
	InspectStatus   domain.ContainerStatus
	LogsOutput      string

	// RemoveFunc, if set, is invoked (without holding the runtime's internal
	// lock) before Remove returns RemoveErr, letting tests block a Remove
	// call in flight to exercise concurrency control.
	RemoveFunc func()

	CreateCalls  int
	StartCalls   int
	StopCalls    int
	RemoveCalls  int
	InspectCalls int
	LogsCalls    int
}

func NewFakeContainerRuntime() *FakeContainerRuntime {
	return &FakeContainerRuntime{NextExternalRef: "fake-ref", InspectStatus: domain.ContainerStatusRunning}
}

func (r *FakeContainerRuntime) Create(ctx context.Context, spec domain.ContainerSpec) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.CreateCalls++
	if r.CreateErr != nil {
		return "", r.CreateErr
	}
	return r.NextExternalRef, nil
}

func (r *FakeContainerRuntime) Start(ctx context.Context, externalRef string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.StartCalls++
	return r.StartErr
}

func (r *FakeContainerRuntime) Stop(ctx context.Context, externalRef string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.StopCalls++
	return r.StopErr
}

func (r *FakeContainerRuntime) Remove(ctx context.Context, externalRef string) error {
	r.mu.Lock()
	r.RemoveCalls++
	fn := r.RemoveFunc
	err := r.RemoveErr
	r.mu.Unlock()
	if fn != nil {
		fn()
	}
	return err
}

func (r *FakeContainerRuntime) Inspect(ctx context.Context, externalRef string) (domain.ContainerStatus, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.InspectCalls++
	if r.InspectErr != nil {
		return "", r.InspectErr
	}
	return r.InspectStatus, nil
}

func (r *FakeContainerRuntime) Logs(ctx context.Context, externalRef string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.LogsCalls++
	if r.LogsErr != nil {
		return "", r.LogsErr
	}
	return r.LogsOutput, nil
}
