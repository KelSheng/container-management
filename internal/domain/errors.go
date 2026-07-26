package domain

import "errors"

var (
	ErrNotFound       = errors.New("resource not found")
	ErrForbidden      = errors.New("forbidden")
	ErrConflict       = errors.New("resource conflict")
	ErrInvalidInput   = errors.New("invalid input")
	ErrUnauthorized   = errors.New("unauthorized")
	ErrRuntimeFailure = errors.New("container runtime operation failed")
	ErrUnavailable    = errors.New("service is shutting down, retry shortly")
)
