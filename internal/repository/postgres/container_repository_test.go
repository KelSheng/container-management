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

func TestContainerRepository_CreateAndGetByID(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewContainerRepository(testPool)

	c := &domain.Container{
		UserID: userID, Name: "my-app", RuntimeType: domain.RuntimeDocker, Image: "alpine",
		Status: domain.ContainerStatusCreating, CPULimit: "1", MemoryLimit: "512m", MountedVolumePath: "/data/x",
	}
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if c.ID == uuid.Nil {
		t.Fatal("Create did not populate ID")
	}
	if c.ExternalRef != "" {
		t.Errorf("ExternalRef = %q, want empty (NULLIF on empty string)", c.ExternalRef)
	}

	got, err := repo.GetByID(ctx, c.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Name != "my-app" || got.RuntimeType != domain.RuntimeDocker {
		t.Errorf("got %+v, want matching original data", got)
	}
}

func TestContainerRepository_GetByID_ExcludesRemoved(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewContainerRepository(testPool)

	c := &domain.Container{UserID: userID, Name: "x", RuntimeType: domain.RuntimeDocker, Image: "alpine", Status: domain.ContainerStatusStopped}
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.Delete(ctx, c.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.GetByID(ctx, c.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID(removed) error = %v, want ErrNotFound", err)
	}
}

func TestContainerRepository_Update(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewContainerRepository(testPool)

	c := &domain.Container{UserID: userID, Name: "x", RuntimeType: domain.RuntimeDocker, Image: "alpine", Status: domain.ContainerStatusCreating}
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("Create: %v", err)
	}

	c.Status = domain.ContainerStatusRunning
	c.ExternalRef = "docker-id-123"
	c.Name = "renamed"
	if err := repo.Update(ctx, c); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := repo.GetByID(ctx, c.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.ContainerStatusRunning || got.ExternalRef != "docker-id-123" || got.Name != "renamed" {
		t.Errorf("got %+v, want updated status/external_ref/name", got)
	}
}

func TestContainerRepository_Update_NotFound(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewContainerRepository(testPool)
	err := repo.Update(context.Background(), &domain.Container{ID: uuid.New(), Status: domain.ContainerStatusRunning})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Update(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestContainerRepository_UniqueExternalRefPerRuntime(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewContainerRepository(testPool)

	c1 := &domain.Container{UserID: userID, Name: "a", RuntimeType: domain.RuntimeDocker, Image: "alpine", Status: domain.ContainerStatusStopped, ExternalRef: "ref-shared"}
	if err := repo.Create(ctx, c1); err != nil {
		t.Fatalf("Create c1: %v", err)
	}
	c2 := &domain.Container{UserID: userID, Name: "b", RuntimeType: domain.RuntimeDocker, Image: "alpine", Status: domain.ContainerStatusStopped}
	if err := repo.Create(ctx, c2); err != nil {
		t.Fatalf("Create c2: %v", err)
	}
	c2.ExternalRef = "ref-shared"
	c2.Status = domain.ContainerStatusStopped
	if err := repo.Update(ctx, c2); err == nil {
		t.Error("expected uq_containers_runtime_ref to reject a duplicate (runtime_type, external_ref) pair")
	}
}

func TestContainerRepository_ListByUser(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	otherUserID := seedUser(t, ctx)
	repo := postgres.NewContainerRepository(testPool)

	for i := 0; i < 3; i++ {
		if err := repo.Create(ctx, &domain.Container{UserID: userID, Name: "a", RuntimeType: domain.RuntimeDocker, Image: "alpine", Status: domain.ContainerStatusStopped}); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	if err := repo.Create(ctx, &domain.Container{UserID: otherUserID, Name: "b", RuntimeType: domain.RuntimeDocker, Image: "alpine", Status: domain.ContainerStatusStopped}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	list, err := repo.ListByUser(ctx, userID, 100, 0)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 3 {
		t.Errorf("ListByUser = %d containers, want 3 (scoped to user)", len(list))
	}
}

func TestContainerRepository_Delete_NotFound(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewContainerRepository(testPool)
	err := repo.Delete(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Delete(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestContainerRepository_RecordEvent(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewContainerRepository(testPool)

	c := &domain.Container{UserID: userID, Name: "a", RuntimeType: domain.RuntimeDocker, Image: "alpine", Status: domain.ContainerStatusStopped}
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("Create: %v", err)
	}

	e := &domain.ContainerEvent{ContainerID: c.ID, Action: "start", Status: "success", Message: ""}
	if err := repo.RecordEvent(ctx, e); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}
	if e.ID == uuid.Nil {
		t.Error("RecordEvent did not populate ID")
	}
	if e.CreatedAt.IsZero() {
		t.Error("RecordEvent did not populate CreatedAt")
	}
}

func TestContainerRepository_RecordEvent_CascadesOnContainerDelete(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewContainerRepository(testPool)

	c := &domain.Container{UserID: userID, Name: "a", RuntimeType: domain.RuntimeDocker, Image: "alpine", Status: domain.ContainerStatusStopped}
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.RecordEvent(ctx, &domain.ContainerEvent{ContainerID: c.ID, Action: "start", Status: "success"}); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}

	// Delete() here is the repository's soft-delete; hard-delete the row to
	// verify the FK cascade removes its events too.
	if _, err := testPool.Exec(ctx, "DELETE FROM containers WHERE id = $1", c.ID); err != nil {
		t.Fatalf("hard delete container: %v", err)
	}
	var count int
	if err := testPool.QueryRow(ctx, "SELECT count(*) FROM container_events WHERE container_id = $1", c.ID).Scan(&count); err != nil {
		t.Fatalf("count events: %v", err)
	}
	if count != 0 {
		t.Errorf("container_events rows remaining = %d, want 0 (cascade)", count)
	}
}
