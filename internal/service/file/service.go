package file

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
)

// allowedExtensions is the whitelist for the "data files or app code" the
// user is allowed to upload (CSV/JSON/images/source code).
var allowedExtensions = map[string]string{
	".csv":  "text/csv",
	".json": "application/json",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".go":   "text/x-go",
	".py":   "text/x-python",
	".js":   "text/javascript",
	".ts":   "text/typescript",
	".sh":   "text/x-shellscript",
	".txt":  "text/plain",
	".yaml": "application/yaml",
	".yml":  "application/yaml",
	".zip":  "application/zip",
}

var ErrUnsupportedFileType = errors.New("unsupported file type")

type Service struct {
	files   domain.FileRepository
	storage domain.FileStorage
}

func NewService(files domain.FileRepository, storage domain.FileStorage) *Service {
	return &Service{files: files, storage: storage}
}

func (s *Service) Upload(ctx context.Context, userID uuid.UUID, filename string, r io.Reader) (*domain.File, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	contentType, ok := allowedExtensions[ext]
	if !ok {
		return nil, ErrUnsupportedFileType
	}

	storedPath, checksum, size, err := s.storage.Save(ctx, userID, filename, r)
	if err != nil {
		return nil, err
	}

	f := &domain.File{
		UserID:           userID,
		OriginalFilename: filename,
		StoredPath:       storedPath,
		ContentType:      contentType,
		SizeBytes:        size,
		Checksum:         checksum,
		Status:           domain.FileStatusAvailable,
	}
	if err := s.files.Create(ctx, f); err != nil {
		_ = s.storage.Delete(ctx, storedPath) // avoid orphaned file on disk
		return nil, err
	}
	return f, nil
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, contentType string, limit, offset int) ([]*domain.File, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.files.ListByUser(ctx, userID, contentType, limit, offset)
}

func (s *Service) Get(ctx context.Context, userID, fileID uuid.UUID) (*domain.File, error) {
	f, err := s.files.GetByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if f.UserID != userID {
		return nil, domain.ErrForbidden
	}
	return f, nil
}

func (s *Service) Download(ctx context.Context, userID, fileID uuid.UUID) (*domain.File, io.ReadCloser, error) {
	f, err := s.Get(ctx, userID, fileID)
	if err != nil {
		return nil, nil, err
	}
	rc, err := s.storage.Open(ctx, f.StoredPath)
	if err != nil {
		return nil, nil, err
	}
	return f, rc, nil
}

func (s *Service) Delete(ctx context.Context, userID, fileID uuid.UUID) error {
	f, err := s.Get(ctx, userID, fileID)
	if err != nil {
		return err
	}
	if err := s.files.Delete(ctx, f.ID); err != nil {
		return err
	}
	return s.storage.Delete(ctx, f.StoredPath)
}
