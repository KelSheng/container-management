//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/repository/postgres"
)

func TestJobRepository_CreateAndGetByID(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewJobRepository(testPool)

	resourceID := uuid.New()
	j := &domain.Job{UserID: userID, Type: domain.JobTypeContainerCreate, Status: domain.JobStatusPending, ResourceID: resourceID}
	if err := repo.Create(ctx, j); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if j.ID == uuid.Nil {
		t.Fatal("Create did not populate ID")
	}

	got, err := repo.GetByID(ctx, j.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.UserID != userID || got.Type != domain.JobTypeContainerCreate || got.Status != domain.JobStatusPending || got.ResourceID != resourceID {
		t.Errorf("got %+v, want matching original data", got)
	}
}

func TestJobRepository_GetByID_NotFound(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewJobRepository(testPool)
	_, err := repo.GetByID(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestJobRepository_Update(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewJobRepository(testPool)

	j := &domain.Job{UserID: userID, Type: domain.JobTypeContainerRemove, Status: domain.JobStatusPending, ResourceID: uuid.New()}
	if err := repo.Create(ctx, j); err != nil {
		t.Fatalf("Create: %v", err)
	}

	j.Status = domain.JobStatusFailed
	j.Error = "runtime unavailable"
	if err := repo.Update(ctx, j); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := repo.GetByID(ctx, j.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.JobStatusFailed || got.Error != "runtime unavailable" {
		t.Errorf("got %+v, want updated status/error", got)
	}
}

func TestJobRepository_Update_NotFound(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewJobRepository(testPool)
	err := repo.Update(context.Background(), &domain.Job{ID: uuid.New(), Status: domain.JobStatusFailed, ResourceID: uuid.New()})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Update(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestJobRepository_CascadesOnUserDelete(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewJobRepository(testPool)

	j := &domain.Job{UserID: userID, Type: domain.JobTypeContainerCreate, Status: domain.JobStatusPending, ResourceID: uuid.New()}
	if err := repo.Create(ctx, j); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := testPool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if _, err := repo.GetByID(ctx, j.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID after user cascade delete error = %v, want ErrNotFound", err)
	}
}
