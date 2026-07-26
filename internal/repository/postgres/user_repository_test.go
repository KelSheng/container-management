//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/repository/postgres"
)

func TestUserRepository_CreateAndGetByID(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewUserRepository(testPool)
	ctx := context.Background()

	u := &domain.User{Email: "alice@example.com", PasswordHash: "hash", DisplayName: "Alice"}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if u.ID == uuid.Nil {
		t.Fatal("Create did not populate ID")
	}
	if u.CreatedAt.IsZero() || u.UpdatedAt.IsZero() {
		t.Error("Create did not populate timestamps")
	}

	got, err := repo.GetByID(ctx, u.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Email != u.Email || got.DisplayName != u.DisplayName {
		t.Errorf("got %+v, want email/display_name matching %+v", got, u)
	}
}

func TestUserRepository_GetByID_NotFound(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewUserRepository(testPool)
	_, err := repo.GetByID(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestUserRepository_GetByEmail(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewUserRepository(testPool)
	ctx := context.Background()

	u := &domain.User{Email: "bob@example.com", PasswordHash: "hash", DisplayName: "Bob"}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.GetByEmail(ctx, "bob@example.com")
	if err != nil {
		t.Fatalf("GetByEmail: %v", err)
	}
	if got.ID != u.ID {
		t.Errorf("GetByEmail returned ID %v, want %v", got.ID, u.ID)
	}

	if _, err := repo.GetByEmail(ctx, "nobody@example.com"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByEmail(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestUserRepository_Create_DuplicateEmailViolatesUniqueConstraint(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewUserRepository(testPool)
	ctx := context.Background()

	if err := repo.Create(ctx, &domain.User{Email: "dup@example.com", DisplayName: "First"}); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	err := repo.Create(ctx, &domain.User{Email: "dup@example.com", DisplayName: "Second"})
	if err == nil {
		t.Fatal("expected the unique(email) constraint to reject a duplicate")
	}
}

func TestUserRepository_GetByOAuthSubject(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewUserRepository(testPool)
	ctx := context.Background()

	u := &domain.User{Email: "oauth@example.com", DisplayName: "OAuth User", OAuthProvider: "google", OAuthSubjectID: "sub-123"}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.GetByOAuthSubject(ctx, "google", "sub-123")
	if err != nil {
		t.Fatalf("GetByOAuthSubject: %v", err)
	}
	if got.ID != u.ID {
		t.Errorf("GetByOAuthSubject returned ID %v, want %v", got.ID, u.ID)
	}

	if _, err := repo.GetByOAuthSubject(ctx, "github", "sub-123"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByOAuthSubject(wrong provider) error = %v, want ErrNotFound", err)
	}
}

func TestUserRepository_Update(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewUserRepository(testPool)
	ctx := context.Background()

	u := &domain.User{Email: "carol@example.com", DisplayName: "Carol"}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	originalUpdatedAt := u.UpdatedAt

	u.DisplayName = "Carol Smith"
	if err := repo.Update(ctx, u); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if u.UpdatedAt.Before(originalUpdatedAt) {
		t.Error("Update did not advance updated_at")
	}

	got, err := repo.GetByID(ctx, u.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.DisplayName != "Carol Smith" {
		t.Errorf("persisted DisplayName = %q, want Carol Smith", got.DisplayName)
	}
}

func TestUserRepository_Update_NotFound(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewUserRepository(testPool)
	err := repo.Update(context.Background(), &domain.User{ID: uuid.New(), DisplayName: "Ghost"})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Update(unknown) error = %v, want ErrNotFound", err)
	}
}

// sanity check that pgx.ErrNoRows itself isn't accidentally what callers see.
func TestUserRepository_GetByID_ErrorIsDomainNotFoundNotPgx(t *testing.T) {
	truncateAll(t)
	repo := postgres.NewUserRepository(testPool)
	_, err := repo.GetByID(context.Background(), uuid.New())
	if errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, domain.ErrNotFound) {
		t.Error("repository leaked pgx.ErrNoRows instead of translating to domain.ErrNotFound")
	}
}
