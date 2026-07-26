package handler

import (
	"fmt"

	"container-mgmt/internal/domain"
)

var errMissingCode = fmt.Errorf("%w: missing OAuth2 authorization code", domain.ErrInvalidInput)
