-- An account's own Exa and Tavily keys and Browserbase account, and its
-- choice of its own or the server's (web_search_connections). Every
-- statement names the owner, so another account's key is the same "no key
-- of its own" as one never added. The sealed key is written here and read
-- by the chat's tools (soloclef_assistant/websearch); no statement of this
-- package selects it.

-- name: ConnectionsOfOwner :many
-- The providers the account has a key of its own for, with the mask the
-- screen shows (and a Browserbase account's project, which is an id, not a
-- secret) and which key it chose.
SELECT provider, key_mask, project_id, uses, updated_at
FROM web_search_connections
WHERE user_id = sqlc.arg(user_id)::uuid
ORDER BY provider;

-- name: Connect :one
-- Adds the account's own key for a provider, or replaces it: one key per
-- provider per account, the newest one checked is the one kept, and adding
-- a key chooses it.
INSERT INTO web_search_connections (user_id, provider, api_key, key_mask, project_id, uses)
VALUES (sqlc.arg(user_id)::uuid, sqlc.arg(provider), sqlc.arg(api_key), sqlc.arg(key_mask), sqlc.narg(project_id), 'own')
ON CONFLICT (user_id, provider) DO UPDATE
SET api_key = EXCLUDED.api_key, key_mask = EXCLUDED.key_mask, project_id = EXCLUDED.project_id,
    uses = 'own', updated_at = now()
RETURNING provider, key_mask, project_id, uses, updated_at;

-- name: Choose :one
-- Sets which key the account uses for a provider it has a key of its own
-- for. No row is "no key of its own": there is nothing to choose between.
-- The key's date is left as it is: the key did not change.
UPDATE web_search_connections
SET uses = sqlc.arg(uses)
WHERE user_id = sqlc.arg(user_id)::uuid AND provider = sqlc.arg(provider)
RETURNING provider, key_mask, project_id, uses, updated_at;

-- name: Disconnect :execrows
-- Removes the account's own key for a provider, and its choice with it.
-- The count is the answer: 0 is "no key of its own".
DELETE FROM web_search_connections
WHERE user_id = sqlc.arg(user_id)::uuid AND provider = sqlc.arg(provider);
