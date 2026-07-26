package http

import (
	"github.com/gin-gonic/gin"

	"container-mgmt/internal/service/auth"
	"container-mgmt/internal/transport/http/handler"
	"container-mgmt/internal/transport/http/middleware"
)

type Handlers struct {
	Auth      *handler.AuthHandler
	User      *handler.UserHandler
	File      *handler.FileHandler
	Container *handler.ContainerHandler
	Job       *handler.JobHandler
}

func NewRouter(h *Handlers, authService *auth.Service, maxUploadSizeBytes int64, corsOrigin string) *gin.Engine {
	r := gin.New()
	r.Use(middleware.Recovery(), middleware.Logging(), middleware.CORS(corsOrigin))

	v1 := r.Group("/api/v1")

	authGroup := v1.Group("/auth")
	{
		authGroup.POST("/register", h.Auth.Register)
		authGroup.POST("/login", h.Auth.Login)
		authGroup.POST("/refresh", h.Auth.Refresh)
		authGroup.GET("/oauth/:provider/login", h.Auth.OAuthLoginRedirect)
		authGroup.GET("/oauth/:provider/callback", h.Auth.OAuthCallback)
	}

	protected := v1.Group("")
	protected.Use(middleware.Auth(authService))
	{
		protected.GET("/users/me", h.User.Me)
		protected.PATCH("/users/me", h.User.UpdateMe)

		files := protected.Group("/files")
		{
			files.POST("", middleware.MaxUploadSize(maxUploadSizeBytes), h.File.Upload)
			files.GET("", h.File.List)
			files.GET("/:file_id", h.File.Get)
			files.GET("/:file_id/download", h.File.Download)
			files.DELETE("/:file_id", h.File.Delete)
		}

		containers := protected.Group("/containers")
		{
			containers.POST("", h.Container.Create)
			containers.GET("", h.Container.List)
			containers.GET("/:container_id", h.Container.Get)
			containers.POST("/:container_id/start", h.Container.Start)
			containers.POST("/:container_id/stop", h.Container.Stop)
			containers.DELETE("/:container_id", h.Container.Remove)
			containers.GET("/:container_id/logs", h.Container.Logs)
		}

		protected.GET("/jobs/:job_id", h.Job.Get)
	}

	return r
}
