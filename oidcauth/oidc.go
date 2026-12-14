package oidcauth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// ErrAuthFailed is returned when authentication fails for a reason attributable
// to the end user or their credentials (code exchange rejected, ID token
// invalid, nonce mismatch). Operational problems (provider unreachable,
// discovery failure) are returned as other, wrapped errors so the caller can
// distinguish "wrong user" from "provider down".
var ErrAuthFailed = errors.New("oidc: authentication failed")

// defaultUsernameClaim is the ID token claim used to link to a local account on
// first login when UsernameClaim is not configured.
const defaultUsernameClaim = "preferred_username"

// Config holds the OIDC provider settings. It lives in this package (like
// ldap.Config) and is embedded in the main application config as the "oidc"
// block.
type Config struct {
	Enabled bool `json:"enabled"`
	// IssuerURL is the provider's issuer identifier, used for discovery of the
	// .well-known/openid-configuration document (e.g.
	// https://login.microsoftonline.com/<tenant>/v2.0 or
	// https://keycloak.example.com/realms/corp).
	IssuerURL    string `json:"issuer_url"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	// RedirectURL is the absolute callback URL registered with the provider,
	// e.g. https://admin.example.com/auth/oidc/callback.
	RedirectURL string `json:"redirect_url"`
	// Scopes requested from the provider. Defaults to ["openid", "profile"]
	// when empty; "openid" is always included.
	Scopes []string `json:"scopes"`
	// UsernameClaim is the ID token claim matched against the local Gophish
	// username when linking an account on first login. Defaults to
	// "preferred_username".
	UsernameClaim string `json:"username_claim"`
	// ButtonLabel overrides the text of the SSO button on the login page.
	ButtonLabel string `json:"button_label"`
}

// Identity is the verified result of a successful OIDC login.
type Identity struct {
	Issuer   string
	Subject  string
	Username string
}

// Authenticator performs the OIDC Authorization Code flow. It is safe for
// concurrent use. Discovery is deferred until the first operation.
type Authenticator struct {
	cfg           *Config
	usernameClaim string

	mu       sync.Mutex
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth2   *oauth2.Config
}

// NewAuthenticator validates the configuration and returns an Authenticator.
// When the config is nil or disabled it returns a disabled Authenticator (and a
// nil error) whose Enabled reports false. No network calls are made here;
// provider discovery happens lazily on first use.
func NewAuthenticator(c *Config) (*Authenticator, error) {
	if c == nil || !c.Enabled {
		return &Authenticator{cfg: &Config{}}, nil
	}
	if c.IssuerURL == "" {
		return nil, errors.New("oidc: issuer_url is required when enabled")
	}
	if c.ClientID == "" || c.ClientSecret == "" {
		return nil, errors.New("oidc: client_id and client_secret are required when enabled")
	}
	if c.RedirectURL == "" {
		return nil, errors.New("oidc: redirect_url is required when enabled")
	}
	if err := validateRedirectURL(c.RedirectURL); err != nil {
		return nil, err
	}
	usernameClaim := c.UsernameClaim
	if usernameClaim == "" {
		usernameClaim = defaultUsernameClaim
	}
	return &Authenticator{cfg: c, usernameClaim: usernameClaim}, nil
}

// validateRedirectURL enforces https for the callback so the authorization code
// is not exposed in cleartext. A plain-HTTP loopback address is permitted for
// local development only.
func validateRedirectURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("oidc: invalid redirect_url: %w", err)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if isLoopback(u.Hostname()) {
			return nil
		}
		return errors.New("oidc: redirect_url must use https (plain http is only allowed for loopback)")
	default:
		return fmt.Errorf("oidc: redirect_url must be an http(s) URL, got scheme %q", u.Scheme)
	}
}

func isLoopback(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// Enabled reports whether OIDC login is configured and active.
func (a *Authenticator) Enabled() bool {
	return a.cfg != nil && a.cfg.Enabled
}

// ButtonLabel returns the configured SSO button label, or empty if unset.
func (a *Authenticator) ButtonLabel() string {
	if a.cfg == nil {
		return ""
	}
	return a.cfg.ButtonLabel
}

// ensure performs provider discovery once, lazily, and builds the verifier and
// oauth2 config. It is retried on each call until it succeeds, so a provider
// that was down at the first attempt can recover without a restart.
func (a *Authenticator) ensure(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.provider != nil {
		return nil
	}
	provider, err := oidc.NewProvider(ctx, a.cfg.IssuerURL)
	if err != nil {
		return fmt.Errorf("oidc: provider discovery failed: %w", err)
	}
	scopes := a.cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "profile"}
	} else {
		scopes = ensureOpenID(scopes)
	}
	a.provider = provider
	a.verifier = provider.Verifier(&oidc.Config{ClientID: a.cfg.ClientID})
	a.oauth2 = &oauth2.Config{
		ClientID:     a.cfg.ClientID,
		ClientSecret: a.cfg.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  a.cfg.RedirectURL,
		Scopes:       scopes,
	}
	return nil
}

func ensureOpenID(scopes []string) []string {
	for _, s := range scopes {
		if s == oidc.ScopeOpenID {
			return scopes
		}
	}
	return append([]string{oidc.ScopeOpenID}, scopes...)
}

// AuthCodeURL builds the provider authorization URL for the given state and
// nonce and returns it along with the PKCE code verifier the caller must retain
// (in the user's session) for the subsequent Exchange.
func (a *Authenticator) AuthCodeURL(ctx context.Context, state, nonce string) (authURL, verifier string, err error) {
	if err := a.ensure(ctx); err != nil {
		return "", "", err
	}
	verifier = oauth2.GenerateVerifier()
	authURL = a.oauth2.AuthCodeURL(
		state,
		oidc.Nonce(nonce),
		oauth2.S256ChallengeOption(verifier),
	)
	return authURL, verifier, nil
}

// Exchange completes the flow: it exchanges the authorization code for tokens,
// verifies the ID token (signature, issuer, audience, expiry) and the nonce,
// and extracts the stable identity and the configured username claim.
//
// A rejected code, an invalid ID token or a nonce mismatch is reported as
// ErrAuthFailed. Transport/discovery problems are returned as other errors.
func (a *Authenticator) Exchange(ctx context.Context, code, verifier, nonce string) (Identity, error) {
	if err := a.ensure(ctx); err != nil {
		return Identity{}, err
	}
	token, err := a.oauth2.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		// A bad/expired/replayed code is an end-user failure, not operational.
		return Identity{}, fmt.Errorf("%w: code exchange: %v", ErrAuthFailed, err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return Identity{}, fmt.Errorf("%w: no id_token in token response", ErrAuthFailed)
	}
	idToken, err := a.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: id_token verification: %v", ErrAuthFailed, err)
	}
	if idToken.Nonce != nonce {
		return Identity{}, fmt.Errorf("%w: nonce mismatch", ErrAuthFailed)
	}

	var claims map[string]any
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("%w: parsing claims: %v", ErrAuthFailed, err)
	}
	username, _ := claims[a.usernameClaim].(string)
	if username == "" {
		return Identity{}, fmt.Errorf("%w: username claim %q missing or empty", ErrAuthFailed, a.usernameClaim)
	}

	return Identity{
		Issuer:   idToken.Issuer,
		Subject:  idToken.Subject,
		Username: username,
	}, nil
}
