-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
--
-- Binds a user account to an external OIDC identity. Both columns are NULL
-- until the account is linked on its first OIDC login. The unique index keeps
-- an (issuer, subject) pair from being claimed by two accounts; NULLs compare
-- distinct in a unique index, so every unlinked account is allowed.
ALTER TABLE `users` ADD COLUMN `oidc_issuer` VARCHAR(255);
ALTER TABLE `users` ADD COLUMN `oidc_subject` VARCHAR(255);
CREATE UNIQUE INDEX `idx_users_oidc_identity` ON `users` (`oidc_issuer`, `oidc_subject`);

-- +goose Down
-- SQL section 'Down' is executed when this migration is rolled back
DROP INDEX `idx_users_oidc_identity` ON `users`;
ALTER TABLE `users` DROP COLUMN `oidc_subject`;
ALTER TABLE `users` DROP COLUMN `oidc_issuer`;
