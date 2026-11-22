-- +goose Up

-- An account may connect its own Browserbase account, as it connects its
-- own Exa and Tavily keys, on a deployment whose Browserbase key mode is
-- `user`. It is kept beside them in web_search_connections: the same
-- sealing (the web search key purpose, bound to the owner), the same one
-- row per provider per account, the same routes. A Browserbase session
-- needs a project as well as a key, so the row gains project_id, which
-- only a Browserbase row has (it is an id, not a secret). Existing Exa and
-- Tavily rows are unchanged.
ALTER TABLE web_search_connections
    DROP CONSTRAINT ck_web_search_connections_provider,
    ADD CONSTRAINT ck_web_search_connections_provider CHECK (provider IN ('exa', 'tavily', 'browserbase')),
    ADD COLUMN project_id text,
    ADD CONSTRAINT ck_web_search_connections_project
        CHECK ((provider = 'browserbase') = (project_id IS NOT NULL));

-- +goose Down

DELETE FROM web_search_connections WHERE provider = 'browserbase';
ALTER TABLE web_search_connections
    DROP CONSTRAINT ck_web_search_connections_project,
    DROP COLUMN project_id,
    DROP CONSTRAINT ck_web_search_connections_provider,
    ADD CONSTRAINT ck_web_search_connections_provider CHECK (provider IN ('exa', 'tavily'));
