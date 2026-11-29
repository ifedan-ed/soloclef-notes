-- name: InsertDraft :one
-- A draft that passed the create route's own checks, waiting on its card,
-- and its version: the SHA-256 of the request as Postgres holds it (jsonb's
-- text is canonical), computed the same way the card's route computes it
-- (soloclef_api/internal/automationdrafts).
INSERT INTO automation_drafts (user_id, request)
VALUES (sqlc.arg(user_id), sqlc.arg(request))
RETURNING id, encode(sha256(convert_to(request::text, 'UTF8')), 'hex')::text AS version;

-- name: SupersedeDraft :execrows
-- The draft a newer one replaces, as its owner's and only while it still
-- waits (a created draft is an automation and stays so) and still holds
-- the version the revision was made from: one the person edited on its
-- card since is not replaced by a revision of what was there before.
UPDATE automation_drafts
SET status = 'superseded', replaced_by = sqlc.arg(replaced_by), updated_at = now()
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id) AND status = 'pending'
  AND encode(sha256(convert_to(request::text, 'UTF8')), 'hex') = sqlc.arg(version)::text;

-- name: WaitingDraft :one
-- A draft of the owner's still waiting, as stored (the person's card edits
-- included), with its version: what a revision starts from.
SELECT request, encode(sha256(convert_to(request::text, 'UTF8')), 'hex')::text AS version
FROM automation_drafts
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id) AND status = 'pending';

-- name: DraftWaits :one
-- Whether a draft of the owner's is still waiting, whatever its version.
SELECT EXISTS (
  SELECT 1 FROM automation_drafts
  WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id) AND status = 'pending'
) AS waits;

-- name: NotebookChoices :many
-- The owner's notebooks a draft may name, newest first (the order the
-- notebooks home shows them in), bounded so one account's list cannot
-- fill a tool result.
SELECT id, title FROM notebooks
WHERE user_id = sqlc.arg(user_id)
ORDER BY updated_at DESC, id DESC
LIMIT sqlc.arg(max_rows);

-- name: FolderChoices :many
-- The owner's folders an event trigger may wait on, by name, bounded for
-- the same reason.
SELECT id, name FROM folders
WHERE user_id = sqlc.arg(user_id)
ORDER BY name, id
LIMIT sqlc.arg(max_rows);
