-- +goose Up

-- The last names left from the project this app was first built from.
--
-- A conversation's `source` (on new_chat_threads and new_chat_messages) says
-- where it came from: 'artifact_api' for the hidden threads Studio and the
-- automations make, and otherwise the app itself, which was spelled
-- 'surfsense'. The default becomes 'soloclef', and the rows already there
-- change with it, so one value means "the app" rather than two spellings of
-- it forever. Nothing reads the value except to tell it from 'artifact_api',
-- so the change is invisible to every query.
ALTER TABLE new_chat_threads ALTER COLUMN source SET DEFAULT 'soloclef';
ALTER TABLE new_chat_messages ALTER COLUMN source SET DEFAULT 'soloclef';
UPDATE new_chat_threads SET source = 'soloclef' WHERE source = 'surfsense';
UPDATE new_chat_messages SET source = 'soloclef' WHERE source = 'surfsense';

-- API keys now start sc_pat_ (soloclef_api/internal/principal.TokenPrefix).
-- A key that starts ss_pat_ can no longer be presented as a key at all: the
-- gate tries it as a session token and refuses it. Its row would only sit in
-- its owner's list looking usable, so it goes; the owner makes a new key.
DELETE FROM personal_access_tokens WHERE token_prefix LIKE 'ss\_pat\_%';

-- +goose Down

-- The defaults and the rows' spelling go back. The deleted keys do not come
-- back: they were unusable from the moment the Up ran.
ALTER TABLE new_chat_threads ALTER COLUMN source SET DEFAULT 'surfsense';
ALTER TABLE new_chat_messages ALTER COLUMN source SET DEFAULT 'surfsense';
UPDATE new_chat_threads SET source = 'surfsense' WHERE source = 'soloclef';
UPDATE new_chat_messages SET source = 'surfsense' WHERE source = 'soloclef';
