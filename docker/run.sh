#!/bin/bash

# set config for admin_server
if [ -n "${ADMIN_SERVER_LISTEN_URL+set}" ] ; then
    jq -r \
        --arg ADMIN_SERVER_LISTEN_URL "${ADMIN_SERVER_LISTEN_URL}" \
        '.admin_server.listen_url = $ADMIN_SERVER_LISTEN_URL' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${ADMIN_SERVER_USE_TLS+set}" ] ; then
    jq -r \
        --argjson ADMIN_SERVER_USE_TLS "${ADMIN_SERVER_USE_TLS}" \
        '.admin_server.use_tls = $ADMIN_SERVER_USE_TLS' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${ADMIN_SERVER_CERT_PATH+set}" ] ; then
    jq -r \
        --arg ADMIN_SERVER_CERT_PATH "${ADMIN_SERVER_CERT_PATH}" \
        '.admin_server.cert_path = $ADMIN_SERVER_CERT_PATH' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${ADMIN_SERVER_KEY_PATH+set}" ] ; then
    jq -r \
        --arg ADMIN_SERVER_KEY_PATH "${ADMIN_SERVER_KEY_PATH}" \
        '.admin_server.key_path = $ADMIN_SERVER_KEY_PATH' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${ADMIN_SERVER_TRUSTED_ORIGINS+set}" ] ; then
    jq -r \
        --arg ADMIN_SERVER_TRUSTED_ORIGINS "${ADMIN_SERVER_TRUSTED_ORIGINS}" \
        '.admin_server.trusted_origins = ($ADMIN_SERVER_TRUSTED_ORIGINS|split(","))' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi

# set config for phish_server
if [ -n "${PHISH_SERVER_LISTEN_URL+set}" ] ; then
    jq -r \
        --arg PHISH_SERVER_LISTEN_URL "${PHISH_SERVER_LISTEN_URL}" \
        '.phish_server.listen_url = $PHISH_SERVER_LISTEN_URL' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${PHISH_SERVER_USE_TLS+set}" ] ; then
    jq -r \
        --argjson PHISH_SERVER_USE_TLS "${PHISH_SERVER_USE_TLS}" \
        '.phish_server.use_tls = $PHISH_SERVER_USE_TLS' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${PHISH_SERVER_CERT_PATH+set}" ] ; then
    jq -r \
        --arg PHISH_SERVER_CERT_PATH "${PHISH_SERVER_CERT_PATH}" \
        '.phish_server.cert_path = $PHISH_SERVER_CERT_PATH' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${PHISH_SERVER_KEY_PATH+set}" ] ; then
    jq -r \
        --arg PHISH_SERVER_KEY_PATH "${PHISH_SERVER_KEY_PATH}" \
        '.phish_server.key_path = $PHISH_SERVER_KEY_PATH' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi

# set config for global settings
if [ -n "${DB_NAME+set}" ] ; then
    jq -r \
        --arg DB_NAME "${DB_NAME}" \
        '.db_name = $DB_NAME' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${DB_PATH+set}" ] ; then
    jq -r \
        --arg DB_PATH "${DB_PATH}" \
        '.db_path = $DB_PATH' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${SECRET_KEY+set}" ] ; then
    jq -r \
        --arg SECRET_KEY "${SECRET_KEY}" \
        '.secret_key = $SECRET_KEY' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${MIGRATIONS_PREFIX+set}" ] ; then
    jq -r \
        --arg MIGRATIONS_PREFIX "${MIGRATIONS_PREFIX}" \
        '.migrations_prefix = $MIGRATIONS_PREFIX' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${CONTACT_ADDRESS+set}" ] ; then
    jq -r \
        --arg CONTACT_ADDRESS "${CONTACT_ADDRESS}" \
        '.contact_address = $CONTACT_ADDRESS' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi

# set config for logging
if [ -n "${LOGGING_FILENAME+set}" ] ; then
    jq -r \
        --arg LOGGING_FILENAME "${LOGGING_FILENAME}" \
        '.logging.filename = $LOGGING_FILENAME' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LOGGING_LEVEL+set}" ] ; then
    jq -r \
        --arg LOGGING_LEVEL "${LOGGING_LEVEL}" \
        '.logging.level = $LOGGING_LEVEL' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi

