package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"container-mgmt/internal/service/auth"
	"container-mgmt/internal/testutil"
	"container-mgmt/internal/transport/http/middleware"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func newAuthService() (*auth.Service, *auth.TokenIssuer) {
	tokens := auth.NewTokenIssuer("test-secret", time.Minute, time.Hour)
	return auth.NewService(testutil.NewFakeUserRepository(), tokens, auth.NewOAuthProviders("", "", "", "", "", "")), tokens
}

func newProtectedRouter(authService *auth.Service) *gin.Engine {
	r := gin.New()
	r.GET("/protected", middleware.Auth(authService), func(c *gin.Context) {
		userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
		c.JSON(http.StatusOK, gin.H{"user_id": userID.String()})
	})
	return r
}

func TestAuth_MissingHeader(t *testing.T) {
	authService, _ := newAuthService()
	r := newProtectedRouter(authService)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestAuth_MalformedHeader(t *testing.T) {
	authService, _ := newAuthService()
	r := newProtectedRouter(authService)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestAuth_InvalidToken(t *testing.T) {
	authService, _ := newAuthService()
	r := newProtectedRouter(authService)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer garbage")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestAuth_ValidToken(t *testing.T) {
	authService, tokens := newAuthService()
	r := newProtectedRouter(authService)
	userID := uuid.New()

	tok, err := tokens.IssueAccessToken(userID)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body=%s", w.Code, http.StatusOK, w.Body.String())
	}
}

func TestAuth_RefreshTokenRejectedAsAccessToken(t *testing.T) {
	authService, tokens := newAuthService()
	r := newProtectedRouter(authService)
	userID := uuid.New()

	tok, err := tokens.IssueRefreshToken(userID)
	if err != nil {
		t.Fatalf("IssueRefreshToken: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}
