package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"container-mgmt/internal/transport/http/middleware"
)

func TestLogging_DoesNotAlterResponse(t *testing.T) {
	r := gin.New()
	r.Use(middleware.Logging())
	r.GET("/x", func(c *gin.Context) { c.JSON(http.StatusTeapot, gin.H{"ok": true}) })

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusTeapot {
		t.Errorf("status = %d, want %d", w.Code, http.StatusTeapot)
	}
}