# set config for LDAP admin login
if [ -n "${LDAP_ENABLED+set}" ] ; then
    jq -r \
        --argjson LDAP_ENABLED "${LDAP_ENABLED}" \
        '.ldap.enabled = $LDAP_ENABLED' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_SERVER_URL+set}" ] ; then
    jq -r \
        --arg LDAP_SERVER_URL "${LDAP_SERVER_URL}" \
        '.ldap.server_url = $LDAP_SERVER_URL' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_START_TLS+set}" ] ; then
    jq -r \
        --argjson LDAP_START_TLS "${LDAP_START_TLS}" \
        '.ldap.start_tls = $LDAP_START_TLS' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_ALLOW_INSECURE+set}" ] ; then
    jq -r \
        --argjson LDAP_ALLOW_INSECURE "${LDAP_ALLOW_INSECURE}" \
        '.ldap.allow_insecure = $LDAP_ALLOW_INSECURE' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_SKIP_TLS_VERIFY+set}" ] ; then
    jq -r \
        --argjson LDAP_SKIP_TLS_VERIFY "${LDAP_SKIP_TLS_VERIFY}" \
        '.ldap.skip_tls_verify = $LDAP_SKIP_TLS_VERIFY' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_BIND_DN+set}" ] ; then
    jq -r \
        --arg LDAP_BIND_DN "${LDAP_BIND_DN}" \
        '.ldap.bind_dn = $LDAP_BIND_DN' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_BIND_PASSWORD+set}" ] ; then
    jq -r \
        --arg LDAP_BIND_PASSWORD "${LDAP_BIND_PASSWORD}" \
        '.ldap.bind_password = $LDAP_BIND_PASSWORD' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_BASE_DN+set}" ] ; then
    jq -r \
        --arg LDAP_BASE_DN "${LDAP_BASE_DN}" \
        '.ldap.base_dn = $LDAP_BASE_DN' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_USER_FILTER+set}" ] ; then
    jq -r \
        --arg LDAP_USER_FILTER "${LDAP_USER_FILTER}" \
        '.ldap.user_filter = $LDAP_USER_FILTER' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_USERNAME_ATTRIBUTE+set}" ] ; then
    jq -r \
        --arg LDAP_USERNAME_ATTRIBUTE "${LDAP_USERNAME_ATTRIBUTE}" \
        '.ldap.username_attribute = $LDAP_USERNAME_ATTRIBUTE' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${LDAP_TIMEOUT+set}" ] ; then
    jq -r \
        --argjson LDAP_TIMEOUT "${LDAP_TIMEOUT}" \
        '.ldap.timeout = $LDAP_TIMEOUT' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi

# set config for OIDC admin login
if [ -n "${OIDC_ENABLED+set}" ] ; then
    jq -r \
        --argjson OIDC_ENABLED "${OIDC_ENABLED}" \
        '.oidc.enabled = $OIDC_ENABLED' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${OIDC_ISSUER_URL+set}" ] ; then
    jq -r \
        --arg OIDC_ISSUER_URL "${OIDC_ISSUER_URL}" \
        '.oidc.issuer_url = $OIDC_ISSUER_URL' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${OIDC_CLIENT_ID+set}" ] ; then
    jq -r \
        --arg OIDC_CLIENT_ID "${OIDC_CLIENT_ID}" \
        '.oidc.client_id = $OIDC_CLIENT_ID' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${OIDC_CLIENT_SECRET+set}" ] ; then
    jq -r \
        --arg OIDC_CLIENT_SECRET "${OIDC_CLIENT_SECRET}" \
        '.oidc.client_secret = $OIDC_CLIENT_SECRET' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${OIDC_REDIRECT_URL+set}" ] ; then
    jq -r \
        --arg OIDC_REDIRECT_URL "${OIDC_REDIRECT_URL}" \
        '.oidc.redirect_url = $OIDC_REDIRECT_URL' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${OIDC_SCOPES+set}" ] ; then
    jq -r \
        --arg OIDC_SCOPES "${OIDC_SCOPES}" \
        '.oidc.scopes = ($OIDC_SCOPES|split(",")|map(gsub("^\\s+|\\s+$"; ""))|map(select(. != "")))' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${OIDC_USERNAME_CLAIM+set}" ] ; then
    jq -r \
        --arg OIDC_USERNAME_CLAIM "${OIDC_USERNAME_CLAIM}" \
        '.oidc.username_claim = $OIDC_USERNAME_CLAIM' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${OIDC_BUTTON_LABEL+set}" ] ; then
    jq -r \
        --arg OIDC_BUTTON_LABEL "${OIDC_BUTTON_LABEL}" \
        '.oidc.button_label = $OIDC_BUTTON_LABEL' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi

# set config for audit log
if [ -n "${AUDIT_LOG_ENABLED+set}" ] ; then
    jq -r \
        --argjson AUDIT_LOG_ENABLED "${AUDIT_LOG_ENABLED}" \
        '.audit_log.enabled = $AUDIT_LOG_ENABLED' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi
if [ -n "${AUDIT_LOG_PATH+set}" ] ; then
    jq -r \
        --arg AUDIT_LOG_PATH "${AUDIT_LOG_PATH}" \
        '.audit_log.path = $AUDIT_LOG_PATH' config.json > config.json.tmp && \
        cat config.json.tmp > config.json
fi

# start gophish
./gophish
