package filestorage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
)

func newStorage(t *testing.T) *LocalFileStorage {
	t.Helper()
	dir := t.TempDir()
	s, err := NewLocalFileStorage(dir)
	if err != nil {
		t.Fatalf("NewLocalFileStorage: %v", err)
	}
	return s
}

func TestLocalFileStorage_SaveOpenRoundTrip(t *testing.T) {
	s := newStorage(t)
	userID := uuid.New()

	storedPath, checksum, size, err := s.Save(context.Background(), userID, "notes.txt", bytes.NewBufferString("hello world"))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if size != int64(len("hello world")) {
		t.Errorf("size = %d, want %d", size, len("hello world"))
	}
	if checksum == "" {
		t.Error("checksum should not be empty")
	}

	rc, err := s.Open(context.Background(), storedPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rc.Close()
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(got) != "hello world" {
		t.Errorf("content = %q, want %q", got, "hello world")
	}
}

func TestLocalFileStorage_SaveChecksumIsSHA256(t *testing.T) {
	s := newStorage(t)
	_, checksum1, _, err := s.Save(context.Background(), uuid.New(), "a.txt", bytes.NewBufferString("same content"))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	_, checksum2, _, err := s.Save(context.Background(), uuid.New(), "b.txt", bytes.NewBufferString("same content"))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if checksum1 != checksum2 {
		t.Errorf("identical content produced different checksums: %q vs %q", checksum1, checksum2)
	}
	if len(checksum1) != 64 { // hex-encoded sha256
		t.Errorf("checksum length = %d, want 64 (hex sha256)", len(checksum1))
	}
}

func TestLocalFileStorage_SaveStripsPathFromFilename(t *testing.T) {
	s := newStorage(t)
	userID := uuid.New()

	storedPath, _, _, err := s.Save(context.Background(), userID, "../../etc/passwd", bytes.NewBufferString("x"))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !isWithinUserDir(t, s.baseDir, userID.String(), storedPath) {
		t.Errorf("storedPath %q escaped the user directory", storedPath)
	}
}

func isWithinUserDir(t *testing.T, baseDir, userID, storedPath string) bool {
	t.Helper()
	rel, err := filepath.Rel(filepath.Join(baseDir, userID), filepath.Join(baseDir, storedPath))
	if err != nil {
		return false
	}
	return !filepath.IsAbs(rel) && rel != ".." && len(rel) > 0 && rel[0] != '.'
}

func TestLocalFileStorage_Open_NotFound(t *testing.T) {
	s := newStorage(t)
	_, err := s.Open(context.Background(), "nope/does-not-exist")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Open(missing) error = %v, want ErrNotFound", err)
	}
}

func TestLocalFileStorage_Open_RejectsPathTraversal(t *testing.T) {
	s := newStorage(t)
	// Plant a file outside baseDir to prove traversal would otherwise succeed.
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("top secret"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	rel, err := filepath.Rel(s.baseDir, outsideFile)
	if err != nil {
		t.Fatalf("filepath.Rel: %v", err)
	}
	_, err = s.Open(context.Background(), rel)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("Open(traversal path %q) error = %v, want ErrInvalidInput", rel, err)
	}
}

func TestLocalFileStorage_Delete(t *testing.T) {
	s := newStorage(t)
	storedPath, _, _, err := s.Save(context.Background(), uuid.New(), "notes.txt", bytes.NewBufferString("bye"))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	if err := s.Delete(context.Background(), storedPath); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := s.Open(context.Background(), storedPath); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Open after Delete error = %v, want ErrNotFound", err)
	}
}

func TestLocalFileStorage_Delete_MissingFileIsNotAnError(t *testing.T) {
	s := newStorage(t)
	if err := s.Delete(context.Background(), "some-user/never-existed.txt"); err != nil {
		t.Errorf("Delete(missing) = %v, want nil (idempotent)", err)
	}
}

func TestLocalFileStorage_Delete_RejectsPathTraversal(t *testing.T) {
	s := newStorage(t)
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("top secret"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	rel, err := filepath.Rel(s.baseDir, outsideFile)
	if err != nil {
		t.Fatalf("filepath.Rel: %v", err)
	}

	if err := s.Delete(context.Background(), rel); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("Delete(traversal path) error = %v, want ErrInvalidInput", err)
	}
	if _, statErr := os.Stat(outsideFile); statErr != nil {
		t.Errorf("file outside baseDir was removed: %v", statErr)
	}
}
