# OpenID Connect (OIDC) Login

Gophish can authenticate admin-panel logins against an OpenID Connect provider
(Entra ID / Azure AD, Keycloak, Google, Okta, …) using the Authorization Code
flow with PKCE. This is **disabled by default** and does not affect the local
password login, which always remains available as a break-glass path.

## How it works

1. The login page shows a **Login with SSO** button next to the normal form.
2. Clicking it redirects the browser to your provider, where the user signs in.
3. The provider redirects back to Gophish, which verifies the ID token
   (signature, issuer, audience, expiry and a login nonce) and reads the stable
   identity (`iss` + `sub`) plus a username claim.
4. On the **first** successful login, Gophish links that identity to an
   **existing** local account matched by the username claim, and stores
   `(issuer, subject)`. On later logins it matches directly by `(issuer,
   subject)`, so the login keeps working even if the username or email changes
   at the provider.

Gophish **does not create or modify accounts** beyond storing the identity link:
the matching account (role and team set by an administrator) must already
exist. Account locking is honored - locking a user locally blocks their SSO
login too.

## Enabling

Add an `oidc` block to `config.json`:

```json
"oidc": {
    "enabled": true,
    "issuer_url": "https://login.microsoftonline.com/<tenant-id>/v2.0",
    "client_id": "<application-id>",
    "client_secret": "<client-secret>",
    "redirect_url": "https://admin.example.com/auth/oidc/callback",
    "scopes": ["openid", "profile"],
    "username_claim": "preferred_username",
    "button_label": "Login with SSO"
}
```

Register the `redirect_url` as an allowed redirect URI in your provider, then
restart Gophish.

| Field | Description |
|---|---|
| `enabled` | Turns OIDC login on. |
| `issuer_url` | The provider issuer. Gophish discovers endpoints and keys from `<issuer_url>/.well-known/openid-configuration`. |
| `client_id` / `client_secret` | The confidential client registered with the provider. |
| `redirect_url` | Absolute callback URL, ending in `/auth/oidc/callback`. Must be **https** (plain http is only allowed for a loopback address during development). |
| `scopes` | Scopes requested. Defaults to `["openid", "profile"]`; `openid` is always included. |
| `username_claim` | ID token claim used to link to a local account on first login. Defaults to `preferred_username`. |
| `button_label` | Optional text for the SSO button. Defaults to `Login with SSO`. |

### Docker / environment variables

When running the [Docker image](../getting-started/installation.md#installing-gophish-ng-using-docker),
you can configure OIDC through environment variables instead of mounting a
`config.json`. Each variable sets the matching field above; unset variables keep
the image default.

| Environment Variable | Field |
|---|---|
| `OIDC_ENABLED` | `enabled` (`true` / `false`) |
| `OIDC_ISSUER_URL` | `issuer_url` |
| `OIDC_CLIENT_ID` | `client_id` |
| `OIDC_CLIENT_SECRET` | `client_secret` |
| `OIDC_REDIRECT_URL` | `redirect_url` |
| `OIDC_SCOPES` | `scopes`, comma-separated (e.g. `openid,profile,email`) |
| `OIDC_USERNAME_CLAIM` | `username_claim` |
| `OIDC_BUTTON_LABEL` | `button_label` |

```sh
docker run -d \
  -p 3333:3333 -p 8080:8080 \
  -e ADMIN_SERVER_LISTEN_URL=0.0.0.0:3333 \
  -e OIDC_ENABLED=true \
  -e OIDC_ISSUER_URL=https://login.microsoftonline.com/<tenant-id>/v2.0 \
  -e OIDC_CLIENT_ID=<application-id> \
  -e OIDC_CLIENT_SECRET=<client-secret> \
  -e OIDC_REDIRECT_URL=https://admin.example.com/auth/oidc/callback \
  ghcr.io/raginx/gophish-ng:latest
```

### Provider examples

| Provider | `issuer_url` | `username_claim` |
|---|---|---|
| Entra ID / Azure AD | `https://login.microsoftonline.com/<tenant-id>/v2.0` | `preferred_username` |
| Keycloak | `https://keycloak.example.com/realms/<realm>` | `preferred_username` |
| Google | `https://accounts.google.com` | `email` |
| Okta | `https://<org>.okta.com` | `preferred_username` |

## Security

- The callback must be **https**; Gophish refuses a non-loopback plaintext
  `redirect_url` so the authorization code is not exposed in cleartext.
- Each login carries a **state** (CSRF defence), a **nonce** (replay defence)
  and a **PKCE** challenge; the ID token signature, issuer, audience, expiry and
  nonce are all verified before a session is created.
- The `client_secret` sits in `config.json` like other secrets there (the
  database DSN, TLS keys, LDAP bind password) — protect the file's permissions
  accordingly.
- First-login linking binds to an **unlinked** account only. If the account
  matched by the username claim is already linked to a different OIDC identity,
  the login is refused rather than silently rebound.

## Setting up a user

1. Create the Gophish account with the desired role/team and a **username** that
   matches the provider's `username_claim` value for that person.
2. Have them sign in once via **Login with SSO** — this links their identity.
   The local password remains only for break-glass; day-to-day logins go through
   SSO.

## Resilience

Provider discovery happens on the first SSO login, not at startup, so a
temporarily unreachable provider does not stop Gophish from starting. The local
password login is unaffected by an SSO outage.

## Known limitations (v1)

- **No auto-provisioning (JIT):** an SSO user without a matching local account is
  rejected. Create accounts first.
- **No group→role mapping:** roles and teams are managed locally in Gophish.
- **Single provider** per instance.
- Changing a password via **Account Settings** only affects the *local*
  break-glass password, not the provider.
