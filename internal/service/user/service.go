package user

import (
	"context"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
)

type Service struct {
	users domain.UserRepository
}

func NewService(users domain.UserRepository) *Service {
	return &Service{users: users}
}

func (s *Service) GetProfile(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	return s.users.GetByID(ctx, userID)
}

func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, displayName string) (*domain.User, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	u.DisplayName = displayName
	if err := s.users.Update(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}
