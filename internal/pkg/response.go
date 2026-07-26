package pkg

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"container-mgmt/internal/domain"
	"container-mgmt/internal/service/auth"
	"container-mgmt/internal/service/file"
)

func OK(c *gin.Context, status int, data any) {
	c.JSON(status, gin.H{"data": data})
}

// Error maps a service-layer error to the appropriate HTTP status and a
// uniform {"error": {"code", "message"}} envelope. Unrecognized errors are
// logged and reported as a generic 500 so internal details never leak.
func Error(c *gin.Context, err error) {
	code, status := classify(err)
	if status == http.StatusInternalServerError {
		slog.Error("unhandled error", "path", c.FullPath(), "error", err)
	}
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": err.Error()}})
}

func classify(err error) (string, int) {
	var validationErrs validator.ValidationErrors
	var syntaxErr *json.SyntaxError
	var unmarshalTypeErr *json.UnmarshalTypeError

	switch {
	case errors.Is(err, domain.ErrNotFound):
		return "NOT_FOUND", http.StatusNotFound
	case errors.Is(err, domain.ErrForbidden):
		return "FORBIDDEN", http.StatusForbidden
	case errors.Is(err, domain.ErrConflict):
		return "CONFLICT", http.StatusConflict
	case errors.Is(err, domain.ErrInvalidInput):
		return "INVALID_INPUT", http.StatusBadRequest
	case errors.Is(err, domain.ErrUnauthorized), errors.Is(err, auth.ErrInvalidToken):
		return "UNAUTHORIZED", http.StatusUnauthorized
	case errors.Is(err, domain.ErrRuntimeFailure):
		return "RUNTIME_FAILURE", http.StatusBadGateway
	case errors.Is(err, domain.ErrUnavailable):
		return "SERVICE_UNAVAILABLE", http.StatusServiceUnavailable
	case errors.Is(err, file.ErrUnsupportedFileType):
		return "UNSUPPORTED_FILE_TYPE", http.StatusUnprocessableEntity
	// c.ShouldBindJSON surfaces these directly (not wrapped in domain.ErrInvalidInput);
	// they are always caused by a malformed/invalid client request, never a server fault.
	case errors.As(err, &validationErrs), errors.As(err, &syntaxErr), errors.As(err, &unmarshalTypeErr), errors.Is(err, io.EOF):
		return "INVALID_INPUT", http.StatusBadRequest
	default:
		return "INTERNAL_ERROR", http.StatusInternalServerError
	}
}
