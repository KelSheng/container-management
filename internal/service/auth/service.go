package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"container-mgmt/internal/domain"
)

type TokenPair struct {
	AccessToken  string
	RefreshToken string
}

type Service struct {
	users     domain.UserRepository
	tokens    *TokenIssuer
	providers *OAuthProviders
}

func NewService(users domain.UserRepository, tokens *TokenIssuer, providers *OAuthProviders) *Service {
	return &Service{users: users, tokens: tokens, providers: providers}
}

func (s *Service) Register(ctx context.Context, email, password, displayName string) (*domain.User, error) {
	if _, err := s.users.GetByEmail(ctx, email); err == nil {
		return nil, domain.ErrConflict
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	u := &domain.User{Email: email, PasswordHash: hash, DisplayName: displayName}
	if err := s.users.Create(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (*TokenPair, error) {
	u, err := s.users.GetByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	if u.PasswordHash == "" || !VerifyPassword(u.PasswordHash, password) {
		return nil, domain.ErrUnauthorized
	}
	return s.issueTokenPair(u.ID)
}

// OAuthLogin exchanges an OAuth2 authorization code for the provider's
// profile, finds or creates the matching local user, and issues our own
// JWT pair — the same token contract as password login.
func (s *Service) OAuthLogin(ctx context.Context, provider, code string) (*TokenPair, error) {
	profile, err := s.providers.Exchange(ctx, provider, code)
	if err != nil {
		return nil, err
	}

	u, err := s.users.GetByOAuthSubject(ctx, provider, profile.SubjectID)
	if errors.Is(err, domain.ErrNotFound) {
		u, err = s.findOrCreateOAuthUser(ctx, provider, profile)
	}
	if err != nil {
		return nil, err
	}
	return s.issueTokenPair(u.ID)
}

func (s *Service) findOrCreateOAuthUser(ctx context.Context, provider string, profile *OAuthProfile) (*domain.User, error) {
	if existing, err := s.users.GetByEmail(ctx, profile.Email); err == nil {
		return existing, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	u := &domain.User{
		Email:          profile.Email,
		DisplayName:    profile.Name,
		OAuthProvider:  provider,
		OAuthSubjectID: profile.SubjectID,
	}
	if err := s.users.Create(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) AuthCodeURL(provider, state string) (string, error) {
	return s.providers.AuthCodeURL(provider, state)
}

func (s *Service) Refresh(ctx context.Context, refreshTokenStr string) (*TokenPair, error) {
	userID, err := s.tokens.ParseRefreshToken(refreshTokenStr)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	if _, err := s.users.GetByID(ctx, userID); err != nil {
		return nil, domain.ErrUnauthorized
	}
	return s.issueTokenPair(userID)
}

func (s *Service) ValidateAccessToken(tokenStr string) (uuid.UUID, error) {
	userID, err := s.tokens.ParseAccessToken(tokenStr)
	if err != nil {
		return uuid.Nil, domain.ErrUnauthorized
	}
	return userID, nil
}

func (s *Service) issueTokenPair(userID uuid.UUID) (*TokenPair, error) {
	access, err := s.tokens.IssueAccessToken(userID)
	if err != nil {
		return nil, err
	}
	refresh, err := s.tokens.IssueRefreshToken(userID)
	if err != nil {
		return nil, err
	}
	return &TokenPair{AccessToken: access, RefreshToken: refresh}, nil
}
