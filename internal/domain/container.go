package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type RuntimeType string

const (
	RuntimeDocker     RuntimeType = "docker"
	RuntimeKubernetes RuntimeType = "k8s"
)

type ContainerStatus string

const (
	ContainerStatusCreating ContainerStatus = "creating"
	ContainerStatusRunning  ContainerStatus = "running"
	ContainerStatusStopped  ContainerStatus = "stopped"
	ContainerStatusRemoving ContainerStatus = "removing"
	ContainerStatusRemoved  ContainerStatus = "removed"
	ContainerStatusError    ContainerStatus = "error"
)

type Container struct {
	ID                uuid.UUID
	UserID            uuid.UUID
	Name              string
	RuntimeType       RuntimeType
	ExternalRef       string // docker container ID, or "namespace/pod_name" for k8s
	Image             string
	Status            ContainerStatus
	CPULimit          string // e.g. "1" (core)
	MemoryLimit       string // e.g. "512m"
	MountedVolumePath string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type ContainerEvent struct {
	ID          uuid.UUID
	ContainerID uuid.UUID
	Action      string // create/start/stop/remove
	Status      string // success/failed
	Message     string
	CreatedAt   time.Time
}

type ContainerRepository interface {
	Create(ctx context.Context, c *Container) error
	GetByID(ctx context.Context, id uuid.UUID) (*Container, error)
	ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*Container, error)
	Update(ctx context.Context, c *Container) error
	Delete(ctx context.Context, id uuid.UUID) error
	RecordEvent(ctx context.Context, e *ContainerEvent) error
}

// ContainerSpec is the runtime-agnostic description of a container to create.
type ContainerSpec struct {
	Name        string
	Image       string
	CPULimit    string
	MemoryLimit string
	VolumePath  string // host path to bind/mount into the container
	MountPath   string // path inside the container the volume is mounted at
}

// ContainerRuntime abstracts the underlying orchestration backend.
// DockerRuntime and K8sRuntime both implement this so the container
// service can treat either backend uniformly.
type ContainerRuntime interface {
	// Create provisions the container/pod and returns its external reference
	// (docker container ID, or "namespace/pod_name" for k8s).
	Create(ctx context.Context, spec ContainerSpec) (externalRef string, err error)
	Start(ctx context.Context, externalRef string) error
	Stop(ctx context.Context, externalRef string) error
	Remove(ctx context.Context, externalRef string) error
	Inspect(ctx context.Context, externalRef string) (ContainerStatus, error)
	Logs(ctx context.Context, externalRef string) (string, error)
}
