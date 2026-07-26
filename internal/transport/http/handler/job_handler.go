package handler

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/pkg"
	"container-mgmt/internal/service/container"
	"container-mgmt/internal/transport/http/middleware"
)

// JobHandler lets clients poll the status of an asynchronous operation
// (currently container create/remove) started by ContainerHandler.
type JobHandler struct {
	containers *container.Service
}

func NewJobHandler(containers *container.Service) *JobHandler {
	return &JobHandler{containers: containers}
}

func (h *JobHandler) Get(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	jobID, err := uuid.Parse(c.Param("job_id"))
	if err != nil {
		pkg.Error(c, fmt.Errorf("%w: invalid job_id", domain.ErrInvalidInput))
		return
	}

	j, err := h.containers.GetJob(c.Request.Context(), userID, jobID)
	if err != nil {
		pkg.Error(c, err)
		return
	}
	pkg.OK(c, http.StatusOK, toJobResponse(j))
}
