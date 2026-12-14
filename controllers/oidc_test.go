package controllers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/raginx/gophish-ng/models"
	"github.com/raginx/gophish-ng/oidcauth"
)

// fakeOIDC is a stub OIDCAuthenticator that drives the SSO handlers without a
// real provider. AuthCodeURL echoes the handler-generated state/nonce (as the
// real one does) so the test can read the state back for the callback.
type fakeOIDC struct {
	enabled  bool
	identity oidcauth.Identity
	err      error
}

func (f fakeOIDC) Enabled() bool       { return f.enabled }
func (f fakeOIDC) ButtonLabel() string { return "" }

func (f fakeOIDC) AuthCodeURL(_ context.Context, state, nonce string) (string, string, error) {
	return "https://idp.example.test/authorize?state=" + url.QueryEscape(state) +
		"&nonce=" + url.QueryEscape(nonce), "verifier-" + state, nil
}

func (f fakeOIDC) Exchange(_ context.Context, _, _, _ string) (oidcauth.Identity, error) {
	return f.identity, f.err
}

func withOIDCServer(ctx *testContext, a OIDCAuthenticator) {
	ctx.adminServer.Close()
	ctx.adminServer = httptest.NewUnstartedServer(NewAdminServer(ctx.config.AdminConf, WithOIDC(a)).server.Handler)
	ctx.adminServer.Config.Addr = ctx.config.AdminConf.ListenURL
	ctx.adminServer.Start()
}

// beginOIDC performs GET /auth/oidc/login and returns the session cookie and
// the handler-minted state, as a real browser would carry them into the
// callback.
func beginOIDC(t *testing.T, ctx *testContext, client *http.Client) (cookie, state string) {
	t.Helper()
	resp, err := client.Get(fmt.Sprintf("%s/auth/oidc/login", ctx.adminServer.URL))
	if err != nil {
		t.Fatalf("GET /auth/oidc/login: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("login start: got status %d, want 302", resp.StatusCode)
	}
	cookie = cookiesFrom(resp)
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	state = loc.Query().Get("state")
	if state == "" {
		t.Fatal("expected a state parameter in the provider redirect")
	}
	return cookie, state
}

// cookiesFrom joins every Set-Cookie on a response into a single Cookie header
// value (name=value pairs), so both the CSRF and session cookies are carried
// into the next request - a browser would send them all, and Header.Get would
// only return the first.
func cookiesFrom(resp *http.Response) string {
	var parts []string
	for _, c := range resp.Header.Values("Set-Cookie") {
		if i := strings.Index(c, ";"); i >= 0 {
			c = c[:i]
		}
		parts = append(parts, c)
	}
	return strings.Join(parts, "; ")
}

func oidcCallback(t *testing.T, ctx *testContext, client *http.Client, cookie, state, code string) *http.Response {
	t.Helper()
	req, err := http.NewRequest("GET",
		fmt.Sprintf("%s/auth/oidc/callback?state=%s&code=%s", ctx.adminServer.URL, url.QueryEscape(state), code), nil)
	if err != nil {
		t.Fatalf("new callback request: %v", err)
	}
	req.Header.Set("Cookie", cookie)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET callback: %v", err)
	}
	return resp
}

func locationPath(t *testing.T, resp *http.Response) string {
	t.Helper()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse Location: %v", err)
	}
	return loc.Path
}

