package filestorage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
)

// LocalFileStorage stores uploaded files on local/mounted disk under
// {baseDir}/{userID}/{uuid}_{filename}. Swap this out for an S3-backed
// implementation later without touching callers of domain.FileStorage.
type LocalFileStorage struct {
	baseDir string
}

func NewLocalFileStorage(baseDir string) (*LocalFileStorage, error) {
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create base storage dir: %w", err)
	}
	return &LocalFileStorage{baseDir: baseDir}, nil
}

func (s *LocalFileStorage) Save(ctx context.Context, userID uuid.UUID, filename string, r io.Reader) (string, string, int64, error) {
	userDir := filepath.Join(s.baseDir, userID.String())
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		return "", "", 0, fmt.Errorf("create user storage dir: %w", err)
	}

	safeName := filepath.Base(filename) // strip any path components to prevent traversal
	storedRelPath := filepath.Join(userID.String(), fmt.Sprintf("%s_%s", uuid.NewString(), safeName))
	absPath := filepath.Join(s.baseDir, storedRelPath)

	out, err := os.OpenFile(absPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return "", "", 0, fmt.Errorf("create file: %w", err)
	}
	defer out.Close()

	hasher := sha256.New()
	size, err := io.Copy(out, io.TeeReader(r, hasher))
	if err != nil {
		os.Remove(absPath)
		return "", "", 0, fmt.Errorf("write file: %w", err)
	}

	return storedRelPath, hex.EncodeToString(hasher.Sum(nil)), size, nil
}

func (s *LocalFileStorage) Open(ctx context.Context, storedPath string) (io.ReadCloser, error) {
	absPath, err := s.resolve(storedPath)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(absPath)
	if os.IsNotExist(err) {
		return nil, domain.ErrNotFound
	}
	return f, err
}

func (s *LocalFileStorage) Delete(ctx context.Context, storedPath string) error {
	absPath, err := s.resolve(storedPath)
	if err != nil {
		return err
	}
	err = os.Remove(absPath)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// resolve joins storedPath onto baseDir and rejects any path that escapes it.
func (s *LocalFileStorage) resolve(storedPath string) (string, error) {
	absBase, err := filepath.Abs(s.baseDir)
	if err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(filepath.Join(absBase, storedPath))
	if err != nil {
		return "", err
	}
	if absPath != absBase && !isWithinDir(absBase, absPath) {
		return "", domain.ErrInvalidInput
	}
	return absPath, nil
}

func isWithinDir(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != ".." && !filepath.IsAbs(rel) && len(rel) > 0 && rel[0] != '.'
}
