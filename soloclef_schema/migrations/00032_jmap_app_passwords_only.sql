-- +goose Up

-- JMAP mailboxes connect by app password only, and every mailbox keeps the
-- result of its last test.
--
-- The OAuth sign-in was written for one mail server's client-metadata
-- documents, which other JMAP servers do not offer; app passwords work on
-- every JMAP server. Its columns and the `auth` column (now always one
-- value) go. A mailbox that signed in that way keeps its row and its drafts
-- but is marked to be reconnected: nothing reads it until its owner adds it
-- again with an app password, which replaces the row's credentials in place
-- (same server, same username).
UPDATE jmap_mail_accounts SET needs_reconnect = true, updated_at = now() WHERE auth = 'oauth';

ALTER TABLE jmap_mail_accounts
    DROP CONSTRAINT ck_jmap_mail_accounts_oauth_parts,
    DROP CONSTRAINT ck_jmap_mail_accounts_auth,
    DROP COLUMN oauth_client_id,
    DROP COLUMN token_endpoint,
    DROP COLUMN revocation_endpoint,
    DROP COLUMN auth;

-- When the mailbox last signed in for a test or a connect, and why that
-- failed: NULL error with a time is a pass, NULL time is never tested.
-- Kept on the row so the Connectors page shows it on every visit, not only
-- right after pressing Test. (IMAP mailboxes keep the same two values in
-- their record in the connection's config.)
ALTER TABLE jmap_mail_accounts
    ADD COLUMN last_tested_at  timestamptz,
    ADD COLUMN last_test_error text;

-- +goose Down

ALTER TABLE jmap_mail_accounts
    DROP COLUMN last_test_error,
    DROP COLUMN last_tested_at;

-- Every row is an app password after the Up; the OAuth columns come back
-- empty, which the restored constraint allows for app passwords.
ALTER TABLE jmap_mail_accounts
    ADD COLUMN auth text NOT NULL DEFAULT 'app_password',
    ADD COLUMN oauth_client_id text,
    ADD COLUMN token_endpoint text,
    ADD COLUMN revocation_endpoint text,
    ADD CONSTRAINT ck_jmap_mail_accounts_auth CHECK (auth IN ('oauth', 'app_password')),
    ADD CONSTRAINT ck_jmap_mail_accounts_oauth_parts
        CHECK (auth <> 'oauth' OR (oauth_client_id IS NOT NULL AND token_endpoint IS NOT NULL));
ALTER TABLE jmap_mail_accounts ALTER COLUMN auth DROP DEFAULT;
