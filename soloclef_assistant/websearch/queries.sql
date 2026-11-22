-- name: SealedKey :one
-- The account's sealed key for one provider (web_search_connections). Read
-- at the moment of a search and opened for that search alone; never
-- answered. No row is "not connected".
SELECT api_key FROM web_search_connections
WHERE user_id = sqlc.arg(user_id)::uuid
  AND provider = sqlc.arg(provider);

-- name: SealedBrowserbase :one
-- The account's own Browserbase account: its sealed key and its project.
-- Read when a page is opened and for that page alone. No row is "not
-- connected".
SELECT api_key, project_id FROM web_search_connections
WHERE user_id = sqlc.arg(user_id)::uuid
  AND provider = 'browserbase';
