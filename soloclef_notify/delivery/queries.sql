-- The statements of push delivery: which inbox rows to push and to whom,
-- and the phones that are gone (by Google's word or Apple's). Each read
-- takes a whole batch of rows or accounts at once, so none is asked once
-- per row.

-- name: Pushable :many
-- The rows of a delivery, each with what its push says (metadata.push, set
-- by soloclef_notify/notify) and the collapse key of a row that stands for
-- several events ('' for one that does not), which an iPhone collapses the
-- push by. A row read since it was written is not pushed: the person has
-- seen it.
SELECT n.id, n.user_id, n.type, (n.metadata -> 'push')::jsonb AS push,
       coalesce(n.metadata ->> 'collapse_key', '')::text AS collapse_key
FROM notifications n
WHERE n.id = ANY (sqlc.arg(ids)::bigint[])
  AND NOT n.read
  AND jsonb_typeof(n.metadata -> 'push') = 'object'
ORDER BY n.id;

-- name: Preferences :many
-- The accounts' push choices. An account with no row has every kind on and
-- no quiet hours.
SELECT user_id, choices, quiet_start_minute, quiet_end_minute, time_zone
FROM push_preferences
WHERE user_id = ANY (sqlc.arg(user_ids)::uuid[]);

-- name: LiveDevices :many
-- The phones that take the accounts' pushes: those registered under a
-- sign-in that is still live, each with the kind of its token (which sender
-- pushes it) and, for an APNs token, its environment. A phone signed out is
-- removed when it is (internal/signin in the API); this is the belt to that
-- brace, so a token whose sign-in ended some other way is never woken. A
-- registration from before sign-ins were named (no family) keeps the old
-- rule and is pushed until it is removed at its own sign-out.
SELECT d.id, d.user_id, d.token, d.kind, d.apns_environment
FROM push_devices d
WHERE d.user_id = ANY (sqlc.arg(user_ids)::uuid[])
  AND (d.session_family_id IS NULL OR EXISTS (
        SELECT 1 FROM refresh_tokens r
        WHERE r.user_id = d.user_id
          AND r.family_id = d.session_family_id
          AND r.revoked_at IS NULL
          AND r.expires_at > sqlc.arg(now)::timestamptz
          AND (r.absolute_expiry IS NULL OR r.absolute_expiry > sqlc.arg(now)::timestamptz)))
ORDER BY d.user_id, d.id;

-- name: UnreadCounts :many
-- The number on each account's app icon: its unread inbox rows, counted as
-- the inbox counts them: the Status tab's types only (notify.InboxStatusTypes,
-- the same list the API's unread counts use). Counting every unread row here
-- put a number on the icon that the app, once opened, never showed and the
-- person could not read away.
SELECT n.user_id, count(*)::bigint AS unread
FROM notifications n
WHERE n.user_id = ANY (sqlc.arg(user_ids)::uuid[])
  AND n.type = ANY (sqlc.arg(types)::text[])
  AND NOT n.read
GROUP BY n.user_id;

-- name: ForgetDevices :execrows
-- Phones the push service says are gone for good (Google's UNREGISTERED or
-- a token it calls invalid, Apple's 410 or BadDeviceToken: the app was
-- removed, or its permission withdrawn). Named by token alone: a token is
-- one phone's and is unique, and a dead token is dead whoever registered
-- it last.
DELETE FROM push_devices WHERE token = ANY (sqlc.arg(tokens)::text[]);
