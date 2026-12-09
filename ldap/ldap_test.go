package ldap

import (
	"errors"
	"strings"
	"testing"
)

// unreachableConfig points at an address nothing listens on, so any attempt to
// actually contact the directory fails with a connection error (never
// ErrInvalidCredentials). Tests use it to prove that a check happened *before*
// dialing.
func unreachableAuthenticator(t *testing.T) *Authenticator {
	t.Helper()
	a, err := NewAuthenticator(&Config{
		Enabled:    true,
		ServerURL:  "ldaps://127.0.0.1:1",
		BindDN:     "cn=svc,dc=example,dc=com",
		BaseDN:     "ou=people,dc=example,dc=com",
		UserFilter: "(uid=%s)",
	})
	if err != nil {
		t.Fatalf("NewAuthenticator: %v", err)
	}
	return a
}

// TestAuthenticateRejectsEmptyCredentials is the critical auth-bypass guard: an
// LDAP bind with an empty password is an "unauthenticated bind" that succeeds,
// so empty credentials must be rejected before the server is ever contacted.
// Because the server address is unreachable, reaching the dial would surface as
// a wrapped connection error rather than ErrInvalidCredentials.
func TestAuthenticateRejectsEmptyCredentials(t *testing.T) {
	a := unreachableAuthenticator(t)
	for _, tc := range []struct{ user, pass string }{
		{"admin", ""},
		{"", "secret"},
		{"", ""},
	} {
		_, err := a.Authenticate(tc.user, tc.pass)
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("Authenticate(%q,%q) = %v, want ErrInvalidCredentials (must short-circuit before dialing)", tc.user, tc.pass, err)
		}
	}
}

func TestUserSearchFilterEscapesInjection(t *testing.T) {
	// A raw "*)(uid=*" would turn "(uid=%s)" into two filter groups. Escaping
	// must keep it a single group.
	got := userSearchFilter("(uid=%s)", "*)(uid=*")
	if strings.Count(got, "(") != 1 || strings.Count(got, ")") != 1 {
		t.Fatalf("injection not neutralized: %q has %d '(' and %d ')', want 1 each", got, strings.Count(got, "("), strings.Count(got, ")"))
	}
	if strings.Contains(got, "*)") {
		t.Fatalf("unescaped injection sequence present: %q", got)
	}
}

func TestNewAuthenticatorValidation(t *testing.T) {
	// Disabled config: no error, Enabled() false.
	a, err := NewAuthenticator(&Config{Enabled: false})
	if err != nil || a.Enabled() {
		t.Fatalf("disabled config: err=%v enabled=%v, want nil/false", err, a.Enabled())
	}
	a, err = NewAuthenticator(nil)
	if err != nil || a.Enabled() {
		t.Fatalf("nil config: err=%v enabled=%v, want nil/false", err, a.Enabled())
	}

	base := func() *Config {
		return &Config{
			Enabled:    true,
			ServerURL:  "ldaps://dc.example.com:636",
			BindDN:     "cn=svc,dc=example,dc=com",
			BaseDN:     "ou=people,dc=example,dc=com",
			UserFilter: "(uid=%s)",
		}
	}

	// A fully-valid ldaps config.
	if a, err := NewAuthenticator(base()); err != nil || !a.Enabled() {
		t.Fatalf("valid config: err=%v enabled=%v, want nil/true", err, a.Enabled())
	}

	// Missing required fields.
	for _, mut := range []func(*Config){
		func(c *Config) { c.ServerURL = "" },
		func(c *Config) { c.BindDN = "" },
		func(c *Config) { c.BaseDN = "" },
		func(c *Config) { c.UserFilter = "" },
	} {
		c := base()
		mut(c)
		if _, err := NewAuthenticator(c); err == nil {
			t.Errorf("expected error for missing required field, config=%+v", c)
		}
	}

	// user_filter without a %s placeholder.
	c := base()
	c.UserFilter = "(uid=fixed)"
	if _, err := NewAuthenticator(c); err == nil {
		t.Error("expected error for user_filter without a percent-s placeholder")
	}

	// Invalid URL scheme.
	c = base()
	c.ServerURL = "https://dc.example.com"
	if _, err := NewAuthenticator(c); err == nil {
		t.Error("expected error for non-ldap scheme")
	}

	// Plaintext ldap:// without StartTLS or AllowInsecure must be refused.
	c = base()
	c.ServerURL = "ldap://dc.example.com:389"
	if _, err := NewAuthenticator(c); err == nil {
		t.Error("expected error for plaintext ldap:// without start_tls/allow_insecure")
	}
	// ... allowed with StartTLS.
	c = base()
	c.ServerURL = "ldap://dc.example.com:389"
	c.StartTLS = true
	if _, err := NewAuthenticator(c); err != nil {
		t.Errorf("ldap:// with start_tls should be allowed: %v", err)
	}
	// ... allowed with the explicit insecure opt-in.
	c = base()
	c.ServerURL = "ldap://dc.example.com:389"
	c.AllowInsecure = true
	if _, err := NewAuthenticator(c); err != nil {
		t.Errorf("ldap:// with allow_insecure should be allowed: %v", err)
	}
}
