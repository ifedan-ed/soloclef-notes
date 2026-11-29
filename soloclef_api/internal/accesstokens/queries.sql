-- name: TokensOfAccount :many
-- The caller's keys, newest first, with `id` breaking the tie.
--
-- created_at is not unique, so without the tie-break the tied rows would be
-- left to the plan -- which Postgres changes on a prepared statement's fifth
-- execution per connection, turning an index scan into an unstable sort, so
-- one account could be served two different orders.
SELECT id,
       label,
       token_prefix,
       expires_at,
       last_used_at,
       created_at,
       access,
       tools
FROM personal_access_tokens
WHERE user_id = $1
ORDER BY created_at DESC, id DESC;

-- name: RevokeToken :exec
-- delete_personal_access_token. The account is part of the predicate, not a
-- check beforehand: one person's id names another person's key and the delete
-- matches nothing, which is why the route answers 204 either way and is not an
-- oracle for whose keys exist.
DELETE FROM personal_access_tokens
WHERE id = $1 AND user_id = $2;

-- name: InsertToken :one
-- A new key: its owner, the hash of the key and the short prefix the list
-- shows, never the key itself (create_route.go), and what it may do
-- (internal/apikeyscopes). created_at is the database's, so a key minted in
-- a transaction is stamped with its time.
INSERT INTO personal_access_tokens (user_id, token_hash, token_prefix, label, expires_at, access, tools)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, expires_at;

-- name: CurrentToken :one
-- The key a request presented, as /api/v1/pats/current describes it. Keyed
-- by the account as well as the id the gate resolved, so the row is always
-- the caller's own.
SELECT id, label, access, tools, expires_at
FROM personal_access_tokens
WHERE id = $1 AND user_id = $2;
