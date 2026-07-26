package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"container-mgmt/internal/domain"
)

type FileRepository struct {
	pool *pgxpool.Pool
}

func NewFileRepository(pool *pgxpool.Pool) *FileRepository {
	return &FileRepository{pool: pool}
}

func (r *FileRepository) Create(ctx context.Context, f *domain.File) error {
	const q = `
		INSERT INTO files (user_id, original_filename, stored_path, content_type, size_bytes, checksum, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at`
	return r.pool.QueryRow(ctx, q, f.UserID, f.OriginalFilename, f.StoredPath, f.ContentType, f.SizeBytes, f.Checksum, f.Status).
		Scan(&f.ID, &f.CreatedAt, &f.UpdatedAt)
}

func (r *FileRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.File, error) {
	const q = `
		SELECT id, user_id, original_filename, stored_path, content_type, size_bytes, checksum, status, created_at, updated_at
		FROM files WHERE id = $1 AND status != 'deleted'`
	return scanFile(r.pool.QueryRow(ctx, q, id))
}

func (r *FileRepository) ListByUser(ctx context.Context, userID uuid.UUID, contentType string, limit, offset int) ([]*domain.File, error) {
	const q = `
		SELECT id, user_id, original_filename, stored_path, content_type, size_bytes, checksum, status, created_at, updated_at
		FROM files
		WHERE user_id = $1 AND status != 'deleted' AND ($2 = '' OR content_type = $2)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4`
	rows, err := r.pool.Query(ctx, q, userID, contentType, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []*domain.File
	for rows.Next() {
		f, err := scanFileRows(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

func (r *FileRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE files SET status = 'deleted', updated_at = now() WHERE id = $1`
	tag, err := r.pool.Exec(ctx, q, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanFile(row pgx.Row) (*domain.File, error) {
	f := &domain.File{}
	err := row.Scan(&f.ID, &f.UserID, &f.OriginalFilename, &f.StoredPath, &f.ContentType,
		&f.SizeBytes, &f.Checksum, &f.Status, &f.CreatedAt, &f.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return f, nil
}

func scanFileRows(rows pgx.Rows) (*domain.File, error) {
	f := &domain.File{}
	err := rows.Scan(&f.ID, &f.UserID, &f.OriginalFilename, &f.StoredPath, &f.ContentType,
		&f.SizeBytes, &f.Checksum, &f.Status, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return f, nil
}
