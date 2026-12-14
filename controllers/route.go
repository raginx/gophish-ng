package controllers

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/NYTimes/gziphandler"
	"github.com/gorilla/csrf"
	"github.com/gorilla/handlers"
	"github.com/gorilla/mux"
	"github.com/gorilla/sessions"
	"github.com/jordan-wright/unindexed"
	"github.com/raginx/gophish-ng/audit"
	"github.com/raginx/gophish-ng/auth"
	"github.com/raginx/gophish-ng/config"
	ctx "github.com/raginx/gophish-ng/context"
	"github.com/raginx/gophish-ng/controllers/api"
	"github.com/raginx/gophish-ng/ldap"
	log "github.com/raginx/gophish-ng/logger"
	mid "github.com/raginx/gophish-ng/middleware"
	"github.com/raginx/gophish-ng/middleware/ratelimit"
	"github.com/raginx/gophish-ng/models"
	"github.com/raginx/gophish-ng/oidcauth"
	"github.com/raginx/gophish-ng/util"
	"github.com/raginx/gophish-ng/worker"
)

// AdminServerOption is a functional option that is used to configure the
// admin server
type AdminServerOption func(*AdminServer)

// LDAPAuthenticator verifies credentials against an external directory and
// returns the canonical username to match a local account against. It is
// satisfied by *ldap.Authenticator; a nil authenticator means LDAP is off.
type LDAPAuthenticator interface {
	Enabled() bool
	Authenticate(username, password string) (string, error)
}

// OIDCAuthenticator drives the OpenID Connect Authorization Code flow. It is
// satisfied by *oidcauth.Authenticator; a nil authenticator means OIDC is off.
type OIDCAuthenticator interface {
	Enabled() bool
	ButtonLabel() string
	AuthCodeURL(ctx context.Context, state, nonce string) (url, verifier string, err error)
	Exchange(ctx context.Context, code, verifier, nonce string) (oidcauth.Identity, error)
}

// AdminServer is an HTTP server that implements the administrative Gophish
// handlers, including the dashboard and REST API.
type AdminServer struct {
	server  *http.Server
	worker  worker.Worker
	config  config.AdminServer
	limiter *ratelimit.PostLimiter
	ldap    LDAPAuthenticator
	oidc    OIDCAuthenticator
}

var defaultTLSConfig = &tls.Config{
	CurvePreferences: []tls.CurveID{
		tls.X25519,
		tls.CurveP256,
	},
	MinVersion: tls.VersionTLS12,
	CipherSuites: []uint16{
		tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305,
		tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
		tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,

		// Kept for backwards compatibility with some clients
		tls.TLS_RSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_RSA_WITH_AES_128_GCM_SHA256,
	},
}

// WithWorker is an option that sets the background worker.
func WithWorker(w worker.Worker) AdminServerOption {
	return func(as *AdminServer) {
		as.worker = w
	}
}

// WithLDAP is an option that sets the LDAP authenticator used by the login
// handler. When unset (or disabled), only local password login is available.
func WithLDAP(a LDAPAuthenticator) AdminServerOption {
	return func(as *AdminServer) {
		as.ldap = a
	}
}

// WithOIDC is an option that sets the OIDC authenticator used by the SSO login
// routes. When unset (or disabled), the SSO button is hidden and only local
// (and, if configured, LDAP) login is available.
func WithOIDC(a OIDCAuthenticator) AdminServerOption {
	return func(as *AdminServer) {
		as.oidc = a
	}
}

// NewAdminServer returns a new instance of the AdminServer with the
// provided config and options applied.
func NewAdminServer(config config.AdminServer, options ...AdminServerOption) *AdminServer {
	defaultWorker, _ := worker.New()
	defaultServer := &http.Server{
		ReadTimeout: 10 * time.Second,
		Addr:        config.ListenURL,
	}
	defaultLimiter := ratelimit.NewPostLimiter()
	as := &AdminServer{
		worker:  defaultWorker,
		server:  defaultServer,
		limiter: defaultLimiter,
		config:  config,
	}
	for _, opt := range options {
		opt(as)
	}
	as.registerRoutes()
	return as
}

