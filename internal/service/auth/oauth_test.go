package auth

import (
	"context"
	"strings"
	"testing"
)

func TestNewOAuthProviders_OnlyConfiguredProvidersRegistered(t *testing.T) {
	// Only google configured.
	p := NewOAuthProviders("google-id", "google-secret", "https://example.com/google/cb", "", "", "")

	if _, err := p.AuthCodeURL("google", "state"); err != nil {
		t.Errorf("AuthCodeURL(google) unexpected error: %v", err)
	}
	if _, err := p.AuthCodeURL("github", "state"); err == nil {
		t.Error("AuthCodeURL(github) = nil error, want error since github was not configured")
	}
}

func TestOAuthProviders_AuthCodeURL(t *testing.T) {
	p := NewOAuthProviders("google-id", "google-secret", "https://example.com/google/cb", "gh-id", "gh-secret", "https://example.com/github/cb")

	url, err := p.AuthCodeURL("google", "the-state")
	if err != nil {
		t.Fatalf("AuthCodeURL: %v", err)
	}
	if !strings.Contains(url, "state=the-state") {
		t.Errorf("AuthCodeURL result %q does not embed the state param", url)
	}
	if !strings.Contains(url, "client_id=google-id") {
		t.Errorf("AuthCodeURL result %q does not embed the client_id", url)
	}
}

func TestOAuthProviders_AuthCodeURL_UnknownProvider(t *testing.T) {
	p := NewOAuthProviders("", "", "", "", "", "")
	if _, err := p.AuthCodeURL("bitbucket", "state"); err == nil {
		t.Error("AuthCodeURL(unknown provider) = nil error, want error")
	}
}

func TestOAuthProviders_Exchange_UnknownProvider(t *testing.T) {
	p := NewOAuthProviders("", "", "", "", "", "")
	if _, err := p.Exchange(context.Background(), "bitbucket", "code"); err == nil {
		t.Error("Exchange(unknown provider) = nil error, want error")
	}
}
