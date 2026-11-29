-- +goose Up

-- Exa, Tavily and Browserbase are built in: a deployment may give each a
-- key of its own, and any account may add its own key too. Which of the two
-- an account's calls use is the account's choice, kept on the row of its
-- own key (soloclef_assistant/keychoice): without a key of its own there is
-- nothing to choose, and the server's key is used when there is one.
--
-- A key an account stored before was one it added to be used, so existing
-- rows choose it ('own'). The column has no default after this: every
-- statement that stores a key says which one is chosen.
ALTER TABLE web_search_connections
    ADD COLUMN uses text NOT NULL DEFAULT 'own',
    ADD CONSTRAINT ck_web_search_connections_uses CHECK (uses IN ('own', 'server'));
ALTER TABLE web_search_connections ALTER COLUMN uses DROP DEFAULT;

-- +goose Down

ALTER TABLE web_search_connections
    DROP CONSTRAINT ck_web_search_connections_uses,
    DROP COLUMN uses;
