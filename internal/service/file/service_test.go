package file_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/service/file"
	"container-mgmt/internal/testutil"
)

func newService() (*file.Service, *testutil.FakeFileRepository, *testutil.FakeFileStorage) {
	files := testutil.NewFakeFileRepository()
	storage := testutil.NewFakeFileStorage()
	return file.NewService(files, storage), files, storage
}

func TestService_Upload_Success(t *testing.T) {
	svc, _, _ := newService()
	userID := uuid.New()

	f, err := svc.Upload(context.Background(), userID, "report.csv", bytes.NewBufferString("a,b,c"))
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if f.ContentType != "text/csv" {
		t.Errorf("ContentType = %q, want text/csv", f.ContentType)
	}
	if f.Status != domain.FileStatusAvailable {
		t.Errorf("Status = %q, want %q", f.Status, domain.FileStatusAvailable)
	}
	if f.SizeBytes != 5 {
		t.Errorf("SizeBytes = %d, want 5", f.SizeBytes)
	}
}

func TestService_Upload_UnsupportedExtension(t *testing.T) {
	svc, _, _ := newService()
	_, err := svc.Upload(context.Background(), uuid.New(), "malware.exe", bytes.NewBufferString("x"))
	if !errors.Is(err, file.ErrUnsupportedFileType) {
		t.Errorf("Upload(.exe) error = %v, want ErrUnsupportedFileType", err)
	}
}

func TestService_Upload_StorageFailure(t *testing.T) {
	svc, _, storage := newService()
	storage.SaveErr = errors.New("disk full")

	_, err := svc.Upload(context.Background(), uuid.New(), "ok.txt", bytes.NewBufferString("x"))
	if err == nil {
		t.Fatal("Upload should fail when storage.Save fails")
	}
}

func TestService_Upload_RepositoryFailureCleansUpStorage(t *testing.T) {
	svc, files, storage := newService()
	files.CreateErr = errors.New("db down")

	_, err := svc.Upload(context.Background(), uuid.New(), "ok.txt", bytes.NewBufferString("hello"))
	if err == nil {
		t.Fatal("Upload should fail when repository.Create fails")
	}
	// The service must delete the orphaned object it just saved to storage.
	if storage.Exists(storage.LastSavedPath) {
		t.Error("Upload left an orphaned object in storage after repository.Create failed")
	}
}

func TestService_List_ClampsLimit(t *testing.T) {
	svc, files, _ := newService()
	userID := uuid.New()
	for i := 0; i < 5; i++ {
		if err := files.Create(context.Background(), &domain.File{UserID: userID, Status: domain.FileStatusAvailable}); err != nil {
			t.Fatalf("seed Create: %v", err)
		}
	}

	got, err := svc.List(context.Background(), userID, "", 0, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 5 {
		t.Errorf("List with limit<=0 returned %d files, want 5 (default limit 20)", len(got))
	}

	got, err = svc.List(context.Background(), userID, "", 1000, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 5 {
		t.Errorf("List with limit>100 returned %d files, want 5", len(got))
	}
}

func TestService_Get_ForbiddenForOtherUser(t *testing.T) {
	svc, files, _ := newService()
	owner := uuid.New()
	f := &domain.File{UserID: owner, Status: domain.FileStatusAvailable}
	if err := files.Create(context.Background(), f); err != nil {
		t.Fatalf("seed Create: %v", err)
	}

	_, err := svc.Get(context.Background(), uuid.New(), f.ID)
	if !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Get(wrong user) error = %v, want ErrForbidden", err)
	}
}

func TestService_Get_NotFound(t *testing.T) {
	svc, _, _ := newService()
	_, err := svc.Get(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Get(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestService_Download(t *testing.T) {
	svc, _, _ := newService()
	userID := uuid.New()

	f, err := svc.Upload(context.Background(), userID, "notes.txt", bytes.NewBufferString("hello world"))
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}

	got, rc, err := svc.Download(context.Background(), userID, f.ID)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	defer rc.Close()
	if got.ID != f.ID {
		t.Errorf("Download returned file %v, want %v", got.ID, f.ID)
	}
}

func TestService_Delete(t *testing.T) {
	svc, _, storage := newService()
	userID := uuid.New()

	f, err := svc.Upload(context.Background(), userID, "notes.txt", bytes.NewBufferString("hello world"))
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if !storage.Exists(f.StoredPath) {
		t.Fatal("expected file to exist in storage before delete")
	}

	if err := svc.Delete(context.Background(), userID, f.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if storage.Exists(f.StoredPath) {
		t.Error("expected file to be removed from storage after delete")
	}
	if _, err := svc.Get(context.Background(), userID, f.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Get after delete error = %v, want ErrNotFound", err)
	}
}

func TestService_Delete_ForbiddenForOtherUser(t *testing.T) {
	svc, _, _ := newService()
	owner := uuid.New()
	f, err := svc.Upload(context.Background(), owner, "notes.txt", bytes.NewBufferString("hello"))
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if err := svc.Delete(context.Background(), uuid.New(), f.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Delete(wrong user) error = %v, want ErrForbidden", err)
	}
}
