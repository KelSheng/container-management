package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/service/auth"
	"container-mgmt/internal/testutil"
)

func newService(t *testing.T) (*auth.Service, *testutil.FakeUserRepository) {
	t.Helper()
	users := testutil.NewFakeUserRepository()
	tokens := auth.NewTokenIssuer("test-secret", time.Minute, time.Hour)
	providers := auth.NewOAuthProviders("", "", "", "", "", "")
	return auth.NewService(users, tokens, providers), users
}

func TestService_Register(t *testing.T) {
	svc, _ := newService(t)

	u, err := svc.Register(context.Background(), "alice@example.com", "password123", "Alice")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if u.Email != "alice@example.com" || u.DisplayName != "Alice" {
		t.Errorf("unexpected user %+v", u)
	}
	if u.PasswordHash == "" || u.PasswordHash == "password123" {
		t.Error("password was not hashed")
	}
}

func TestService_Register_DuplicateEmail(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()

	if _, err := svc.Register(ctx, "alice@example.com", "password123", "Alice"); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	_, err := svc.Register(ctx, "alice@example.com", "different", "Alice2")
	if !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second Register error = %v, want ErrConflict", err)
	}
}

func TestService_Login_Success(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()

	if _, err := svc.Register(ctx, "alice@example.com", "password123", "Alice"); err != nil {
		t.Fatalf("Register: %v", err)
	}

	tokens, err := svc.Login(ctx, "alice@example.com", "password123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Error("Login returned empty tokens")
	}
}

func TestService_Login_WrongPassword(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()

	if _, err := svc.Register(ctx, "alice@example.com", "password123", "Alice"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := svc.Login(ctx, "alice@example.com", "wrong"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("Login(wrong password) error = %v, want ErrUnauthorized", err)
	}
}

func TestService_Login_UnknownUser(t *testing.T) {
	svc, _ := newService(t)
	if _, err := svc.Login(context.Background(), "nobody@example.com", "whatever"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("Login(unknown user) error = %v, want ErrUnauthorized", err)
	}
}

func TestService_Login_OAuthOnlyAccountHasNoPassword(t *testing.T) {
	svc, users := newService(t)
	users.Seed(&domain.User{Email: "oauth@example.com", OAuthProvider: "google", OAuthSubjectID: "sub-1"})

	if _, err := svc.Login(context.Background(), "oauth@example.com", ""); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("Login(oauth-only account) error = %v, want ErrUnauthorized", err)
	}
}

func TestService_Refresh_Success(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()

	if _, err := svc.Register(ctx, "alice@example.com", "password123", "Alice"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	loginTokens, err := svc.Login(ctx, "alice@example.com", "password123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	refreshed, err := svc.Refresh(ctx, loginTokens.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if refreshed.AccessToken == "" {
		t.Error("Refresh returned empty access token")
	}
}

func TestService_Refresh_InvalidToken(t *testing.T) {
	svc, _ := newService(t)
	if _, err := svc.Refresh(context.Background(), "garbage"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("Refresh(garbage) error = %v, want ErrUnauthorized", err)
	}
}

func TestService_Refresh_UsingAccessTokenFails(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	if _, err := svc.Register(ctx, "alice@example.com", "password123", "Alice"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	tokens, err := svc.Login(ctx, "alice@example.com", "password123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	// Refresh must reject an access token presented as a refresh token.
	if _, err := svc.Refresh(ctx, tokens.AccessToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("Refresh(access token) error = %v, want ErrUnauthorized", err)
	}
}

func TestService_ValidateAccessToken(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	if _, err := svc.Register(ctx, "alice@example.com", "password123", "Alice"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	tokens, err := svc.Login(ctx, "alice@example.com", "password123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	userID, err := svc.ValidateAccessToken(tokens.AccessToken)
	if err != nil {
		t.Fatalf("ValidateAccessToken: %v", err)
	}
	if userID.String() == "" {
		t.Error("ValidateAccessToken returned zero-value user ID")
	}
}

func TestService_ValidateAccessToken_Invalid(t *testing.T) {
	svc, _ := newService(t)
	if _, err := svc.ValidateAccessToken("garbage"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("ValidateAccessToken(garbage) error = %v, want ErrUnauthorized", err)
	}
}
