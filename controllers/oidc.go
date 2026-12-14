package controllers

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/sessions"
	"github.com/raginx/gophish-ng/audit"
	ctx "github.com/raginx/gophish-ng/context"
	log "github.com/raginx/gophish-ng/logger"
	"github.com/raginx/gophish-ng/models"
	"github.com/raginx/gophish-ng/oidcauth"
)

const loginMethodOIDC = "oidc"

// Session keys holding the single-use values that tie an OIDC login request to
// its callback. They are cleared as soon as the callback consumes them.
const (
	sessionOIDCState    = "oidc_state"
	sessionOIDCNonce    = "oidc_nonce"
	sessionOIDCVerifier = "oidc_verifier"
	sessionOIDCNext     = "oidc_next"
)

// oidcExchangeTimeout bounds the token-exchange / discovery network calls made
// while handling the provider callback.
const oidcExchangeTimeout = 15 * time.Second

func (as *AdminServer) oidcEnabled() bool {
	return as.oidc != nil && as.oidc.Enabled()
}

func (as *AdminServer) oidcButtonLabel() string {
	if !as.oidcEnabled() {
		return ""
	}
	if label := as.oidc.ButtonLabel(); label != "" {
		return label
	}
	return "Login with SSO"
}

// OIDCLogin begins the OIDC Authorization Code flow: it mints a state and
// nonce, stashes them (and the PKCE verifier) in the session, and redirects the
// browser to the provider.
func (as *AdminServer) OIDCLogin(w http.ResponseWriter, r *http.Request) {
	if !as.oidcEnabled() {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	session := ctx.Get(r, "session").(*sessions.Session)

	state, err := randomToken()
	if err != nil {
		log.Error(err)
		as.oidcFailure(w, r, session, audit.ReasonOIDCError, nil, "Could not start SSO login")
		return
	}
	nonce, err := randomToken()
	if err != nil {
		log.Error(err)
		as.oidcFailure(w, r, session, audit.ReasonOIDCError, nil, "Could not start SSO login")
		return
	}

	authURL, verifier, err := as.oidc.AuthCodeURL(r.Context(), state, nonce)
	if err != nil {
		// Operational: provider discovery/unreachable. The local break-glass
		// login is unaffected.
		log.Error(err)
		as.oidcFailure(w, r, session, audit.ReasonOIDCError, nil, "SSO provider is unavailable")
		return
	}

	session.Values[sessionOIDCState] = state
	session.Values[sessionOIDCNonce] = nonce
	session.Values[sessionOIDCVerifier] = verifier
	session.Values[sessionOIDCNext] = sanitizeNext(r.FormValue("next"))
	if err := session.Save(r, w); err != nil {
		log.Error(err)
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

// OIDCCallback handles the provider's redirect back: it validates state,
// exchanges the code, verifies the ID token and nonce, then matches or links a
// local account and establishes the session.
func (as *AdminServer) OIDCCallback(w http.ResponseWriter, r *http.Request) {
	session := ctx.Get(r, "session").(*sessions.Session)

	// Consume the single-use flow values up front, whatever the outcome.
	state, _ := session.Values[sessionOIDCState].(string)
	nonce, _ := session.Values[sessionOIDCNonce].(string)
	verifier, _ := session.Values[sessionOIDCVerifier].(string)
	next, _ := session.Values[sessionOIDCNext].(string)
	clearOIDCSession(session)

	if !as.oidcEnabled() {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	// A provider-reported error (e.g. the user denied consent).
	if e := r.URL.Query().Get("error"); e != "" {
		log.Errorf("oidc: provider returned error %q: %s", e, r.URL.Query().Get("error_description"))
		as.oidcFailure(w, r, session, audit.ReasonOIDCError, nil, "SSO login failed")
		return
	}

	// State must match the value stored before the redirect (CSRF defence).
	got := r.URL.Query().Get("state")
	if state == "" || got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(state)) != 1 {
		as.oidcFailure(w, r, session, audit.ReasonOIDCStateMismatch, nil, "SSO login failed")
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		as.oidcFailure(w, r, session, audit.ReasonOIDCError, nil, "SSO login failed")
		return
	}

	reqCtx, cancel := context.WithTimeout(r.Context(), oidcExchangeTimeout)
	defer cancel()
	identity, err := as.oidc.Exchange(reqCtx, code, verifier, nonce)
	if err != nil {
		if errors.Is(err, oidcauth.ErrAuthFailed) {
			as.oidcFailure(w, r, session, audit.ReasonOIDCInvalid, nil, "SSO login failed")
			return
		}
		// Operational problem (provider unreachable mid-flow).
		log.Error(err)
		as.oidcFailure(w, r, session, audit.ReasonOIDCError, nil, "SSO login failed")
		return
	}

	u, failReason, ok := resolveOIDCUser(identity)
	if !ok {
		actor := &audit.Actor{Username: identity.Username}
		if u.Id != 0 {
			actor.ID = u.Id
			actor.Username = u.Username
		}
		message := "No Gophish account is linked to this SSO identity"
		if failReason == audit.ReasonAccountLocked {
			message = "Account Locked"
		}
		as.oidcFailure(w, r, session, failReason, actor, message)
		return
	}

	u.LastLogin = time.Now().UTC()
	if err := models.PutUser(&u); err != nil {
		log.Error(err)
	}
	session.Values["id"] = u.Id
	if err := session.Save(r, w); err != nil {
		log.Error(err)
	}
	audit.Record(audit.Event{
		Event:    audit.EventLoginSuccess,
		Outcome:  audit.OutcomeSuccess,
		Actor:    &audit.Actor{ID: u.Id, Username: u.Username},
		SourceIP: audit.SourceIP(r),
		Details:  map[string]any{"method": loginMethodOIDC},
	})
	http.Redirect(w, r, sanitizeNext(next), http.StatusFound)
}

// resolveOIDCUser maps a verified OIDC identity to a local account. It first
// looks up the account already bound to (issuer, subject); failing that it
// links the identity to an existing, still-unlinked account matched by the
// username claim (match-existing-only: it never creates an account). It returns
// the resolved user, or an audit reason and ok=false on failure.
func resolveOIDCUser(identity oidcauth.Identity) (user models.User, failReason string, ok bool) {
	if u, err := models.GetUserByOIDC(identity.Issuer, identity.Subject); err == nil {
		if u.AccountLocked {
			return u, audit.ReasonAccountLocked, false
		}
		return u, "", true
	}

	// First login for this identity: link to an existing local account.
	u, err := models.GetUserByUsername(identity.Username)
	if err != nil {
		return models.User{}, audit.ReasonNoLocalAccount, false
	}
	// Refuse to hijack an account already bound to a different OIDC identity.
	if u.OIDCSubject != nil && *u.OIDCSubject != "" {
		return u, audit.ReasonOIDCIdentityConflict, false
	}
	if u.AccountLocked {
		return u, audit.ReasonAccountLocked, false
	}
	iss, sub := identity.Issuer, identity.Subject
	u.OIDCIssuer = &iss
	u.OIDCSubject = &sub
	if err := models.PutUser(&u); err != nil {
		log.Error(err)
		return models.User{}, audit.ReasonOIDCError, false
	}
	return u, "", true
}

// oidcFailure records a failed SSO login and returns the user to the login page
// with a flash message.
func (as *AdminServer) oidcFailure(w http.ResponseWriter, r *http.Request, session *sessions.Session, reason string, actor *audit.Actor, message string) {
	audit.Record(audit.Event{
		Event:    audit.EventLoginFailure,
		Outcome:  audit.OutcomeFailure,
		Reason:   reason,
		Actor:    actor,
		SourceIP: audit.SourceIP(r),
		Details:  map[string]any{"method": loginMethodOIDC},
	})
	Flash(w, r, "danger", message)
	if err := session.Save(r, w); err != nil {
		log.Error(err)
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}

func clearOIDCSession(session *sessions.Session) {
	delete(session.Values, sessionOIDCState)
	delete(session.Values, sessionOIDCNonce)
	delete(session.Values, sessionOIDCVerifier)
	delete(session.Values, sessionOIDCNext)
}

// sanitizeNext constrains a post-login redirect target to a local absolute
// path, mirroring nextOrIndex, so the OIDC flow cannot be abused as an open
// redirect.
func sanitizeNext(raw string) string {
	if raw == "" {
		return "/"
	}
	// Reject anything that isn't a plain local path (no scheme, no host).
	if strings.HasPrefix(raw, "//") || strings.Contains(raw, "://") {
		return "/"
	}
	if !strings.HasPrefix(raw, "/") {
		return "/"
	}
	return raw
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
