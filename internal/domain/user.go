package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID             uuid.UUID
	Email          string
	PasswordHash   string // empty for OAuth2-only accounts
	DisplayName    string
	OAuthProvider  string // "google", "github", or "" for password login
	OAuthSubjectID string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type UserRepository interface {
	Create(ctx context.Context, u *User) error
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByOAuthSubject(ctx context.Context, provider, subjectID string) (*User, error)
	Update(ctx context.Context, u *User) error
}
