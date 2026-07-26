package user_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/service/user"
	"container-mgmt/internal/testutil"
)

func TestService_GetProfile(t *testing.T) {
	users := testutil.NewFakeUserRepository()
	users.Seed(&domain.User{Email: "alice@example.com", DisplayName: "Alice"})
	seeded, err := users.GetByEmail(context.Background(), "alice@example.com")
	if err != nil {
		t.Fatalf("seed lookup: %v", err)
	}

	svc := user.NewService(users)
	got, err := svc.GetProfile(context.Background(), seeded.ID)
	if err != nil {
		t.Fatalf("GetProfile: %v", err)
	}
	if got.DisplayName != "Alice" {
		t.Errorf("DisplayName = %q, want %q", got.DisplayName, "Alice")
	}
}

func TestService_GetProfile_NotFound(t *testing.T) {
	svc := user.NewService(testutil.NewFakeUserRepository())
	if _, err := svc.GetProfile(context.Background(), uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetProfile(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestService_UpdateProfile(t *testing.T) {
	users := testutil.NewFakeUserRepository()
	users.Seed(&domain.User{Email: "alice@example.com", DisplayName: "Alice"})
	seeded, err := users.GetByEmail(context.Background(), "alice@example.com")
	if err != nil {
		t.Fatalf("seed lookup: %v", err)
	}

	svc := user.NewService(users)
	updated, err := svc.UpdateProfile(context.Background(), seeded.ID, "Alice Smith")
	if err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if updated.DisplayName != "Alice Smith" {
		t.Errorf("DisplayName = %q, want %q", updated.DisplayName, "Alice Smith")
	}

	// The update must actually persist through the repository.
	reloaded, err := svc.GetProfile(context.Background(), seeded.ID)
	if err != nil {
		t.Fatalf("GetProfile after update: %v", err)
	}
	if reloaded.DisplayName != "Alice Smith" {
		t.Errorf("persisted DisplayName = %q, want %q", reloaded.DisplayName, "Alice Smith")
	}
}

func TestService_UpdateProfile_NotFound(t *testing.T) {
	svc := user.NewService(testutil.NewFakeUserRepository())
	if _, err := svc.UpdateProfile(context.Background(), uuid.New(), "Nobody"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("UpdateProfile(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestService_UpdateProfile_RepositoryErrorPropagates(t *testing.T) {
	users := testutil.NewFakeUserRepository()
	users.Seed(&domain.User{Email: "alice@example.com", DisplayName: "Alice"})
	seeded, err := users.GetByEmail(context.Background(), "alice@example.com")
	if err != nil {
		t.Fatalf("seed lookup: %v", err)
	}
	boom := errors.New("boom")
	users.UpdateErr = boom

	svc := user.NewService(users)
	if _, err := svc.UpdateProfile(context.Background(), seeded.ID, "New Name"); !errors.Is(err, boom) {
		t.Errorf("UpdateProfile error = %v, want %v", err, boom)
	}
}
