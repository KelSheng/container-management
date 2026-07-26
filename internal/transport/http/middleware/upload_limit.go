package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// MaxUploadSize caps the request body size for upload routes so a client
// can't exhaust disk/memory with an oversized multipart payload.
func MaxUploadSize(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}