// Start launches the admin server, listening on the configured address.
func (as *AdminServer) Start() {
	if as.worker != nil {
		go as.worker.Start()
	}
	if as.config.UseTLS {
		// Only support TLS 1.2 and above - ref #1691, #1689
		as.server.TLSConfig = defaultTLSConfig
		err := util.CheckAndCreateSSL(as.config.CertPath, as.config.KeyPath)
		if err != nil {
			log.Fatal(err)
		}
		log.Infof("Starting admin server at https://%s", as.config.ListenURL)
		log.Fatal(as.server.ListenAndServeTLS(as.config.CertPath, as.config.KeyPath))
	}
	// If TLS isn't configured, just listen on HTTP
	log.Infof("Starting admin server at http://%s", as.config.ListenURL)
	log.Fatal(as.server.ListenAndServe())
}

// Shutdown attempts to gracefully shutdown the server.
func (as *AdminServer) Shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
	defer cancel()
	return as.server.Shutdown(ctx)
}

// SetupAdminRoutes creates the routes for handling requests to the web interface.
// This function returns an http.Handler to be used in http.ListenAndServe().
func (as *AdminServer) registerRoutes() {
	router := mux.NewRouter()
	// Kubernetes-style health endpoints. Intentionally unauthenticated so
	// probes don't need credentials, and only on the admin server
	router.HandleFunc("/healthz", as.Healthz).Methods("GET")
	router.HandleFunc("/readyz", as.Readyz).Methods("GET")
	router.HandleFunc("/version", as.Version).Methods("GET")
	// Base Front-end routes
	router.HandleFunc("/", mid.Use(as.Base, mid.RequireLogin))
	router.HandleFunc("/login", mid.Use(as.Login, as.limiter.Limit))
	// OIDC SSO routes. Intentionally unauthenticated (they establish the
	// session) and rate-limited like the login form.
	router.HandleFunc("/auth/oidc/login", mid.Use(as.OIDCLogin, as.limiter.Limit))
	router.HandleFunc("/auth/oidc/callback", mid.Use(as.OIDCCallback, as.limiter.Limit))
	router.HandleFunc("/logout", mid.Use(as.Logout, mid.RequireLogin))
	router.HandleFunc("/reset_password", mid.Use(as.ResetPassword, mid.RequireLogin))
	router.HandleFunc("/campaigns", mid.Use(as.Campaigns, mid.RequireLogin))
	router.HandleFunc("/campaigns/{id:[0-9]+}", mid.Use(as.CampaignID, mid.RequireLogin))
	router.HandleFunc("/campaigns/{id:[0-9]+}/report", mid.Use(as.CampaignReport, mid.RequireLogin))
	router.HandleFunc("/templates", mid.Use(as.Templates, mid.RequireLogin))
	router.HandleFunc("/groups", mid.Use(as.Groups, mid.RequireLogin))
	router.HandleFunc("/landing_pages", mid.Use(as.LandingPages, mid.RequireLogin))
	router.HandleFunc("/content-packs", mid.Use(as.ContentPacks, mid.RequirePermission(models.PermissionModifyObjects), mid.RequireLogin))
	router.HandleFunc("/sending_profiles", mid.Use(as.SendingProfiles, mid.RequireLogin))
	router.HandleFunc("/settings", mid.Use(as.Settings, mid.RequireLogin))
	router.HandleFunc("/oauth/imap/authorize", mid.Use(as.OAuthIMAPAuthorize, mid.RequireLogin))
	router.HandleFunc("/oauth/imap/callback", mid.Use(as.OAuthIMAPCallback, mid.RequireLogin))
	router.HandleFunc("/users", mid.Use(as.UserManagement, mid.RequirePermission(models.PermissionModifySystem), mid.RequireLogin))
	router.HandleFunc("/webhooks", mid.Use(as.Webhooks, mid.RequirePermission(models.PermissionModifySystem), mid.RequireLogin))
	router.HandleFunc("/impersonate", mid.Use(as.Impersonate, mid.RequirePermission(models.PermissionModifySystem), mid.RequireLogin))
	// Create the API routes
	api := api.NewServer(
		api.WithWorker(as.worker),
		api.WithLimiter(as.limiter),
	)
	router.PathPrefix("/api/").Handler(api)

	// Setup static file serving
	router.PathPrefix("/").Handler(http.FileServer(unindexed.Dir("./static/")))

	// Setup CSRF Protection
	csrfKey := []byte(as.config.CSRFKey)
	if len(csrfKey) == 0 {
		csrfKey = []byte(auth.GenerateSecureKey(auth.APIKeyLength))
	}
	csrfHandler := csrf.Protect(csrfKey,
		csrf.FieldName("csrf_token"),
		csrf.Secure(as.config.UseTLS),
		csrf.TrustedOrigins(as.config.TrustedOrigins))
	adminHandler := csrfHandler(router)
	if !as.config.UseTLS {
		// Without TLS there's no MITM-injected-form scenario for the strict
		// HTTPS-only Referer/Origin checks to defend against, so mark
		// requests as plaintext HTTP *before* they reach the CSRF
		// middleware to keep them from being rejected.
		inner := adminHandler
		adminHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inner.ServeHTTP(w, csrf.PlaintextHTTPRequest(r))
		})
	}
	adminHandler = mid.Use(adminHandler.ServeHTTP, mid.CSRFExceptions, mid.GetContext, mid.ApplySecurityHeaders)

	// Setup GZIP compression
	gzipWrapper, _ := gziphandler.NewGzipLevelHandler(gzip.BestCompression)
	adminHandler = gzipWrapper(adminHandler)

	// Respect X-Forwarded-For and X-Real-IP headers in case we're behind a
	// reverse proxy.
	adminHandler = handlers.ProxyHeaders(adminHandler)

	// Setup logging
	adminHandler = handlers.CombinedLoggingHandler(log.Writer(), adminHandler)
	as.server.Handler = adminHandler
}

