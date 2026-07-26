package handler

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/pkg"
	"container-mgmt/internal/service/container"
	"container-mgmt/internal/transport/http/middleware"
)

type ContainerHandler struct {
	containers *container.Service
}

func NewContainerHandler(containers *container.Service) *ContainerHandler {
	return &ContainerHandler{containers: containers}
}

type createContainerRequest struct {
	Name        string `json:"name" binding:"required"`
	RuntimeType string `json:"runtime_type" binding:"required,oneof=docker k8s"`
	Image       string `json:"image" binding:"required"`
	CPULimit    string `json:"cpu_limit"`
	MemoryLimit string `json:"memory_limit"`
}

func (h *ContainerHandler) Create(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	var req createContainerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.Error(c, err)
		return
	}

	j, err := h.containers.CreateAsync(c.Request.Context(), userID, container.CreateInput{
		Name:        req.Name,
		RuntimeType: domain.RuntimeType(req.RuntimeType),
		Image:       req.Image,
		CPULimit:    req.CPULimit,
		MemoryLimit: req.MemoryLimit,
	})
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusAccepted, toJobResponse(j))
}

func (h *ContainerHandler) List(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))

	containers, err := h.containers.List(c.Request.Context(), userID, limit, offset)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	resp := make([]gin.H, 0, len(containers))
	for _, ctr := range containers {
		resp = append(resp, toContainerResponse(ctr))
	}
	pkg.OK(c, http.StatusOK, resp)
}

func (h *ContainerHandler) Get(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	containerID, err := parseContainerID(c)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	ctr, err := h.containers.Get(c.Request.Context(), userID, containerID)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, toContainerResponse(ctr))
}

func (h *ContainerHandler) Start(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	containerID, err := parseContainerID(c)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	ctr, err := h.containers.Start(c.Request.Context(), userID, containerID)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, toContainerResponse(ctr))
}

func (h *ContainerHandler) Stop(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	containerID, err := parseContainerID(c)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	ctr, err := h.containers.Stop(c.Request.Context(), userID, containerID)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, toContainerResponse(ctr))
}

func (h *ContainerHandler) Remove(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	containerID, err := parseContainerID(c)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	j, err := h.containers.RemoveAsync(c.Request.Context(), userID, containerID)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusAccepted, toJobResponse(j))
}

func (h *ContainerHandler) Logs(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	containerID, err := parseContainerID(c)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	logs, err := h.containers.Logs(c.Request.Context(), userID, containerID)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, gin.H{"logs": logs})
}

func parseContainerID(c *gin.Context) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param("container_id"))
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: invalid container_id", domain.ErrInvalidInput)
	}
	return id, nil
}

func toJobResponse(j *domain.Job) gin.H {
	resp := gin.H{
		"job_id":      j.ID,
		"type":        j.Type,
		"status":      j.Status,
		"resource_id": j.ResourceID,
		"created_at":  j.CreatedAt,
	}
	if j.Error != "" {
		resp["error"] = j.Error
	}
	return resp
}

func toContainerResponse(c *domain.Container) gin.H {
	return gin.H{
		"id":                  c.ID,
		"name":                c.Name,
		"runtime_type":        c.RuntimeType,
		"image":               c.Image,
		"status":              c.Status,
		"cpu_limit":           c.CPULimit,
		"memory_limit":        c.MemoryLimit,
		"mounted_volume_path": c.MountedVolumePath,
		"created_at":          c.CreatedAt,
	}
}
