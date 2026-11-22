-- An account's JMAP mailboxes. Every statement names the owner: a mailbox
-- of another account is the same "no row" as one that never was.

-- name: AccountsOfOwner :many
-- The owner's mailboxes, oldest first, without their credentials: what a
-- list shows and what the chat's tools are told about.
SELECT id, label, server_url, username, can_send, needs_reconnect, last_tested_at, last_test_error, created_at
FROM jmap_mail_accounts
WHERE user_id = sqlc.arg(user_id)
ORDER BY created_at, id;

-- name: AccountOfOwner :one
-- One mailbox with its sealed credentials, to sign in with.
SELECT id, label, server_url, username, credentials, can_send, needs_reconnect, last_tested_at,
       last_test_error, created_at
FROM jmap_mail_accounts
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: LockOwner :one
-- Taken first by a save, so two connects of one mailbox at once queue.
-- NO KEY UPDATE leaves the owner's other writes (rows that reference the
-- account) free to go on meanwhile.
SELECT id FROM "user" WHERE id = sqlc.arg(user_id) FOR NO KEY UPDATE;

-- name: MailboxOfOwnerByAddress :one
-- The owner's mailbox of this user on this server, if one is already
-- connected: a connect of it again replaces its credentials in place.
SELECT id, label, server_url, username, credentials, can_send, needs_reconnect, last_tested_at,
       last_test_error, created_at
FROM jmap_mail_accounts
WHERE user_id = sqlc.arg(user_id) AND server_url = sqlc.arg(server_url) AND username = sqlc.arg(username)
FOR UPDATE;

-- name: InsertAccount :one
-- A connect has just signed in, so it is also the mailbox's first passed test.
INSERT INTO jmap_mail_accounts (id, user_id, label, server_url, username, credentials, can_send, last_tested_at)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(label), sqlc.arg(server_url), sqlc.arg(username),
        sqlc.arg(credentials), sqlc.arg(can_send), now())
RETURNING created_at, last_tested_at;

-- name: ReplaceAccount :one
-- A mailbox connected again: a new app password, the label only when one
-- was typed, nothing left to reconnect, and a passed test (it just signed
-- in).
UPDATE jmap_mail_accounts
SET label = COALESCE(sqlc.narg(label), label),
    credentials = sqlc.arg(credentials),
    can_send = sqlc.arg(can_send),
    needs_reconnect = false,
    last_tested_at = now(),
    last_test_error = NULL,
    updated_at = now()
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)
RETURNING last_tested_at;

-- name: MarkReconnect :execrows
-- The server refused the app password.
UPDATE jmap_mail_accounts
SET needs_reconnect = true, updated_at = now()
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: RecordTest :one
-- What a test of the mailbox found: when, why it failed (NULL for a pass),
-- and, for a pass, whether it may send. A failed test leaves can_send as
-- the last pass found it: the server was not asked.
UPDATE jmap_mail_accounts
SET last_tested_at = now(),
    last_test_error = sqlc.narg(last_test_error),
    can_send = COALESCE(sqlc.narg(can_send), can_send),
    updated_at = now()
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)
RETURNING last_tested_at;

-- name: DeleteAccountOfOwner :execrows
-- Removes a mailbox; its drafts go with it.
DELETE FROM jmap_mail_accounts
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);
