// Package ldap authenticates Gophish admin-panel users against an LDAP/Active
// Directory server using search-then-bind.
//
// A service account binds and searches for the user by a configurable filter,
// then the server re-binds as the located user with the submitted password to
// verify it. On success the (canonical) username is returned so the caller can
// match it to an existing local Gophish account; this package never creates or
// modifies accounts.
//
// Authentication is disabled by default and configured via Config. The local
// password login remains available as a break-glass path and is unaffected.
package ldap
