-- +goose Up

-- The file connection is now called "Hearth (WebDAV) connection" in the
-- apps (Daniel, 2026-12-07: Nextcloud was replaced by Hearth, which speaks
-- the same protocols, at the same address). A new connection gets that
-- name from the API (nextcloudconnect.connectionName); this gives it to the
-- ones made before, so the Connectors list says the same thing everywhere.
--
-- Only rows still carrying the old default name are renamed: a name the
-- person changed is theirs. The connector type, NEXTCLOUD_CONNECTOR, stays:
-- it names the protocol the connection speaks, and documents, rules and
-- installed phone builds refer to it.
UPDATE search_source_connectors
SET name = 'Hearth (WebDAV) connection', updated_at = now()
WHERE connector_type = 'NEXTCLOUD_CONNECTOR' AND name = 'Nextcloud';

-- +goose Down

UPDATE search_source_connectors
SET name = 'Nextcloud', updated_at = now()
WHERE connector_type = 'NEXTCLOUD_CONNECTOR' AND name = 'Hearth (WebDAV) connection';
