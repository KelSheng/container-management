package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var ErrInvalidToken = errors.New("invalid or expired token")

type tokenType string

const (
	accessToken  tokenType = "access"
	refreshToken tokenType = "refresh"
)

type claims struct {
	UserID uuid.UUID `json:"uid"`
	Type   tokenType `json:"typ"`
	jwt.RegisteredClaims
}

type TokenIssuer struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewTokenIssuer(secret string, accessTTL, refreshTTL time.Duration) *TokenIssuer {
	return &TokenIssuer{secret: []byte(secret), accessTTL: accessTTL, refreshTTL: refreshTTL}
}

func (i *TokenIssuer) IssueAccessToken(userID uuid.UUID) (string, error) {
	return i.issue(userID, accessToken, i.accessTTL)
}

func (i *TokenIssuer) IssueRefreshToken(userID uuid.UUID) (string, error) {
	return i.issue(userID, refreshToken, i.refreshTTL)
}

func (i *TokenIssuer) issue(userID uuid.UUID, typ tokenType, ttl time.Duration) (string, error) {
	now := time.Now()
	c := claims{
		UserID: userID,
		Type:   typ,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	return t.SignedString(i.secret)
}

// ParseAccessToken validates the token and returns the embedded user ID.
// Returns ErrInvalidToken if the signature/expiry is invalid or the token
// is not an access token.
func (i *TokenIssuer) ParseAccessToken(tokenStr string) (uuid.UUID, error) {
	return i.parse(tokenStr, accessToken)
}

func (i *TokenIssuer) ParseRefreshToken(tokenStr string) (uuid.UUID, error) {
	return i.parse(tokenStr, refreshToken)
}

func (i *TokenIssuer) parse(tokenStr string, want tokenType) (uuid.UUID, error) {
	var c claims
	token, err := jwt.ParseWithClaims(tokenStr, &c, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return i.secret, nil
	})
	if err != nil || !token.Valid {
		return uuid.Nil, ErrInvalidToken
	}
	if c.Type != want {
		return uuid.Nil, ErrInvalidToken
	}
	return c.UserID, nil
}