type templateParams struct {
	Title         string
	Flashes       []interface{}
	User          models.User
	Token         string
	Version       string
	ModifySystem  bool
	ModifyObjects bool
	// CampaignID is set only for standalone pages scoped to a single
	// campaign (e.g. the printable report), so their JS knows which
	// campaign to load without parsing the URL.
	CampaignID string
}

// newTemplateParams returns the default template parameters for a user and
// the CSRF token.
func newTemplateParams(r *http.Request) templateParams {
	user := ctx.Get(r, "user").(models.User)
	session := ctx.Get(r, "session").(*sessions.Session)
	modifySystem, _ := user.HasPermission(models.PermissionModifySystem)
	modifyObjects, _ := user.HasPermission(models.PermissionModifyObjects)
	return templateParams{
		Token:         csrf.Token(r),
		User:          user,
		ModifySystem:  modifySystem,
		ModifyObjects: modifyObjects,
		Version:       config.Version,
		Flashes:       session.Flashes(),
	}
}

// Healthz handles liveness probes. It only confirms the HTTP server itself
// is responding - no external dependencies are checked.
func (as *AdminServer) Healthz(w http.ResponseWriter, r *http.Request) {
	api.JSONResponse(w, map[string]string{"status": "ok"}, http.StatusOK)
}

// Readyz handles readiness probes, verifying the database is reachable
// before reporting the instance ready to serve traffic.
func (as *AdminServer) Readyz(w http.ResponseWriter, r *http.Request) {
	if err := models.Ping(); err != nil {
		log.Error(err)
		api.JSONResponse(w, map[string]string{"status": "unavailable"}, http.StatusServiceUnavailable)
		return
	}
	api.JSONResponse(w, map[string]string{"status": "ok"}, http.StatusOK)
}

// Version returns the running Gophish version as JSON.
func (as *AdminServer) Version(w http.ResponseWriter, r *http.Request) {
	api.JSONResponse(w, map[string]string{"version": config.Version}, http.StatusOK)
}

