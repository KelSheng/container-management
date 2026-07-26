package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"container-mgmt/internal/domain"
)

type ContainerRepository struct {
	pool *pgxpool.Pool
}

func NewContainerRepository(pool *pgxpool.Pool) *ContainerRepository {
	return &ContainerRepository{pool: pool}
}

func (r *ContainerRepository) Create(ctx context.Context, c *domain.Container) error {
	const q = `
		INSERT INTO containers (user_id, name, runtime_type, external_ref, image, status, cpu_limit, memory_limit, mounted_volume_path)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at`
	return r.pool.QueryRow(ctx, q, c.UserID, c.Name, c.RuntimeType, c.ExternalRef, c.Image, c.Status,
		c.CPULimit, c.MemoryLimit, c.MountedVolumePath).
		Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt)
}

func (r *ContainerRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Container, error) {
	const q = `
		SELECT id, user_id, name, runtime_type, COALESCE(external_ref, ''), image, status,
		       cpu_limit, memory_limit, mounted_volume_path, created_at, updated_at
		FROM containers WHERE id = $1 AND status != 'removed'`
	return scanContainer(r.pool.QueryRow(ctx, q, id))
}

func (r *ContainerRepository) ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*domain.Container, error) {
	const q = `
		SELECT id, user_id, name, runtime_type, COALESCE(external_ref, ''), image, status,
		       cpu_limit, memory_limit, mounted_volume_path, created_at, updated_at
		FROM containers
		WHERE user_id = $1 AND status != 'removed'
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, q, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var containers []*domain.Container
	for rows.Next() {
		c, err := scanContainerRows(rows)
		if err != nil {
			return nil, err
		}
		containers = append(containers, c)
	}
	return containers, rows.Err()
}

func (r *ContainerRepository) Update(ctx context.Context, c *domain.Container) error {
	const q = `
		UPDATE containers
		SET name = $2, external_ref = NULLIF($3, ''), status = $4,
		    cpu_limit = $5, memory_limit = $6, mounted_volume_path = $7, updated_at = now()
		WHERE id = $1
		RETURNING updated_at`
	err := r.pool.QueryRow(ctx, q, c.ID, c.Name, c.ExternalRef, c.Status,
		c.CPULimit, c.MemoryLimit, c.MountedVolumePath).Scan(&c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}

func (r *ContainerRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE containers SET status = 'removed', updated_at = now() WHERE id = $1`
	tag, err := r.pool.Exec(ctx, q, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ContainerRepository) RecordEvent(ctx context.Context, e *domain.ContainerEvent) error {
	const q = `
		INSERT INTO container_events (container_id, action, status, message)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`
	return r.pool.QueryRow(ctx, q, e.ContainerID, e.Action, e.Status, e.Message).Scan(&e.ID, &e.CreatedAt)
}

func scanContainer(row pgx.Row) (*domain.Container, error) {
	c := &domain.Container{}
	err := row.Scan(&c.ID, &c.UserID, &c.Name, &c.RuntimeType, &c.ExternalRef, &c.Image, &c.Status,
		&c.CPULimit, &c.MemoryLimit, &c.MountedVolumePath, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

func scanContainerRows(rows pgx.Rows) (*domain.Container, error) {
	c := &domain.Container{}
	err := rows.Scan(&c.ID, &c.UserID, &c.Name, &c.RuntimeType, &c.ExternalRef, &c.Image, &c.Status,
		&c.CPULimit, &c.MemoryLimit, &c.MountedVolumePath, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return c, nil
}
