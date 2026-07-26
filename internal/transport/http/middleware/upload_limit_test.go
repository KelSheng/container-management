package middleware_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"container-mgmt/internal/transport/http/middleware"
)

func newUploadLimitRouter(maxBytes int64) *gin.Engine {
	r := gin.New()
	r.POST("/upload", middleware.MaxUploadSize(maxBytes), func(c *gin.Context) {
		_, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.String(http.StatusRequestEntityTooLarge, "too large")
			return
		}
		c.Status(http.StatusOK)
	})
	return r
}

func TestMaxUploadSize_AllowsUnderLimit(t *testing.T) {
	r := newUploadLimitRouter(1024)
	req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewBufferString(strings.Repeat("a", 100)))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestMaxUploadSize_RejectsOverLimit(t *testing.T) {
	r := newUploadLimitRouter(100)
	req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewBufferString(strings.Repeat("a", 1000)))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}