// Base handles the default path and template execution
func (as *AdminServer) Base(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Dashboard"
	getTemplate(w, "dashboard", params)
}

// Campaigns handles the default path and template execution
func (as *AdminServer) Campaigns(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Campaigns"
	getTemplate(w, "campaigns", params)
}

// CampaignID handles the default path and template execution
func (as *AdminServer) CampaignID(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Campaign Results"
	getTemplate(w, "campaign_results", params)
}

// CampaignReport serves the standalone, printable HTML report for a single
// campaign. Unlike the other admin pages it is rendered without the shared
// nav/sidebar chrome so it prints cleanly to PDF; its JS fetches the
// aggregated data from GET /api/campaigns/:id/report.
func (as *AdminServer) CampaignReport(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Campaign Report"
	params.CampaignID = mux.Vars(r)["id"]
	getStandaloneTemplate(w, "campaign_report", params)
}

// Templates handles the default path and template execution
func (as *AdminServer) Templates(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Email Templates"
	getTemplate(w, "templates", params)
}

// Groups handles the default path and template execution
func (as *AdminServer) Groups(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Users & Groups"
	getTemplate(w, "groups", params)
}

// LandingPages handles the default path and template execution
func (as *AdminServer) LandingPages(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Landing Pages"
	getTemplate(w, "landing_pages", params)
}

// ContentPacks handles the default path and template execution
func (as *AdminServer) ContentPacks(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Content Packs"
	getTemplate(w, "content_packs", params)
}

// SendingProfiles handles the default path and template execution
func (as *AdminServer) SendingProfiles(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Sending Profiles"
	getTemplate(w, "sending_profiles", params)
}

// Settings handles the changing of settings
func (as *AdminServer) Settings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		params := newTemplateParams(r)
		params.Title = "Settings"
		session := ctx.Get(r, "session").(*sessions.Session)
		if err := session.Save(r, w); err != nil {
			log.Error(err)
		}
		getTemplate(w, "settings", params)
	case "POST":
		u := ctx.Get(r, "user").(models.User)
		currentPw := r.FormValue("current_password")
		newPassword := r.FormValue("new_password")
		confirmPassword := r.FormValue("confirm_new_password")
		// Check the current password
		err := auth.ValidatePassword(currentPw, u.Hash)
		msg := models.Response{Success: true, Message: "Settings Updated Successfully"}
		if err != nil {
			msg.Message = err.Error()
			msg.Success = false
			api.JSONResponse(w, msg, http.StatusBadRequest)
			return
		}
		newHash, err := auth.ValidatePasswordChange(u.Hash, newPassword, confirmPassword)
		if err != nil {
			msg.Message = err.Error()
			msg.Success = false
			api.JSONResponse(w, msg, http.StatusBadRequest)
			return
		}
		u.Hash = string(newHash)
		if err = models.PutUser(&u); err != nil {
			msg.Message = err.Error()
			msg.Success = false
			api.JSONResponse(w, msg, http.StatusInternalServerError)
			return
		}
		audit.Record(audit.Event{
			Event:    audit.EventPasswordChanged,
			Outcome:  audit.OutcomeSuccess,
			Actor:    &audit.Actor{ID: u.Id, Username: u.Username},
			SourceIP: audit.SourceIP(r),
		})
		api.JSONResponse(w, msg, http.StatusOK)
	}
}

// UserManagement is an admin-only handler that allows for the registration
// and management of user accounts within Gophish.
func (as *AdminServer) UserManagement(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "User Management"
	getTemplate(w, "users", params)
}

func (as *AdminServer) nextOrIndex(w http.ResponseWriter, r *http.Request) {
	next := "/"
	url, err := url.Parse(r.FormValue("next"))
	if err == nil {
		path := url.EscapedPath()
		if path != "" {
			next = "/" + strings.TrimLeft(path, "/")
		}
	}
	http.Redirect(w, r, next, http.StatusFound)
}

