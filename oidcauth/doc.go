// Package oidcauth authenticates Gophish admin-panel users against an OpenID
// Connect (OIDC) provider using the Authorization Code flow with PKCE.
//
// The caller initiates login by redirecting the browser to the provider's
// authorization endpoint (AuthCodeURL), then handles the provider's redirect
// back by exchanging the authorization code for tokens and verifying the ID
// token (Exchange). Verification covers the token signature (via the provider's
// JWKS), issuer, audience, expiry and the login nonce. On success the stable
// (issuer, subject) identity and a configurable username claim are returned so
// the caller can match or link an existing local Gophish account; this package
// never creates or modifies accounts.
//
// Provider discovery (the .well-known/openid-configuration lookup) is performed
// lazily on first use rather than at construction, so a temporarily unreachable
// provider does not block Gophish from starting and the local break-glass login
// stays available.
//
// Authentication is disabled by default and configured via Config.
package oidcauth
