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

func seedUser(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	repo := postgres.NewUserRepository(testPool)
	u := &domain.User{Email: uuid.NewString() + "@example.com", DisplayName: "Seed User"}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("seedUser Create: %v", err)
	}
	return u.ID
}

func TestFileRepository_CreateAndGetByID(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewFileRepository(testPool)

	f := &domain.File{
		UserID: userID, OriginalFilename: "report.csv", StoredPath: userID.String() + "/x_report.csv",
		ContentType: "text/csv", SizeBytes: 42, Checksum: "abc", Status: domain.FileStatusAvailable,
	}
	if err := repo.Create(ctx, f); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if f.ID == uuid.Nil {
		t.Fatal("Create did not populate ID")
	}

	got, err := repo.GetByID(ctx, f.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.OriginalFilename != "report.csv" || got.SizeBytes != 42 {
		t.Errorf("got %+v, want matching original data", got)
	}
}

func TestFileRepository_GetByID_ExcludesDeleted(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewFileRepository(testPool)

	f := &domain.File{UserID: userID, OriginalFilename: "a.txt", StoredPath: "p", Status: domain.FileStatusAvailable}
	if err := repo.Create(ctx, f); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.Delete(ctx, f.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.GetByID(ctx, f.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID(deleted) error = %v, want ErrNotFound", err)
	}
}

func TestFileRepository_ListByUser_FiltersAndPaginates(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	otherUserID := seedUser(t, ctx)
	repo := postgres.NewFileRepository(testPool)

	for i := 0; i < 5; i++ {
		if err := repo.Create(ctx, &domain.File{UserID: userID, OriginalFilename: "a.csv", StoredPath: "p", ContentType: "text/csv", Status: domain.FileStatusAvailable}); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	if err := repo.Create(ctx, &domain.File{UserID: userID, OriginalFilename: "a.png", StoredPath: "p", ContentType: "image/png", Status: domain.FileStatusAvailable}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.Create(ctx, &domain.File{UserID: otherUserID, OriginalFilename: "b.csv", StoredPath: "p", ContentType: "text/csv", Status: domain.FileStatusAvailable}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	all, err := repo.ListByUser(ctx, userID, "", 100, 0)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(all) != 6 {
		t.Errorf("ListByUser(no filter) = %d files, want 6 (scoped to user)", len(all))
	}

	csvOnly, err := repo.ListByUser(ctx, userID, "text/csv", 100, 0)
	if err != nil {
		t.Fatalf("ListByUser(content_type): %v", err)
	}
	if len(csvOnly) != 5 {
		t.Errorf("ListByUser(text/csv) = %d files, want 5", len(csvOnly))
	}

	page, err := repo.ListByUser(ctx, userID, "", 2, 1)
	if err != nil {
		t.Fatalf("ListByUser(paginated): %v", err)
	}
	if len(page) != 2 {
		t.Errorf("ListByUser(limit=2,offset=1) = %d files, want 2", len(page))
	}
}

func TestFileRepository_Delete_NotFound(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewFileRepository(testPool)
	err := repo.Delete(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Delete(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestFileRepository_Create_CascadesOnUserDelete(t *testing.T) {
	truncateAll(t)
	ctx := context.Background()
	userID := seedUser(t, ctx)
	repo := postgres.NewFileRepository(testPool)

	f := &domain.File{UserID: userID, OriginalFilename: "a.txt", StoredPath: "p", Status: domain.FileStatusAvailable}
	if err := repo.Create(ctx, f); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := testPool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	// ON DELETE CASCADE on files.user_id must remove the file row too.
	if _, err := repo.GetByID(ctx, f.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID after owning user deleted = %v, want ErrNotFound (cascade)", err)
	}
}