func (as *AdminServer) handleInvalidLogin(w http.ResponseWriter, r *http.Request, message string) {
	session := ctx.Get(r, "session").(*sessions.Session)
	Flash(w, r, "danger", message)
	params := struct {
		User            models.User
		Title           string
		Flashes         []interface{}
		Token           string
		OIDCEnabled     bool
		OIDCButtonLabel string
		Next            string
	}{Title: "Login", Token: csrf.Token(r), OIDCEnabled: as.oidcEnabled(), OIDCButtonLabel: as.oidcButtonLabel(), Next: sanitizeNext(r.FormValue("next"))}
	params.Flashes = session.Flashes()
	if err := session.Save(r, w); err != nil {
		log.Error(err)
	}
	templates := template.New("template")
	_, err := templates.ParseFiles("templates/login.html", "templates/flashes.html")
	if err != nil {
		log.Error(err)
	}
	// w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	if err := template.Must(templates, err).ExecuteTemplate(w, "base", params); err != nil {
		log.Error(err)
	}
}

// Webhooks is an admin-only handler that handles webhooks
func (as *AdminServer) Webhooks(w http.ResponseWriter, r *http.Request) {
	params := newTemplateParams(r)
	params.Title = "Webhooks"
	getTemplate(w, "webhooks", params)
}

// auditActor builds an audit actor from the authenticated user in the request
// context, or nil when there is none.
func auditActor(r *http.Request) *audit.Actor {
	u, ok := ctx.Get(r, "user").(models.User)
	if !ok {
		return nil
	}
	return &audit.Actor{ID: u.Id, Username: u.Username}
}

