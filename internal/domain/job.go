package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type JobType string

const (
	JobTypeContainerCreate JobType = "container_create"
	JobTypeContainerRemove JobType = "container_remove"
)

type JobStatus string

const (
	JobStatusPending   JobStatus = "pending"
	JobStatusRunning   JobStatus = "running"
	JobStatusSucceeded JobStatus = "succeeded"
	JobStatusFailed    JobStatus = "failed"
)

// Job tracks the progress of a long-running container operation that a
// handler kicked off asynchronously. ResourceID is the container the job
// acts on: for container_create it is populated as soon as the (still
// "creating") container row exists, before the runtime call even starts;
// for container_remove it is the target container's ID from the start.
type Job struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Type       JobType
	Status     JobStatus
	ResourceID uuid.UUID
	Error      string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type JobRepository interface {
	Create(ctx context.Context, j *Job) error
	GetByID(ctx context.Context, id uuid.UUID) (*Job, error)
	Update(ctx context.Context, j *Job) error
}
