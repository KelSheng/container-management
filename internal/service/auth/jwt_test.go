package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTokenIssuer_AccessTokenRoundTrip(t *testing.T) {
	issuer := NewTokenIssuer("secret", time.Minute, time.Hour)
	userID := uuid.New()

	tok, err := issuer.IssueAccessToken(userID)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}

	got, err := issuer.ParseAccessToken(tok)
	if err != nil {
		t.Fatalf("ParseAccessToken: %v", err)
	}
	if got != userID {
		t.Errorf("got user ID %v, want %v", got, userID)
	}
}

func TestTokenIssuer_RefreshTokenRoundTrip(t *testing.T) {
	issuer := NewTokenIssuer("secret", time.Minute, time.Hour)
	userID := uuid.New()

	tok, err := issuer.IssueRefreshToken(userID)
	if err != nil {
		t.Fatalf("IssueRefreshToken: %v", err)
	}

	got, err := issuer.ParseRefreshToken(tok)
	if err != nil {
		t.Fatalf("ParseRefreshToken: %v", err)
	}
	if got != userID {
		t.Errorf("got user ID %v, want %v", got, userID)
	}
}

func TestTokenIssuer_TokenTypeIsEnforced(t *testing.T) {
	issuer := NewTokenIssuer("secret", time.Minute, time.Hour)
	userID := uuid.New()

	access, err := issuer.IssueAccessToken(userID)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	if _, err := issuer.ParseRefreshToken(access); err != ErrInvalidToken {
		t.Errorf("ParseRefreshToken(access token) = %v, want ErrInvalidToken", err)
	}

	refresh, err := issuer.IssueRefreshToken(userID)
	if err != nil {
		t.Fatalf("IssueRefreshToken: %v", err)
	}
	if _, err := issuer.ParseAccessToken(refresh); err != ErrInvalidToken {
		t.Errorf("ParseAccessToken(refresh token) = %v, want ErrInvalidToken", err)
	}
}

func TestTokenIssuer_ExpiredTokenIsRejected(t *testing.T) {
	issuer := NewTokenIssuer("secret", -time.Minute, time.Hour) // already expired
	userID := uuid.New()

	tok, err := issuer.IssueAccessToken(userID)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	if _, err := issuer.ParseAccessToken(tok); err != ErrInvalidToken {
		t.Errorf("ParseAccessToken(expired) = %v, want ErrInvalidToken", err)
	}
}

func TestTokenIssuer_WrongSecretIsRejected(t *testing.T) {
	issuer := NewTokenIssuer("secret-a", time.Minute, time.Hour)
	other := NewTokenIssuer("secret-b", time.Minute, time.Hour)
	userID := uuid.New()

	tok, err := issuer.IssueAccessToken(userID)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	if _, err := other.ParseAccessToken(tok); err != ErrInvalidToken {
		t.Errorf("ParseAccessToken(wrong secret) = %v, want ErrInvalidToken", err)
	}
}

func TestTokenIssuer_MalformedTokenIsRejected(t *testing.T) {
	issuer := NewTokenIssuer("secret", time.Minute, time.Hour)
	if _, err := issuer.ParseAccessToken("not-a-jwt"); err != ErrInvalidToken {
		t.Errorf("ParseAccessToken(malformed) = %v, want ErrInvalidToken", err)
	}
}

func TestTokenIssuer_RejectsAlgNone(t *testing.T) {
	issuer := NewTokenIssuer("secret", time.Minute, time.Hour)
	// alg=none unsigned token, classic JWT confusion attack payload.
	const noneToken = "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJ1aWQiOiJmMmU0YzM4Yy1lYjcxLTQzNzMtOTk2Yi01ZDlkZGZjMTdmODAiLCJ0eXAiOiJhY2Nlc3MifQ."
	if _, err := issuer.ParseAccessToken(noneToken); err != ErrInvalidToken {
		t.Errorf("ParseAccessToken(alg=none) = %v, want ErrInvalidToken", err)
	}
}
