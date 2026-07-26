package handler

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/pkg"
	"container-mgmt/internal/service/file"
	"container-mgmt/internal/transport/http/middleware"
)

type FileHandler struct {
	files *file.Service
}

func NewFileHandler(files *file.Service) *FileHandler {
	return &FileHandler{files: files}
}

func (h *FileHandler) Upload(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)

	fh, err := c.FormFile("file")
	if err != nil {
		pkg.Error(c, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err))
		return
	}
	src, err := fh.Open()
	if err != nil {
		pkg.Error(c, err)
		return
	}
	defer src.Close()

	f, err := h.files.Upload(c.Request.Context(), userID, fh.Filename, src)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusCreated, toFileResponse(f))
}

func (h *FileHandler) List(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	contentType := c.Query("content_type")
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))

	files, err := h.files.List(c.Request.Context(), userID, contentType, limit, offset)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	resp := make([]gin.H, 0, len(files))
	for _, f := range files {
		resp = append(resp, toFileResponse(f))
	}
	pkg.OK(c, http.StatusOK, resp)
}

func (h *FileHandler) Get(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	fileID, err := uuid.Parse(c.Param("file_id"))
	if err != nil {
		pkg.Error(c, fmt.Errorf("%w: invalid file_id", domain.ErrInvalidInput))
		return
	}
	f, err := h.files.Get(c.Request.Context(), userID, fileID)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, toFileResponse(f))
}

func (h *FileHandler) Download(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	fileID, err := uuid.Parse(c.Param("file_id"))
	if err != nil {
		pkg.Error(c, fmt.Errorf("%w: invalid file_id", domain.ErrInvalidInput))
		return
	}
	f, rc, err := h.files.Download(c.Request.Context(), userID, fileID)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	defer rc.Close()

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, f.OriginalFilename))
	c.Header("Content-Type", f.ContentType)
	if _, err := io.Copy(c.Writer, rc); err != nil {
		pkg.Error(c, err)
	}
}

func (h *FileHandler) Delete(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	fileID, err := uuid.Parse(c.Param("file_id"))
	if err != nil {
		pkg.Error(c, fmt.Errorf("%w: invalid file_id", domain.ErrInvalidInput))
		return
	}
	if err := h.files.Delete(c.Request.Context(), userID, fileID); err != nil {
		pkg.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func toFileResponse(f *domain.File) gin.H {
	return gin.H{
		"id":                f.ID,
		"original_filename": f.OriginalFilename,
		"content_type":      f.ContentType,
		"size_bytes":        f.SizeBytes,
		"status":            f.Status,
		"created_at":        f.CreatedAt,
	}
}
