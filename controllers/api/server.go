package api

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/raginx/gophish-ng/audit"
	ctx "github.com/raginx/gophish-ng/context"
	mid "github.com/raginx/gophish-ng/middleware"
	"github.com/raginx/gophish-ng/middleware/ratelimit"
	"github.com/raginx/gophish-ng/models"
	"github.com/raginx/gophish-ng/worker"
)

// auditActor builds an audit actor from the API-authenticated user in the
// request context
func auditActor(r *http.Request) *audit.Actor {
	u, ok := ctx.Get(r, "user").(models.User)
	if !ok {
		return nil
	}
	return &audit.Actor{ID: u.Id, Username: u.Username}
}

// ServerOption is an option to apply to the API server.
type ServerOption func(*Server)

// Server represents the routes and functionality of the Gophish API.
// It's not a server in the traditional sense, in that it isn't started and
// stopped. Rather, it's meant to be used as an http.Handler in the
// AdminServer.
type Server struct {
	handler http.Handler
	worker  worker.Worker
	limiter *ratelimit.PostLimiter
}

// NewServer returns a new instance of the API handler with the provided
// options applied.
func NewServer(options ...ServerOption) *Server {
	defaultWorker, _ := worker.New()
	defaultLimiter := ratelimit.NewPostLimiter()
	as := &Server{
		worker:  defaultWorker,
		limiter: defaultLimiter,
	}
	for _, opt := range options {
		opt(as)
	}
	as.registerRoutes()
	return as
}

// WithWorker is an option that sets the background worker.
func WithWorker(w worker.Worker) ServerOption {
	return func(as *Server) {
		as.worker = w
	}
}

func WithLimiter(limiter *ratelimit.PostLimiter) ServerOption {
	return func(as *Server) {
		as.limiter = limiter
	}
}

func (as *Server) registerRoutes() {
	root := mux.NewRouter()
	root = root.StrictSlash(true)
	router := root.PathPrefix("/api/").Subrouter()
	router.Use(mid.RequireAPIKey)
	router.Use(mid.EnforceViewOnly)
	router.HandleFunc("/imap/", as.IMAPServer)
	router.HandleFunc("/imap/validate", as.IMAPServerValidate)
	router.HandleFunc("/reset", as.Reset)
	router.HandleFunc("/campaigns/", as.Campaigns)
	router.HandleFunc("/campaigns/summary", as.CampaignsSummary)
	router.HandleFunc("/campaigns/{id:[0-9]+}", as.Campaign)
	router.HandleFunc("/campaigns/{id:[0-9]+}/results", as.CampaignResults)
	router.HandleFunc("/campaigns/{id:[0-9]+}/results/{rid}/report", as.CampaignResultReport)
	router.HandleFunc("/campaigns/{id:[0-9]+}/results/{rid}/resend", as.CampaignResultResend)
	router.HandleFunc("/campaigns/{id:[0-9]+}/resend", as.CampaignResendFailed)
	router.HandleFunc("/campaigns/{id:[0-9]+}/summary", as.CampaignSummary)
	router.HandleFunc("/campaigns/{id:[0-9]+}/report", as.CampaignReport)
	router.HandleFunc("/campaigns/{id:[0-9]+}/phishscale", as.CampaignPhishScale)
	router.HandleFunc("/campaigns/{id:[0-9]+}/complete", as.CampaignComplete)
	router.HandleFunc("/campaigns/{id:[0-9]+}/scrub", as.CampaignScrub)
	router.HandleFunc("/groups/", as.Groups)
	router.HandleFunc("/groups/summary", as.GroupsSummary)
	router.HandleFunc("/groups/{id:[0-9]+}", as.Group)
	router.HandleFunc("/groups/{id:[0-9]+}/summary", as.GroupSummary)
	// LDAP connections hold a service-account credential, so managing them
	// is gated like system configuration. The per-group sync mappings below
	// are ordinary team objects (auditors are already read-only via
	// EnforceViewOnly).
	router.HandleFunc("/ldap/connections/", mid.Use(as.LDAPConnections, mid.RequirePermission(models.PermissionModifySystem)))
	// Object-tier, non-sensitive connection picker for the Groups UI
	// (id/name/base_dn only). Connection administration stays modify_system.
	router.HandleFunc("/ldap/connections/summary", mid.Use(as.LDAPConnectionsSummary, mid.RequirePermission(models.PermissionModifyObjects)))
	router.HandleFunc("/ldap/connections/{id:[0-9]+}", mid.Use(as.LDAPConnection, mid.RequirePermission(models.PermissionModifySystem)))
	router.HandleFunc("/ldap/connections/{id:[0-9]+}/test", mid.Use(as.LDAPConnectionTest, mid.RequirePermission(models.PermissionModifySystem)))
	// Active Directory group discovery for selecting the directory group an
	// LDAP-managed Gophish group synchronizes from. Object-tier
	// (modify_objects): it consumes only the stored, team-scoped connection
	// and returns group name/DN/stable id - never members. Connection
	// administration above stays modify_system.
	router.HandleFunc("/ldap/connections/{id:[0-9]+}/groups", mid.Use(as.LDAPConnectionGroups, mid.RequirePermission(models.PermissionModifyObjects)))
	router.HandleFunc("/ldap/syncs/", as.LDAPGroupSyncs)
	router.HandleFunc("/ldap/syncs/{id:[0-9]+}", as.LDAPGroupSync)
	// Running a sync mutates group membership, so it is gated explicitly
	// rather than relying on EnforceViewOnly (which only blocks non-GET).
	router.HandleFunc("/ldap/syncs/{id:[0-9]+}/sync", mid.Use(as.LDAPGroupSyncRun, mid.RequirePermission(models.PermissionModifyObjects)))
	router.HandleFunc("/templates/", as.Templates)
	router.HandleFunc("/templates/{id:[0-9]+}", as.Template)
	router.HandleFunc("/pages/", as.Pages)
	router.HandleFunc("/pages/{id:[0-9]+}", as.Page)
	router.HandleFunc("/content-packs/export", as.ContentPackExport)
	router.HandleFunc("/content-packs/import", as.ContentPackImport)
	router.HandleFunc("/smtp/", as.SendingProfiles)
	router.HandleFunc("/smtp/{id:[0-9]+}", as.SendingProfile)
	router.HandleFunc("/tags/", as.Tags)
	router.HandleFunc("/tags/{id:[0-9]+}", as.Tag)
	router.HandleFunc("/teams/", mid.Use(as.Teams, mid.RequirePermission(models.PermissionModifySystem)))
	router.HandleFunc("/users/", mid.Use(as.Users, mid.RequirePermission(models.PermissionModifySystem)))
	router.HandleFunc("/users/{id:[0-9]+}", mid.Use(as.User))
	router.HandleFunc("/util/send_test_email", as.SendTestEmail)
	router.HandleFunc("/import/group", as.ImportGroup)
	router.HandleFunc("/import/email", as.ImportEmail)
	router.HandleFunc("/import/site", as.ImportSite)
	router.HandleFunc("/webhooks/", mid.Use(as.Webhooks, mid.RequirePermission(models.PermissionModifySystem)))
	router.HandleFunc("/webhooks/{id:[0-9]+}/validate", mid.Use(as.ValidateWebhook, mid.RequirePermission(models.PermissionModifySystem)))
	router.HandleFunc("/webhooks/{id:[0-9]+}", mid.Use(as.Webhook, mid.RequirePermission(models.PermissionModifySystem)))
	as.handler = router
}

func (as *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	as.handler.ServeHTTP(w, r)
}
