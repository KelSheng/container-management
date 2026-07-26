package domain

import (
	"context"
	"io"
	"time"

	"github.com/google/uuid"
)

type FileStatus string

const (
	FileStatusUploading FileStatus = "uploading"
	FileStatusAvailable FileStatus = "available"
	FileStatusDeleted   FileStatus = "deleted"
)

type File struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	OriginalFilename string
	StoredPath       string // path relative to storage base dir, e.g. "{user_id}/{uuid}_{filename}"
	ContentType      string
	SizeBytes        int64
	Checksum         string
	Status           FileStatus
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type FileRepository interface {
	Create(ctx context.Context, f *File) error
	GetByID(ctx context.Context, id uuid.UUID) (*File, error)
	ListByUser(ctx context.Context, userID uuid.UUID, contentType string, limit, offset int) ([]*File, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// FileStorage abstracts the underlying byte storage for uploaded files
// (local disk today; could become S3/MinIO later without changing callers).
type FileStorage interface {
	// Save streams r to storage under the given user's namespace and returns
	// the stored relative path plus a sha256 checksum of the content.
	Save(ctx context.Context, userID uuid.UUID, filename string, r io.Reader) (storedPath string, checksum string, size int64, err error)
	Open(ctx context.Context, storedPath string) (io.ReadCloser, error)
	Delete(ctx context.Context, storedPath string) error
}
