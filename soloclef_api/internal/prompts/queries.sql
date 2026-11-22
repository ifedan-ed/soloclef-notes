-- name: PromptsOfAccount :many
-- The caller's own prompts only: user_id is the predicate rather than a check
-- afterwards, so this route is not an oracle for anyone else's prompts.
--
-- The ORDER BY carries the id as well as the timestamp. created_at is **not
-- unique** — the defaults a new account is given are written together
-- — and ordering by it alone leaves the tied rows to the plan, which can
-- change between executions (a prepared statement switches to a generic plan
-- on its fifth execution on a connection). The id makes the order a property
-- of the rows.
SELECT id,
       name,
       prompt,
       mode::text AS mode,
       version,
       created_at
FROM prompts
WHERE user_id = $1
ORDER BY created_at DESC, id DESC;

-- name: PromptOfAccount :one
-- The row the update and the delete resolve before anything else. The
-- owner is part of the predicate, so another account's prompt is "Prompt not
-- found" rather than refused — the two routes were never existence oracles the
-- way the log and folder routes were.
SELECT id,
       name,
       prompt,
       mode::text AS mode,
       version,
       created_at
FROM prompts
WHERE id = $1 AND user_id = $2;

-- name: CreatePrompt :one
-- The create's insert. created_at and version are passed in rather than
-- defaulted in SQL: the columns have no defaults, so the clock is the API's
-- (CreateRoute.Now) and a test can name it.
INSERT INTO prompts (user_id, name, prompt, mode, version, created_at)
VALUES (@user_id,
        @name,
        @prompt,
        @mode::prompt_mode,
        @version,
        @created_at)
RETURNING id,
          name,
          prompt,
          mode::text AS mode,
          version,
          created_at;

-- name: UpdatePrompt :one
-- The update's write, run only when the body mentioned at least one field
-- (update_route.go). Each CASE is one of those mentions: an unmentioned
-- column keeps its value and an explicit null is written as NULL, which every
-- column here refuses — a 500.
--
-- The version is bumped by the column's own expression rather than the loaded
-- value, so two updates racing cannot both write the same next version.
UPDATE prompts
SET name = CASE WHEN @set_name::boolean THEN sqlc.narg(name)::varchar ELSE name END,
    prompt = CASE WHEN @set_prompt::boolean THEN sqlc.narg(prompt)::text ELSE prompt END,
    mode = CASE WHEN @set_mode::boolean THEN sqlc.narg(mode)::prompt_mode ELSE mode END,
    version = version + 1
WHERE id = @id AND user_id = @user_id
RETURNING id,
          name,
          prompt,
          mode::text AS mode,
          version,
          created_at;

-- name: DeletePrompt :exec
-- The delete's write. The owner is in the predicate as well as in the
-- lookup that already resolved the row, so the statement cannot act on a row
-- the 404 did not agree to.
DELETE FROM prompts WHERE id = $1 AND user_id = $2;