func TestOIDCLoginShowsButton(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	withOIDCServer(ctx, fakeOIDC{enabled: true})

	resp, err := http.Get(fmt.Sprintf("%s/login", ctx.adminServer.URL))
	if err != nil {
		t.Fatalf("GET /login: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(body), "oidc-login-button") {
		t.Error("expected the SSO login button on the login page when OIDC is enabled")
	}
}

func TestOIDCLoginHiddenWhenDisabled(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	withOIDCServer(ctx, fakeOIDC{enabled: false})

	resp, err := http.Get(fmt.Sprintf("%s/login", ctx.adminServer.URL))
	if err != nil {
		t.Fatalf("GET /login: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if strings.Contains(string(body), "oidc-login-button") {
		t.Error("SSO button should be hidden when OIDC is disabled")
	}
}

func TestOIDCCallbackLinksAndLogsIn(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	identity := oidcauth.Identity{Issuer: "https://idp.test", Subject: "sub-admin-1", Username: "admin"}
	withOIDCServer(ctx, fakeOIDC{enabled: true, identity: identity})

	client := noRedirectClient()
	cookie, state := beginOIDC(t, ctx, client)
	resp := oidcCallback(t, ctx, client, cookie, state, "the-code")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound || locationPath(t, resp) != "/" {
		t.Fatalf("expected successful login redirect to /, got status %d location %q",
			resp.StatusCode, resp.Header.Get("Location"))
	}
	// First-login linking must have persisted the (issuer, subject) binding.
	u, err := models.GetUserByOIDC(identity.Issuer, identity.Subject)
	if err != nil {
		t.Fatalf("expected admin to be linked to the OIDC identity: %v", err)
	}
	if u.Username != "admin" {
		t.Errorf("linked user = %q, want admin", u.Username)
	}
}

func TestOIDCCallbackLoginByExistingSubject(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	// Pre-link admin to a stable identity.
	iss, sub := "https://idp.test", "sub-admin-stable"
	admin, err := models.GetUserByUsername("admin")
	if err != nil {
		t.Fatalf("get admin: %v", err)
	}
	admin.OIDCIssuer, admin.OIDCSubject = &iss, &sub
	if err := models.PutUser(&admin); err != nil {
		t.Fatalf("link admin: %v", err)
	}
	// Same subject, but a *different* username claim: lookup must be by subject.
	withOIDCServer(ctx, fakeOIDC{enabled: true, identity: oidcauth.Identity{Issuer: iss, Subject: sub, Username: "renamed-in-idp"}})

	client := noRedirectClient()
	cookie, state := beginOIDC(t, ctx, client)
	resp := oidcCallback(t, ctx, client, cookie, state, "the-code")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound || locationPath(t, resp) != "/" {
		t.Fatalf("expected login by subject to succeed, got status %d location %q",
			resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestOIDCCallbackNoLocalAccount(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	withOIDCServer(ctx, fakeOIDC{enabled: true, identity: oidcauth.Identity{Issuer: "https://idp.test", Subject: "ghost-sub", Username: "ghost"}})

	client := noRedirectClient()
	cookie, state := beginOIDC(t, ctx, client)
	resp := oidcCallback(t, ctx, client, cookie, state, "the-code")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound || locationPath(t, resp) != "/login" {
		t.Fatalf("expected rejection to /login, got status %d location %q",
			resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestOIDCCallbackIdentityConflict(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	// admin is already bound to one identity...
	iss, other := "https://idp.test", "sub-already-bound"
	admin, err := models.GetUserByUsername("admin")
	if err != nil {
		t.Fatalf("get admin: %v", err)
	}
	admin.OIDCIssuer, admin.OIDCSubject = &iss, &other
	if err := models.PutUser(&admin); err != nil {
		t.Fatalf("link admin: %v", err)
	}
	// ...now a *new* subject arrives claiming the same username -> refuse.
	withOIDCServer(ctx, fakeOIDC{enabled: true, identity: oidcauth.Identity{Issuer: iss, Subject: "new-sub", Username: "admin"}})

	client := noRedirectClient()
	cookie, state := beginOIDC(t, ctx, client)
	resp := oidcCallback(t, ctx, client, cookie, state, "the-code")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound || locationPath(t, resp) != "/login" {
		t.Fatalf("expected conflict rejection to /login, got status %d location %q",
			resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestOIDCCallbackExchangeFailure(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	withOIDCServer(ctx, fakeOIDC{enabled: true, err: oidcauth.ErrAuthFailed})

	client := noRedirectClient()
	cookie, state := beginOIDC(t, ctx, client)
	resp := oidcCallback(t, ctx, client, cookie, state, "the-code")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound || locationPath(t, resp) != "/login" {
		t.Fatalf("expected failed exchange to redirect to /login, got status %d location %q",
			resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestOIDCCallbackStateMismatch(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	withOIDCServer(ctx, fakeOIDC{enabled: true, identity: oidcauth.Identity{Issuer: "https://idp.test", Subject: "s", Username: "admin"}})

	client := noRedirectClient()
	cookie, _ := beginOIDC(t, ctx, client)
	// Present a forged state that does not match the session.
	resp := oidcCallback(t, ctx, client, cookie, "forged-state", "the-code")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound || locationPath(t, resp) != "/login" {
		t.Fatalf("expected state mismatch to redirect to /login, got status %d location %q",
			resp.StatusCode, resp.Header.Get("Location"))
	}
	// The forged attempt must not have established a session binding.
	if _, err := models.GetUserByOIDC("https://idp.test", "s"); err == nil {
		t.Error("state mismatch must not link or log in any account")
	}
}
