-- name: OwnKey :one
-- The account's own sealed key for one provider (web_search_connections)
-- and which key it chose to use. Read at the moment of a call and opened
-- for that call alone; never answered. No row is "no key of its own".
SELECT api_key, uses FROM web_search_connections
WHERE user_id = sqlc.arg(user_id)::uuid
  AND provider = sqlc.arg(provider);

-- name: OwnBrowserbase :one
-- The account's own Browserbase account (its sealed key and its project)
-- and which account it chose to use. Read when a page is opened and for
-- that page alone. No row is "no account of its own".
SELECT api_key, project_id, uses FROM web_search_connections
WHERE user_id = sqlc.arg(user_id)::uuid
  AND provider = 'browserbase';
