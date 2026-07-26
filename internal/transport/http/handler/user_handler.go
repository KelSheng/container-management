package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"container-mgmt/internal/pkg"
	"container-mgmt/internal/service/user"
	"container-mgmt/internal/transport/http/middleware"
)

type UserHandler struct {
	users *user.Service
}

func NewUserHandler(users *user.Service) *UserHandler {
	return &UserHandler{users: users}
}

func (h *UserHandler) Me(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	u, err := h.users.GetProfile(c.Request.Context(), userID)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, gin.H{
		"id": u.ID, "email": u.Email, "display_name": u.DisplayName,
	})
}

type updateProfileRequest struct {
	DisplayName string `json:"display_name" binding:"required"`
}

func (h *UserHandler) UpdateMe(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.Error(c, err)
		return
	}
	u, err := h.users.UpdateProfile(c.Request.Context(), userID, req.DisplayName)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, gin.H{
		"id": u.ID, "email": u.Email, "display_name": u.DisplayName,
	})
}
