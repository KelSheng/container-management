package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"container-mgmt/internal/domain"
)

type JobRepository struct {
	pool *pgxpool.Pool
}

func NewJobRepository(pool *pgxpool.Pool) *JobRepository {
	return &JobRepository{pool: pool}
}

func (r *JobRepository) Create(ctx context.Context, j *domain.Job) error {
	const q = `
		INSERT INTO jobs (user_id, job_type, status, resource_id, error)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at, updated_at`
	return r.pool.QueryRow(ctx, q, j.UserID, j.Type, j.Status, j.ResourceID, j.Error).
		Scan(&j.ID, &j.CreatedAt, &j.UpdatedAt)
}

func (r *JobRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Job, error) {
	const q = `
		SELECT id, user_id, job_type, status, resource_id, error, created_at, updated_at
		FROM jobs WHERE id = $1`
	j := &domain.Job{}
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&j.ID, &j.UserID, &j.Type, &j.Status, &j.ResourceID, &j.Error, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return j, nil
}

func (r *JobRepository) Update(ctx context.Context, j *domain.Job) error {
	const q = `
		UPDATE jobs SET status = $2, resource_id = $3, error = $4, updated_at = now()
		WHERE id = $1
		RETURNING updated_at`
	err := r.pool.QueryRow(ctx, q, j.ID, j.Status, j.ResourceID, j.Error).Scan(&j.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}
