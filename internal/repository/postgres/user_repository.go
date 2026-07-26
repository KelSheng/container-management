package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"container-mgmt/internal/domain"
)

type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

func (r *UserRepository) Create(ctx context.Context, u *domain.User) error {
	const q = `
		INSERT INTO users (email, password_hash, display_name, oauth_provider, oauth_subject_id)
		VALUES ($1, NULLIF($2, ''), $3, NULLIF($4, ''), NULLIF($5, ''))
		RETURNING id, created_at, updated_at`
	return r.pool.QueryRow(ctx, q, u.Email, u.PasswordHash, u.DisplayName, u.OAuthProvider, u.OAuthSubjectID).
		Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt)
}

func (r *UserRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	const q = `
		SELECT id, email, COALESCE(password_hash, ''), display_name,
		       COALESCE(oauth_provider, ''), COALESCE(oauth_subject_id, ''),
		       created_at, updated_at
		FROM users WHERE id = $1`
	return scanUser(r.pool.QueryRow(ctx, q, id))
}

func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	const q = `
		SELECT id, email, COALESCE(password_hash, ''), display_name,
		       COALESCE(oauth_provider, ''), COALESCE(oauth_subject_id, ''),
		       created_at, updated_at
		FROM users WHERE email = $1`
	return scanUser(r.pool.QueryRow(ctx, q, email))
}

func (r *UserRepository) GetByOAuthSubject(ctx context.Context, provider, subjectID string) (*domain.User, error) {
	const q = `
		SELECT id, email, COALESCE(password_hash, ''), display_name,
		       COALESCE(oauth_provider, ''), COALESCE(oauth_subject_id, ''),
		       created_at, updated_at
		FROM users WHERE oauth_provider = $1 AND oauth_subject_id = $2`
	return scanUser(r.pool.QueryRow(ctx, q, provider, subjectID))
}

func (r *UserRepository) Update(ctx context.Context, u *domain.User) error {
	const q = `
		UPDATE users
		SET display_name = $2, password_hash = NULLIF($3, ''), updated_at = now()
		WHERE id = $1
		RETURNING updated_at`
	err := r.pool.QueryRow(ctx, q, u.ID, u.DisplayName, u.PasswordHash).Scan(&u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}

func scanUser(row pgx.Row) (*domain.User, error) {
	u := &domain.User{}
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName,
		&u.OAuthProvider, &u.OAuthSubjectID, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}
