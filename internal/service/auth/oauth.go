package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
	"golang.org/x/oauth2/google"
)

// OAuthProfile is the normalized identity returned by any OAuth2 provider,
// used to find-or-create a local user and then issue our own JWT.
type OAuthProfile struct {
	SubjectID string
	Email     string
	Name      string
}

type OAuthProviders struct {
	configs map[string]*oauth2.Config
}

func NewOAuthProviders(googleClientID, googleClientSecret, googleRedirectURL,
	githubClientID, githubClientSecret, githubRedirectURL string) *OAuthProviders {
	p := &OAuthProviders{configs: map[string]*oauth2.Config{}}

	if googleClientID != "" {
		p.configs["google"] = &oauth2.Config{
			ClientID:     googleClientID,
			ClientSecret: googleClientSecret,
			RedirectURL:  googleRedirectURL,
			Scopes:       []string{"openid", "email", "profile"},
			Endpoint:     google.Endpoint,
		}
	}
	if githubClientID != "" {
		p.configs["github"] = &oauth2.Config{
			ClientID:     githubClientID,
			ClientSecret: githubClientSecret,
			RedirectURL:  githubRedirectURL,
			Scopes:       []string{"read:user", "user:email"},
			Endpoint:     github.Endpoint,
		}
	}
	return p
}

func (p *OAuthProviders) AuthCodeURL(provider, state string) (string, error) {
	cfg, ok := p.configs[provider]
	if !ok {
		return "", fmt.Errorf("unknown oauth provider %q", provider)
	}
	return cfg.AuthCodeURL(state, oauth2.AccessTypeOnline), nil
}

// Exchange trades the authorization code for a token and fetches the
// caller's normalized profile from the provider's user-info endpoint.
func (p *OAuthProviders) Exchange(ctx context.Context, provider, code string) (*OAuthProfile, error) {
	cfg, ok := p.configs[provider]
	if !ok {
		return nil, fmt.Errorf("unknown oauth provider %q", provider)
	}
	tok, err := cfg.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("exchange code: %w", err)
	}
	client := cfg.Client(ctx, tok)

	switch provider {
	case "google":
		return fetchGoogleProfile(client)
	case "github":
		return fetchGitHubProfile(client)
	default:
		return nil, fmt.Errorf("unsupported oauth provider %q", provider)
	}
}

func fetchGoogleProfile(client *http.Client) (*OAuthProfile, error) {
	resp, err := client.Get("https://www.googleapis.com/oauth2/v3/userinfo")
	if err != nil {
		return nil, fmt.Errorf("fetch google userinfo: %w", err)
	}
	defer resp.Body.Close()

	var body struct {
		Sub   string `json:"sub"`
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode google userinfo: %w", err)
	}
	return &OAuthProfile{SubjectID: body.Sub, Email: body.Email, Name: body.Name}, nil
}

func fetchGitHubProfile(client *http.Client) (*OAuthProfile, error) {
	resp, err := client.Get("https://api.github.com/user")
	if err != nil {
		return nil, fmt.Errorf("fetch github user: %w", err)
	}
	defer resp.Body.Close()

	var body struct {
		ID    int    `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
		Login string `json:"login"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode github user: %w", err)
	}

	email := body.Email
	if email == "" {
		email, err = fetchGitHubPrimaryEmail(client)
		if err != nil {
			return nil, err
		}
	}
	name := body.Name
	if name == "" {
		name = body.Login
	}
	return &OAuthProfile{SubjectID: fmt.Sprintf("%d", body.ID), Email: email, Name: name}, nil
}

func fetchGitHubPrimaryEmail(client *http.Client) (string, error) {
	resp, err := client.Get("https://api.github.com/user/emails")
	if err != nil {
		return "", fmt.Errorf("fetch github emails: %w", err)
	}
	defer resp.Body.Close()

	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&emails); err != nil {
		return "", fmt.Errorf("decode github emails: %w", err)
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			return e.Email, nil
		}
	}
	if len(emails) > 0 {
		return emails[0].Email, nil
	}
	return "", fmt.Errorf("no email available from github account")
}
