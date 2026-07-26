package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"container-mgmt/internal/service/auth"
)

const UserIDKey = "user_id"

// Auth validates the Bearer JWT on every protected route and stores the
// resolved user ID in the Gin context for downstream handlers.
func Auth(authService *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(header, prefix) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": gin.H{"code": "UNAUTHORIZED", "message": "missing bearer token"},
			})
			return
		}

		tokenStr := strings.TrimPrefix(header, prefix)
		userID, err := authService.ValidateAccessToken(tokenStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": gin.H{"code": "UNAUTHORIZED", "message": "invalid or expired token"},
			})
			return
		}

		c.Set(UserIDKey, userID)
		c.Next()
	}
}
