package handler

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"github.com/gin-gonic/gin"

	"container-mgmt/internal/pkg"
	"container-mgmt/internal/service/auth"
)

type AuthHandler struct {
	auth *auth.Service
}

func NewAuthHandler(auth *auth.Service) *AuthHandler {
	return &AuthHandler{auth: auth}
}

type registerRequest struct {
	Email       string `json:"email" binding:"required,email"`
	Password    string `json:"password" binding:"required,min=8"`
	DisplayName string `json:"display_name"`
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.Error(c, err)
		return
	}
	u, err := h.auth.Register(c.Request.Context(), req.Email, req.Password, req.DisplayName)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusCreated, gin.H{"id": u.ID, "email": u.Email, "display_name": u.DisplayName})
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.Error(c, err)
		return
	}
	tokens, err := h.auth.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, gin.H{"access_token": tokens.AccessToken, "refresh_token": tokens.RefreshToken})
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.Error(c, err)
		return
	}
	tokens, err := h.auth.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, gin.H{"access_token": tokens.AccessToken, "refresh_token": tokens.RefreshToken})
}

func (h *AuthHandler) OAuthLoginRedirect(c *gin.Context) {
	provider := c.Param("provider")
	state, err := randomState()
	if err != nil {
		pkg.Error(c, err)
		return
	}
	// Note: for production use, `state` should be persisted (e.g. signed
	// cookie) and verified on callback to prevent CSRF; omitted here for brevity.
	url, err := h.auth.AuthCodeURL(provider, state)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	c.Redirect(http.StatusFound, url)
}

func (h *AuthHandler) OAuthCallback(c *gin.Context) {
	provider := c.Param("provider")
	code := c.Query("code")
	if code == "" {
		pkg.Error(c, errMissingCode)
		return
	}
	tokens, err := h.auth.OAuthLogin(c.Request.Context(), provider, code)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, gin.H{"access_token": tokens.AccessToken, "refresh_token": tokens.RefreshToken})
}

func randomState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
