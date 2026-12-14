package oidcauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

// testIDP is a minimal in-process OIDC provider: discovery document, JWKS, and
// a token endpoint that returns whatever ID token the test has staged.
type testIDP struct {
	server   *httptest.Server
	signer   jose.Signer
	clientID string
	idToken  string // returned by /token
}

func newTestIDP(t *testing.T) *testIDP {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: priv, KeyID: "test-key"}},
		(&jose.SignerOptions{}).WithType("JWT"),
	)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	idp := &testIDP{signer: signer, clientID: "test-client"}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		base := idp.server.URL
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 base,
			"authorization_endpoint": base + "/auth",
			"token_endpoint":         base + "/token",
			"jwks_uri":               base + "/keys",
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		pub := jose.JSONWebKey{Key: &priv.PublicKey, KeyID: "test-key", Algorithm: "RS256", Use: "sig"}
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{pub}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access-token",
			"token_type":   "Bearer",
			"id_token":     idp.idToken,
		})
	})
	idp.server = httptest.NewServer(mux)
	t.Cleanup(idp.server.Close)
	return idp
}

// signIDToken builds and signs an ID token with the given claims merged over a
// valid default set (issuer, audience, expiry).
func (idp *testIDP) signIDToken(t *testing.T, overrides map[string]any) string {
	t.Helper()
	now := time.Now()
	claims := map[string]any{
		"iss":                idp.server.URL,
		"sub":                "subject-123",
		"aud":                idp.clientID,
		"exp":                now.Add(time.Hour).Unix(),
		"iat":                now.Unix(),
		"preferred_username": "alice",
	}
	for k, v := range overrides {
		claims[k] = v
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	jws, err := idp.signer.Sign(payload)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	token, err := jws.CompactSerialize()
	if err != nil {
		t.Fatalf("serialize: %v", err)
	}
	return token
}

func (idp *testIDP) authenticator(t *testing.T) *Authenticator {
	t.Helper()
	a, err := NewAuthenticator(&Config{
		Enabled:      true,
		IssuerURL:    idp.server.URL,
		ClientID:     idp.clientID,
		ClientSecret: "test-secret",
		RedirectURL:  "http://127.0.0.1/auth/oidc/callback",
	})
	if err != nil {
		t.Fatalf("NewAuthenticator: %v", err)
	}
	return a
}

func TestNewAuthenticatorValidation(t *testing.T) {
	// Disabled / nil -> disabled authenticator, no error.
	for _, c := range []*Config{nil, {Enabled: false}} {
		a, err := NewAuthenticator(c)
		if err != nil {
			t.Fatalf("disabled config should not error: %v", err)
		}
		if a.Enabled() {
			t.Fatal("disabled config should report Enabled()=false")
		}
	}

	base := &Config{
		Enabled:      true,
		IssuerURL:    "https://issuer.example.com",
		ClientID:     "id",
		ClientSecret: "secret",
		RedirectURL:  "https://admin.example.com/auth/oidc/callback",
	}
	if _, err := NewAuthenticator(base); err != nil {
		t.Fatalf("valid config should not error: %v", err)
	}

	cases := map[string]func(*Config){
		"missing issuer":        func(c *Config) { c.IssuerURL = "" },
		"missing client id":     func(c *Config) { c.ClientID = "" },
		"missing client secret": func(c *Config) { c.ClientSecret = "" },
		"missing redirect":      func(c *Config) { c.RedirectURL = "" },
		"plaintext redirect":    func(c *Config) { c.RedirectURL = "http://admin.example.com/cb" },
		"non-http redirect":     func(c *Config) { c.RedirectURL = "ftp://admin.example.com/cb" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			c := *base
			mutate(&c)
			if _, err := NewAuthenticator(&c); err == nil {
				t.Fatalf("expected error for %q", name)
			}
		})
	}

	// A plaintext loopback redirect is allowed (local development).
	loop := *base
	loop.RedirectURL = "http://127.0.0.1:3333/auth/oidc/callback"
	if _, err := NewAuthenticator(&loop); err != nil {
		t.Fatalf("loopback http redirect should be allowed: %v", err)
	}
}

func TestAuthCodeURL(t *testing.T) {
	idp := newTestIDP(t)
	a := idp.authenticator(t)

	authURL, verifier, err := a.AuthCodeURL(context.Background(), "state-xyz", "nonce-abc")
	if err != nil {
		t.Fatalf("AuthCodeURL: %v", err)
	}
	if verifier == "" {
		t.Fatal("expected a non-empty PKCE verifier")
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth url: %v", err)
	}
	q := u.Query()
	checks := map[string]string{
		"state":                 "state-xyz",
		"nonce":                 "nonce-abc",
		"client_id":             idp.clientID,
		"code_challenge_method": "S256",
		"response_type":         "code",
	}
	for k, want := range checks {
		if got := q.Get(k); got != want {
			t.Errorf("auth url %s = %q, want %q", k, got, want)
		}
	}
	if q.Get("code_challenge") == "" {
		t.Error("expected a PKCE code_challenge in the auth url")
	}
	if scope := q.Get("scope"); scope == "" {
		t.Error("expected scopes in the auth url")
	}
}

func TestExchangeSuccess(t *testing.T) {
	idp := newTestIDP(t)
	a := idp.authenticator(t)
	idp.idToken = idp.signIDToken(t, map[string]any{"nonce": "nonce-1", "sub": "user-sub-1", "preferred_username": "alice"})

	id, err := a.Exchange(context.Background(), "the-code", "verifier", "nonce-1")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if id.Subject != "user-sub-1" {
		t.Errorf("subject = %q, want user-sub-1", id.Subject)
	}
	if id.Issuer != idp.server.URL {
		t.Errorf("issuer = %q, want %q", id.Issuer, idp.server.URL)
	}
	if id.Username != "alice" {
		t.Errorf("username = %q, want alice", id.Username)
	}
}

func TestExchangeNonceMismatchFails(t *testing.T) {
	idp := newTestIDP(t)
	a := idp.authenticator(t)
	idp.idToken = idp.signIDToken(t, map[string]any{"nonce": "attacker-nonce"})

	_, err := a.Exchange(context.Background(), "the-code", "verifier", "expected-nonce")
	if !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed on nonce mismatch, got %v", err)
	}
}

func TestExchangeWrongAudienceFails(t *testing.T) {
	idp := newTestIDP(t)
	a := idp.authenticator(t)
	idp.idToken = idp.signIDToken(t, map[string]any{"nonce": "n", "aud": "someone-else"})

	_, err := a.Exchange(context.Background(), "the-code", "verifier", "n")
	if !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed on audience mismatch, got %v", err)
	}
}

func TestExchangeMissingUsernameClaimFails(t *testing.T) {
	idp := newTestIDP(t)
	a := idp.authenticator(t)
	idp.idToken = idp.signIDToken(t, map[string]any{"nonce": "n", "preferred_username": nil})

	_, err := a.Exchange(context.Background(), "the-code", "verifier", "n")
	if !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed when username claim is absent, got %v", err)
	}
}
