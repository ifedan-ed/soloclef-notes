-- The over-the-air updates' tables (migration 00038). Every statement is the
-- deployment's: no row here belongs to an account.

-- name: SaveAsset :exec
-- One file of an update. A file already stored (the same hash from an
-- earlier update) is kept as it is: its bytes are the same by definition.
INSERT INTO app_update_assets (hash, content_type, size, body, body_gzip, body_br)
VALUES (@hash, @content_type, @size, @body, @body_gzip, @body_br)
ON CONFLICT (hash) DO NOTHING;

-- name: SaveUpdate :exec
-- An update or directive, as signed.
INSERT INTO app_updates (id, channel, platform, runtime_version, kind, body, signature, message, git_commit, created_at)
VALUES (@id, @channel, @platform, @runtime_version, @kind, @body, @signature, @message, @git_commit, @created_at);

-- name: SaveUpdateFile :exec
-- That an update uses a file (for prune).
INSERT INTO app_update_files (update_id, hash) VALUES (@update_id, @hash)
ON CONFLICT DO NOTHING;

-- name: LatestUpdate :one
-- What a phone asking with this channel, platform and runtime is told: the
-- newest row, read off ix_app_updates_latest.
SELECT id, kind, body, signature, created_at
FROM app_updates
WHERE channel = @channel AND platform = @platform AND runtime_version = @runtime_version
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: AssetIn :one
-- One file in the encoding asked for. Only that copy is read off disk: a
-- TOASTed bytea column is fetched only when it is selected.
SELECT content_type,
       (CASE sqlc.arg(encoding)::text
            WHEN 'br' THEN body_br
            WHEN 'gzip' THEN body_gzip
            ELSE body
        END)::bytea AS body
FROM app_update_assets
WHERE hash = @hash;

-- name: RecordRuntimeAsked :exec
-- An installed build asked about this runtime. Written at most once every
-- ten minutes per line (the API also remembers in memory, so most asks
-- never reach this statement).
INSERT INTO app_update_runtimes (channel, platform, runtime_version)
VALUES (@channel, @platform, @runtime_version)
ON CONFLICT (channel, platform, runtime_version) DO UPDATE SET last_seen = now()
WHERE app_update_runtimes.last_seen < now() - interval '10 minutes';

-- name: RuntimeLastAsked :one
-- When an installed build last asked about this runtime.
SELECT last_seen
FROM app_update_runtimes
WHERE channel = @channel AND platform = @platform AND runtime_version = @runtime_version;

-- name: NewestPerLine :many
-- The newest update or directive of every channel, platform and runtime,
-- with how many that line has: for `soloclef-api app-updates list`.
SELECT DISTINCT ON (channel, platform, runtime_version)
       channel, platform, runtime_version, id, kind, message, git_commit, created_at,
       (count(*) OVER (PARTITION BY channel, platform, runtime_version))::bigint AS updates
FROM app_updates
ORDER BY channel, platform, runtime_version, created_at DESC, id DESC;

-- name: RuntimesAsked :many
-- Every runtime installed builds have asked about: for the same list.
SELECT channel, platform, runtime_version, last_seen
FROM app_update_runtimes
ORDER BY channel, platform, runtime_version;

-- name: DeleteOlderUpdates :execrows
-- Keeps the newest @keep rows of every line and deletes the rest.
DELETE FROM app_updates WHERE id IN (
    SELECT ranked.id FROM (
        SELECT u.id, row_number() OVER (PARTITION BY u.channel, u.platform, u.runtime_version
                                        ORDER BY u.created_at DESC, u.id DESC) AS n
        FROM app_updates AS u
    ) AS ranked
    WHERE ranked.n > sqlc.arg(keep)::bigint
);

-- name: DeleteUnusedAssets :execrows
-- The files no remaining update uses.
DELETE FROM app_update_assets AS a
WHERE NOT EXISTS (SELECT 1 FROM app_update_files AS f WHERE f.hash = a.hash);

-- name: DeleteUpdate :execrows
-- One update or directive, by id.
DELETE FROM app_updates WHERE id = @id;