// Impersonate allows an admin to login to a user account without needing the password
func (as *AdminServer) Impersonate(w http.ResponseWriter, r *http.Request) {

	if r.Method == "POST" {
		username := r.FormValue("username")
		u, err := models.GetUserByUsername(username)
		if err != nil {
			log.Error(err)
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		session := ctx.Get(r, "session").(*sessions.Session)
		session.Values["id"] = u.Id
		if err := session.Save(r, w); err != nil {
			log.Error(err)
		}
		audit.Record(audit.Event{
			Event:    audit.EventImpersonate,
			Outcome:  audit.OutcomeSuccess,
			Actor:    auditActor(r),
			Target:   &audit.Target{Type: "user", ID: u.Id, Name: u.Username},
			SourceIP: audit.SourceIP(r),
		})
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

// Login handles the authentication flow for a user. If credentials are valid,
// a session is created
func (as *AdminServer) Login(w http.ResponseWriter, r *http.Request) {
	params := struct {
		User            models.User
		Title           string
		Flashes         []interface{}
		Token           string
		OIDCEnabled     bool
		OIDCButtonLabel string
		Next            string
	}{Title: "Login", Token: csrf.Token(r), OIDCEnabled: as.oidcEnabled(), OIDCButtonLabel: as.oidcButtonLabel(), Next: sanitizeNext(r.FormValue("next"))}
	session := ctx.Get(r, "session").(*sessions.Session)
	switch r.Method {
	case "GET":
		params.Flashes = session.Flashes()
		if err := session.Save(r, w); err != nil {
			log.Error(err)
		}
		templates := template.New("template")
		_, err := templates.ParseFiles("templates/login.html", "templates/flashes.html")
		if err != nil {
			log.Error(err)
		}
		if err := template.Must(templates, err).ExecuteTemplate(w, "base", params); err != nil {
			log.Error(err)
		}
	case "POST":
		username, password := r.FormValue("username"), r.FormValue("password")
		u, method, failReason, ok := as.authenticateLogin(username, password)
		if !ok {
			actor := &audit.Actor{Username: username}
			if u.Id != 0 {
				actor.ID = u.Id
				actor.Username = u.Username
			}
			audit.Record(audit.Event{
				Event:    audit.EventLoginFailure,
				Outcome:  audit.OutcomeFailure,
				Reason:   failReason,
				Actor:    actor,
				SourceIP: audit.SourceIP(r),
			})
			message := "Invalid Username/Password"
			if failReason == audit.ReasonAccountLocked {
				message = "Account Locked"
			}
			as.handleInvalidLogin(w, r, message)
			return
		}
		u.LastLogin = time.Now().UTC()
		if err := models.PutUser(&u); err != nil {
			log.Error(err)
		}
		// If we've logged in, save the session and redirect to the dashboard
		session.Values["id"] = u.Id
		if err := session.Save(r, w); err != nil {
			log.Error(err)
		}
		successEvent := audit.Event{
			Event:    audit.EventLoginSuccess,
			Outcome:  audit.OutcomeSuccess,
			Actor:    &audit.Actor{ID: u.Id, Username: u.Username},
			SourceIP: audit.SourceIP(r),
		}
		if method == loginMethodLDAP {
			successEvent.Details = map[string]any{"method": loginMethodLDAP}
		}
		audit.Record(successEvent)
		as.nextOrIndex(w, r)
	}
}

const (
	loginMethodLocal = "local"
	loginMethodLDAP  = "ldap"
)

// authenticateLogin resolves a login attempt. It tries the local password
// first (so a local admin is always a break-glass path even when LDAP is up),
// then falls back to LDAP when enabled. Because provisioning is
// match-existing-only, an LDAP-authenticated user must already have a local
// account. On failure it returns the audit reason to record; on success it
// returns the resolved user and the method used.
func (as *AdminServer) authenticateLogin(username, password string) (user models.User, method, failReason string, ok bool) {
	u, localErr := models.GetUserByUsername(username)

	// 1. Local password first (break-glass).
	var localPwErr error
	if localErr == nil {
		localPwErr = auth.ValidatePassword(password, u.Hash)
		if localPwErr == nil {
			if u.AccountLocked {
				return u, loginMethodLocal, audit.ReasonAccountLocked, false
			}
			return u, loginMethodLocal, "", true
		}
	}

	// 2. LDAP, when enabled.
	if as.ldap != nil && as.ldap.Enabled() {
		canonical, err := as.ldap.Authenticate(username, password)
		if err != nil {
			if errors.Is(err, ldap.ErrInvalidCredentials) {
				return models.User{}, loginMethodLDAP, audit.ReasonLDAPInvalidCredentials, false
			}
			// Operational problem (server down, misconfig): log it. The local
			// break-glass path above is unaffected, so this never locks out a
			// local admin.
			log.Error(err)
			return models.User{}, loginMethodLDAP, audit.ReasonLDAPError, false
		}
		// Match-existing-only: the local account must already exist.
		lu, err := models.GetUserByUsername(canonical)
		if err != nil {
			return models.User{}, loginMethodLDAP, audit.ReasonNoLocalAccount, false
		}
		if lu.AccountLocked {
			return lu, loginMethodLDAP, audit.ReasonAccountLocked, false
		}
		return lu, loginMethodLDAP, "", true
	}

	// 3. No local success and LDAP is off.
	if localErr != nil {
		log.Error(localErr)
		return models.User{}, loginMethodLocal, audit.ReasonUnknownUser, false
	}
	log.Error(localPwErr)
	return u, loginMethodLocal, audit.ReasonInvalidPassword, false
}

// Logout destroys the current user session
func (as *AdminServer) Logout(w http.ResponseWriter, r *http.Request) {
	session := ctx.Get(r, "session").(*sessions.Session)
	delete(session.Values, "id")
	Flash(w, r, "success", "You have successfully logged out")
	if err := session.Save(r, w); err != nil {
		log.Error(err)
	}
	audit.Record(audit.Event{
		Event:    audit.EventLogout,
		Outcome:  audit.OutcomeSuccess,
		Actor:    auditActor(r),
		SourceIP: audit.SourceIP(r),
	})
	http.Redirect(w, r, "/login", http.StatusFound)
}

// ResetPassword handles the password reset flow when a password change is
// required either by the Gophish system or an administrator.
//
// This handler is meant to be used when a user is required to reset their
// password, not just when they want to.
//
// This is an important distinction since in this handler we don't require
// the user to re-enter their current password, as opposed to the flow
// through the settings handler.
//
// To that end, if the user doesn't require a password change, we will
// redirect them to the settings page.
func (as *AdminServer) ResetPassword(w http.ResponseWriter, r *http.Request) {
	u := ctx.Get(r, "user").(models.User)
	session := ctx.Get(r, "session").(*sessions.Session)
	if !u.PasswordChangeRequired {
		Flash(w, r, "info", "Please reset your password through the settings page")
		if err := session.Save(r, w); err != nil {
			log.Error(err)
		}
		http.Redirect(w, r, "/settings", http.StatusTemporaryRedirect)
		return
	}
	params := newTemplateParams(r)
	params.Title = "Reset Password"
	switch r.Method {
	case http.MethodGet:
		params.Flashes = session.Flashes()
		if err := session.Save(r, w); err != nil {
			log.Error(err)
		}
		getTemplate(w, "reset_password", params)
		return
	case http.MethodPost:
		newPassword := r.FormValue("password")
		confirmPassword := r.FormValue("confirm_password")
		newHash, err := auth.ValidatePasswordChange(u.Hash, newPassword, confirmPassword)
		if err != nil {
			Flash(w, r, "danger", err.Error())
			params.Flashes = session.Flashes()
			if err := session.Save(r, w); err != nil {
				log.Error(err)
			}
			w.WriteHeader(http.StatusBadRequest)
			getTemplate(w, "reset_password", params)
			return
		}
		u.PasswordChangeRequired = false
		u.Hash = newHash
		if err = models.PutUser(&u); err != nil {
			Flash(w, r, "danger", err.Error())
			params.Flashes = session.Flashes()
			if err := session.Save(r, w); err != nil {
				log.Error(err)
			}
			w.WriteHeader(http.StatusInternalServerError)
			getTemplate(w, "reset_password", params)
			return
		}
		audit.Record(audit.Event{
			Event:    audit.EventPasswordChanged,
			Outcome:  audit.OutcomeSuccess,
			Reason:   audit.ReasonForcedReset,
			Actor:    &audit.Actor{ID: u.Id, Username: u.Username},
			SourceIP: audit.SourceIP(r),
		})
		Flash(w, r, "success", "Your password has been changed successfully")
		if err := session.Save(r, w); err != nil {
			log.Error(err)
		}
		as.nextOrIndex(w, r)
	}
}

// getTemplate parses and renders the named admin template within the base
// layout, using params as the template data.
func getTemplate(w http.ResponseWriter, tmpl string, params interface{}) {
	// Every admin page is per-user data behind auth; don't let browsers
	// cache or bfcache-restore it (ref gophish/gophish#2022 - stale data
	// shown after switching accounts in the same browser).
	w.Header().Set("Cache-Control", "no-store")
	templates := template.New("template")
	_, err := templates.ParseFiles("templates/base.html", "templates/nav.html", "templates/"+tmpl+".html", "templates/flashes.html")
	if err != nil {
		log.Error(err)
	}
	if err := template.Must(templates, err).ExecuteTemplate(w, "base", params); err != nil {
		log.Error(err)
	}
}

// getStandaloneTemplate renders a self-contained page that supplies its own
// full HTML document rather than filling the shared base/nav layout. It is
// used for the printable campaign report, which must not carry the admin
// chrome into the printout.
func getStandaloneTemplate(w http.ResponseWriter, tmpl string, params interface{}) {
	// Same no-cache rationale as getTemplate: per-user data behind auth.
	w.Header().Set("Cache-Control", "no-store")
	templates := template.New("template")
	_, err := templates.ParseFiles("templates/" + tmpl + ".html")
	if err != nil {
		log.Error(err)
	}
	if err := template.Must(templates, err).ExecuteTemplate(w, tmpl+".html", params); err != nil {
		log.Error(err)
	}
}

// Flash handles the rendering flash messages
func Flash(w http.ResponseWriter, r *http.Request, t string, m string) {
	session := ctx.Get(r, "session").(*sessions.Session)
	session.AddFlash(models.Flash{
		Type:    t,
		Message: m,
	})
}
