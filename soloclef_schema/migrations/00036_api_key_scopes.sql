-- +goose Up

-- An API key names what it may do. `access` is the key's level:
--   'all'   every route an API key could reach before scopes existed;
--   'read'  only the read tools listed in `tools`;
--   'write' the tools listed in `tools`, which may include changing
--           documents.
-- `tools` names the tool groups a 'read' or 'write' key may use
-- (soloclef_api/internal/apikeyscopes has the catalogue and the routes each
-- one opens). An 'all' key lists none, because it is not limited to them.
--
-- Every key made before this was a full-access key, so existing rows are
-- 'all'. Neither column has a default afterwards: every statement that
-- makes a key says what it may do.
ALTER TABLE personal_access_tokens
    ADD COLUMN access varchar(8) NOT NULL DEFAULT 'all',
    ADD COLUMN tools text[] NOT NULL DEFAULT '{}',
    ADD CONSTRAINT ck_personal_access_tokens_access CHECK (access IN ('all', 'read', 'write')),
    ADD CONSTRAINT ck_personal_access_tokens_tools_known CHECK (tools <@ ARRAY[
        'notes_search', 'documents_read', 'documents_write', 'pubmed', 'arxiv', 'preprints'
    ]::text[]),
    -- An 'all' key lists no tools; a limited key lists at least one; a
    -- read-only key never lists the one group that changes documents.
    ADD CONSTRAINT ck_personal_access_tokens_tools_fit CHECK (
        (access = 'all' AND cardinality(tools) = 0)
        OR (access = 'read' AND cardinality(tools) > 0 AND NOT ('documents_write' = ANY (tools)))
        OR (access = 'write' AND cardinality(tools) > 0)
    );
ALTER TABLE personal_access_tokens
    ALTER COLUMN access DROP DEFAULT,
    ALTER COLUMN tools DROP DEFAULT;

-- +goose Down

ALTER TABLE personal_access_tokens
    DROP CONSTRAINT ck_personal_access_tokens_tools_fit,
    DROP CONSTRAINT ck_personal_access_tokens_tools_known,
    DROP CONSTRAINT ck_personal_access_tokens_access,
    DROP COLUMN tools,
    DROP COLUMN access;
