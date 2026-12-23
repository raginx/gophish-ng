-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
--
-- LDAP / Active Directory target synchronization (Issue #78). See the SQLite
-- counterpart for the full description of the three tables:
-- ldap_connection (reusable team-scoped connection), ldap_group_sync (one
-- Gophish group <-> one selected directory group, identified by its stable
-- objectGUID) and ldap_target_identity (connection-scoped stable user
-- identity -> target).

CREATE TABLE ldap_connection (
    id bigserial primary key,
    user_id bigint,
    team_id bigint,
    name varchar(255) NOT NULL,
    server_url varchar(255) NOT NULL,
    bind_dn varchar(255),
    -- Encrypted (AES-256-GCM, see the crypto package); base64 ciphertext is
    -- longer than the plaintext, hence text rather than varchar(255).
    bind_password_enc text,
    base_dn varchar(255),
    start_tls boolean NOT NULL DEFAULT false,
    ignore_cert_errors boolean NOT NULL DEFAULT false,
    directory_id_attr varchar(255),
    last_test_status varchar(255),
    last_test_error text,
    modified_date timestamp
);

CREATE TABLE ldap_group_sync (
    id bigserial primary key,
    user_id bigint,
    team_id bigint,
    group_id bigint NOT NULL,
    connection_id bigint NOT NULL,
    enabled boolean NOT NULL DEFAULT false,
    group_directory_id varchar(255) NOT NULL DEFAULT '',
    group_dn varchar(1024),
    group_name varchar(255),
    attr_email varchar(255) NOT NULL DEFAULT 'mail',
    attr_first_name varchar(255) NOT NULL DEFAULT 'givenName',
    attr_last_name varchar(255) NOT NULL DEFAULT 'sn',
    attr_position varchar(255) NOT NULL DEFAULT 'title',
    exclude_disabled boolean NOT NULL DEFAULT true,
    sync_freq bigint NOT NULL DEFAULT 3600,
    last_sync timestamp,
    last_sync_status varchar(255),
    last_sync_error text,
    last_sync_added bigint NOT NULL DEFAULT 0,
    last_sync_updated bigint NOT NULL DEFAULT 0,
    last_sync_removed bigint NOT NULL DEFAULT 0,
    last_sync_skipped bigint NOT NULL DEFAULT 0,
    modified_date timestamp
);

-- A group may only be managed by a single sync mapping.
CREATE UNIQUE INDEX idx_ldap_group_sync_group_id ON ldap_group_sync (group_id);
-- Several Gophish groups may mirror the same directory group: NOT unique.
CREATE INDEX idx_ldap_group_sync_conn_group ON ldap_group_sync (connection_id, group_directory_id);

CREATE TABLE ldap_target_identity (
    id bigserial primary key,
    team_id bigint,
    connection_id bigint NOT NULL,
    directory_id varchar(255) NOT NULL,
    target_id bigint NOT NULL,
    modified_date timestamp
);
-- One binding per directory object within a connection.
CREATE UNIQUE INDEX idx_ldap_target_identity_conn_dir ON ldap_target_identity (connection_id, directory_id);
CREATE INDEX idx_ldap_target_identity_target ON ldap_target_identity (target_id);

-- +goose Down
-- SQL section 'Down' is executed when this migration is rolled back
DROP TABLE ldap_target_identity;
DROP TABLE ldap_group_sync;
DROP TABLE ldap_connection;
