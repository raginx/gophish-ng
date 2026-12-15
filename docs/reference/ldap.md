# LDAP / Active Directory Login

Gophish can authenticate admin-panel logins against an LDAP or Active Directory
server. A service account looks up the user, then the directory verifies the
password (**search-then-bind**). This is **disabled by default** and does not
affect the local password login, which always remains available as a
break-glass path.

## How it works

1. A user submits their username and password on the normal login page.
2. Gophish first checks the **local** password. If it matches, the user is
   logged in locally (break-glass) - this is why a local admin can always get
   in, even if the directory is down.
3. Otherwise, if LDAP is enabled, Gophish binds as the service account,
   searches for the user, and re-binds as that user with the submitted
   password.
4. On success the user is matched to an **existing local account** by username.

Gophish **does not create or modify accounts**: the matching Gophish account
(same username, or the value of `username_attribute`) must already exist, with
its role and team set by an administrator. Account locking is still honored -
locking a user locally blocks their LDAP login too.

## Enabling

Add an `ldap` block to `config.json`:

```json
"ldap": {
    "enabled": true,
    "server_url": "ldaps://dc.example.com:636",
    "bind_dn": "cn=gophish,ou=service,dc=example,dc=com",
    "bind_password": "<service-account-password>",
    "base_dn": "ou=users,dc=example,dc=com",
    "user_filter": "(sAMAccountName=%s)",
    "username_attribute": "sAMAccountName",
    "timeout": 10
}
```

Restart Gophish after changing the configuration.

| Field | Description |
|---|---|
| `enabled` | Turns LDAP login on. |
| `server_url` | `ldaps://host:636` (implicit TLS, recommended) or `ldap://host:389`. |
| `start_tls` | Upgrade an `ldap://` connection to TLS before binding. |
| `allow_insecure` | Permit plaintext `ldap://` **without** TLS. Off by default; Gophish refuses to start a plaintext connection otherwise, because the password would travel in cleartext. |
| `skip_tls_verify` | Disable TLS certificate verification (e.g. self-signed). Insecure - avoid in production. |
| `bind_dn` / `bind_password` | Service account used to search for the user. |
| `base_dn` | Search base for the user lookup. |
| `user_filter` | LDAP filter with a single `%s` placeholder for the (escaped) username, e.g. `(sAMAccountName=%s)` or `(&(objectClass=person)(uid=%s))`. |
| `username_attribute` | Optional. Attribute read from the matched entry and used as the canonical Gophish username to match against. Empty = use the submitted username. |
| `timeout` | Dial/operation timeout in seconds (default 10). |

### Docker / environment variables

When running the [Docker image](../getting-started/installation.md#installing-gophish-ng-using-docker),
you can configure LDAP through environment variables instead of mounting a
`config.json`. Each variable sets the matching field above; unset variables keep
the image default.

| Environment Variable | Field |
|---|---|
| `LDAP_ENABLED` | `enabled` (`true` / `false`) |
| `LDAP_SERVER_URL` | `server_url` |
| `LDAP_START_TLS` | `start_tls` (`true` / `false`) |
| `LDAP_ALLOW_INSECURE` | `allow_insecure` (`true` / `false`) |
| `LDAP_SKIP_TLS_VERIFY` | `skip_tls_verify` (`true` / `false`) |
| `LDAP_BIND_DN` | `bind_dn` |
| `LDAP_BIND_PASSWORD` | `bind_password` |
| `LDAP_BASE_DN` | `base_dn` |
| `LDAP_USER_FILTER` | `user_filter` |
| `LDAP_USERNAME_ATTRIBUTE` | `username_attribute` |
| `LDAP_TIMEOUT` | `timeout` (seconds) |

```sh
docker run -d \
  -p 3333:3333 -p 8080:8080 \
  -e ADMIN_SERVER_LISTEN_URL=0.0.0.0:3333 \
  -e LDAP_ENABLED=true \
  -e LDAP_SERVER_URL=ldaps://dc.example.com:636 \
  -e LDAP_BIND_DN='cn=gophish,ou=service,dc=example,dc=com' \
  -e LDAP_BIND_PASSWORD='<service-account-password>' \
  -e LDAP_BASE_DN='ou=users,dc=example,dc=com' \
  -e LDAP_USER_FILTER='(sAMAccountName=%s)' \
  ghcr.io/raginx/gophish-ng:latest
```

### Active Directory example

```json
"user_filter": "(sAMAccountName=%s)",
"username_attribute": "sAMAccountName"
```

### OpenLDAP example

```json
"user_filter": "(&(objectClass=inetOrgPerson)(uid=%s))",
"username_attribute": "uid"
```

## Security

- Use **`ldaps://`** or `start_tls`. Gophish refuses plaintext `ldap://` unless
  you explicitly set `allow_insecure`, because the bind password would be sent
  in cleartext.
- The submitted username is escaped before it is placed in the search filter,
  so it cannot inject LDAP filter syntax.
- The `bind_password` sits in `config.json` like other secrets there (the
  database DSN, TLS keys) - protect the file's permissions accordingly.

## Setting up a user

1. Create the Gophish account with the desired role/team and the **same
   username** the directory returns (per `username_attribute`).
2. The local password on that account is only used for break-glass; day-to-day
   logins go through LDAP.

## Known limitations (v1)

- **No auto-provisioning (JIT):** an LDAP user without a matching local account
  is rejected. Create accounts first.
- **No group→role mapping:** roles and teams are managed locally in Gophish.
- Changing a password via **Account Settings** only affects the *local*
  password, not the directory. For LDAP-backed users it is relevant only for
  the break-glass path; avoid setting "password change required" on such
  accounts.
