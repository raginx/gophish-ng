package ldap

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	goldap "github.com/go-ldap/ldap/v3"
)

const defaultTimeout = 10 * time.Second

// ErrInvalidCredentials is returned by Authenticate when the username/password
// is rejected by the directory, or when the user cannot be uniquely resolved.
var ErrInvalidCredentials = errors.New("ldap: invalid credentials")

// Config controls LDAP/AD authentication
type Config struct {
	Enabled bool `json:"enabled"`
	// ServerURL is ldaps://host:636 (implicit TLS) or ldap://host:389.
	ServerURL string `json:"server_url"`
	// StartTLS upgrades an ldap:// connection to TLS before binding
	StartTLS bool `json:"start_tls"`
	// AllowInsecure permits plaintext ldap:// without StartTLS. Off by default
	// because it sends the password in cleartext.
	AllowInsecure bool `json:"allow_insecure"`
	// SkipTLSVerify disables TLS certificate verification (e.g. self-signed).
	SkipTLSVerify bool `json:"skip_tls_verify"`
	// BindDN / BindPassword are the service account used to search for the user.
	BindDN       string `json:"bind_dn"`
	BindPassword string `json:"bind_password"`
	// BaseDN is the search base for the user lookup.
	BaseDN string `json:"base_dn"`
	// UserFilter is an LDAP filter template containing a single %s placeholder
	// for the (escaped) submitted username, e.g. "(sAMAccountName=%s)" or
	// "(&(objectClass=person)(uid=%s))".
	UserFilter string `json:"user_filter"`
	// UsernameAttribute, when set, is read from the matched entry and used as
	// the canonical Gophish username to match a local account against. When
	// empty, the submitted username is used as-is.
	UsernameAttribute string `json:"username_attribute"`
	// Timeout is the dial/operation timeout in seconds (default 10).
	Timeout int `json:"timeout"`
}

// Authenticator authenticates users against a directory using search-then-bind
type Authenticator struct {
	cfg      Config
	startTLS bool
	skipTLS  bool
	timeout  time.Duration
	host     string
}

// NewAuthenticator validates the config and returns an Authenticator. When the
// config is nil or disabled it returns a disabled Authenticator
func NewAuthenticator(c *Config) (*Authenticator, error) {
	if c == nil || !c.Enabled {
		return &Authenticator{}, nil
	}
	required := []struct{ name, val string }{
		{"server_url", c.ServerURL},
		{"bind_dn", c.BindDN},
		{"base_dn", c.BaseDN},
		{"user_filter", c.UserFilter},
	}
	for _, f := range required {
		if strings.TrimSpace(f.val) == "" {
			return nil, fmt.Errorf("ldap: %s is required when enabled", f.name)
		}
	}
	if !strings.Contains(c.UserFilter, "%s") {
		return nil, errors.New("ldap: user_filter must contain a %s placeholder for the username")
	}
	u, err := url.Parse(c.ServerURL)
	if err != nil {
		return nil, fmt.Errorf("ldap: invalid server_url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "ldap" && scheme != "ldaps" {
		return nil, fmt.Errorf("ldap: server_url scheme must be ldap:// or ldaps://, got %q", u.Scheme)
	}
	if scheme == "ldap" && !c.StartTLS && !c.AllowInsecure {
		return nil, errors.New("ldap: plaintext ldap:// without start_tls would send the password in cleartext; use ldaps://, set start_tls, or explicitly set allow_insecure")
	}
	timeout := defaultTimeout
	if c.Timeout > 0 {
		timeout = time.Duration(c.Timeout) * time.Second
	}
	return &Authenticator{
		cfg:      *c,
		startTLS: c.StartTLS,
		skipTLS:  c.SkipTLSVerify,
		timeout:  timeout,
		host:     u.Hostname(),
	}, nil
}

// Enabled reports whether LDAP authentication is active.
func (a *Authenticator) Enabled() bool { return a.cfg.Enabled }

// Authenticate verifies the credentials against the directory and returns the
// canonical username to match a local Gophish account against. It returns
// ErrInvalidCredentials for bad/ambiguous credentials, or a wrapped
// operational error when the directory can't be reached or is misconfigured.
func (a *Authenticator) Authenticate(username, password string) (string, error) {
	// Reject empty credentials BEFORE contacting the server
	if username == "" || password == "" {
		return "", ErrInvalidCredentials
	}

	conn, err := a.dial()
	if err != nil {
		return "", fmt.Errorf("ldap: connect: %w", err)
	}
	defer func() { _ = conn.Close() }()

	// Bind as the service account to perform the search.
	if err := conn.Bind(a.cfg.BindDN, a.cfg.BindPassword); err != nil {
		return "", fmt.Errorf("ldap: service account bind failed: %w", err)
	}

	// Search for the user. The username is escaped to prevent LDAP filter
	// injection. SizeLimit 2 lets us detect a non-unique match.
	attrs := []string{"dn"}
	if a.cfg.UsernameAttribute != "" {
		attrs = append(attrs, a.cfg.UsernameAttribute)
	}
	filter := userSearchFilter(a.cfg.UserFilter, username)
	req := goldap.NewSearchRequest(
		a.cfg.BaseDN, goldap.ScopeWholeSubtree, goldap.NeverDerefAliases,
		2, int(a.timeout.Seconds()), false, filter, attrs, nil,
	)
	res, err := conn.Search(req)
	if err != nil {
		// More than one match trips the size limit; treat as ambiguous (and
		// therefore a failed authentication) rather than an operational error.
		if goldap.IsErrorWithCode(err, goldap.LDAPResultSizeLimitExceeded) {
			return "", ErrInvalidCredentials
		}
		return "", fmt.Errorf("ldap: search failed: %w", err)
	}
	if len(res.Entries) != 1 {
		return "", ErrInvalidCredentials
	}
	entry := res.Entries[0]

	// Bind as the located user with the submitted password.
	if err := conn.Bind(entry.DN, password); err != nil {
		if goldap.IsErrorWithCode(err, goldap.LDAPResultInvalidCredentials) {
			return "", ErrInvalidCredentials
		}
		return "", fmt.Errorf("ldap: user bind failed: %w", err)
	}

	canonical := username
	if a.cfg.UsernameAttribute != "" {
		if v := entry.GetAttributeValue(a.cfg.UsernameAttribute); v != "" {
			canonical = v
		}
	}
	return canonical, nil
}

// userSearchFilter builds the LDAP search filter, escaping the username so it
// cannot inject additional filter syntax (LDAP injection).
func userSearchFilter(template, username string) string {
	return fmt.Sprintf(template, goldap.EscapeFilter(username))
}

func (a *Authenticator) dial() (*goldap.Conn, error) {
	tlsCfg := &tls.Config{
		InsecureSkipVerify: a.skipTLS, //nolint:gosec // opt-in via skip_tls_verify
		ServerName:         a.host,
	}
	conn, err := goldap.DialURL(
		a.cfg.ServerURL,
		goldap.DialWithDialer(&net.Dialer{Timeout: a.timeout}),
		goldap.DialWithTLSConfig(tlsCfg),
	)
	if err != nil {
		return nil, err
	}
	conn.SetTimeout(a.timeout)
	if a.startTLS {
		if err := conn.StartTLS(tlsCfg); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return conn, nil
}
