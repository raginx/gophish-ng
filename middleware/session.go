package middleware

import (
	"encoding/gob"
	"net/http"

	"github.com/gorilla/securecookie"
	"github.com/gorilla/sessions"
	"github.com/raginx/gophish-ng/models"
)

// init registers the necessary models to be saved in the session later
func init() {
	gob.Register(&models.User{})
	gob.Register(&models.Flash{})
	Store.Options.HttpOnly = true
	// gorilla/sessions >= 1.4 defaults to SameSite=None, which browsers only
	// accept together with Secure. Without TLS
	// Chromium would drop the session cookie and login would silently fail.
	// Lax also keeps the OIDC callback working, since it is a top-level GET.
	Store.Options.SameSite = http.SameSiteLaxMode
	// This sets the maxAge to 5 days for all cookies
	Store.MaxAge(86400 * 5)
}

// Store contains the session information for the request
var Store = sessions.NewCookieStore(
	[]byte(securecookie.GenerateRandomKey(64)), //Signing key
	[]byte(securecookie.GenerateRandomKey(32)))
