package schema_test

import (
	"context"
	"slices"
	"testing"

	schema "git.danvics.com/danvics/soloclef/soloclef_schema"
)

// soloclefNames is 00031, which renamed the app's own conversation source and
// retired the API keys made under the old prefix.
const soloclefNames = 31

// Rolled back to before 00031, a database holds rows under the old names; the
// Up renames the app's conversations (and leaves Studio's alone), makes the
// new name the default and deletes only the keys with the old prefix. The
// Down puts the spelling and the defaults back.
func TestSoloclefNamesRenameSourcesAndRetireOldKeys(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	before := versionBefore(t, soloclefNames)
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back to %d: %v", before, err)
	}
	exec(t, pool, `
INSERT INTO "user" (id, email) VALUES ('11111111-1111-4111-8111-111111111111', 'a@example.test');
INSERT INTO new_chat_threads (id, user_id, title) VALUES (1, '11111111-1111-4111-8111-111111111111', 'Asked in the app');
INSERT INTO new_chat_threads (id, user_id, title, source) VALUES (2, '11111111-1111-4111-8111-111111111111', 'Studio', 'artifact_api');
-- Messages take the default: the app's old spelling, on both threads.
INSERT INTO new_chat_messages (thread_id, role, content) VALUES (1, 'USER', '[]'), (2, 'USER', '[]');
INSERT INTO personal_access_tokens (user_id, token_hash, token_prefix, label) VALUES
 ('11111111-1111-4111-8111-111111111111', 'old', 'ss_pat_aaaaaaaaa', 'Old key'),
 ('11111111-1111-4111-8111-111111111111', 'new', 'sc_pat_bbbbbbbbb', 'New key');`)

	if _, err := schema.Migrate(ctx, pool, testKeys); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	sql := func(statement string) []string { return column[string](t, pool, statement) }
	if got := sql(`SELECT source FROM new_chat_threads ORDER BY id`); !slices.Equal(got, []string{"soloclef", "artifact_api"}) {
		t.Errorf("thread sources after the Up: %v", got)
	}
	if got := sql(`SELECT source FROM new_chat_messages ORDER BY thread_id`); !slices.Equal(got, []string{"soloclef", "soloclef"}) {
		t.Errorf("message sources after the Up: %v", got)
	}
	if got := sql(`SELECT label::text FROM personal_access_tokens ORDER BY id`); !slices.Equal(got, []string{"New key"}) {
		t.Errorf("keys after the Up: %v", got)
	}
	defaults := `SELECT table_name || ' ' || column_default FROM information_schema.columns
		WHERE table_schema = 'public' AND column_name = 'source'
		  AND table_name IN ('new_chat_threads', 'new_chat_messages') ORDER BY 1`
	if got := sql(defaults); !slices.Equal(got, []string{"new_chat_messages 'soloclef'::text", "new_chat_threads 'soloclef'::text"}) {
		t.Errorf("defaults after the Up: %v", got)
	}

	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back again: %v", err)
	}
	if got := sql(`SELECT source FROM new_chat_threads ORDER BY id`); !slices.Equal(got, []string{"surfsense", "artifact_api"}) {
		t.Errorf("thread sources after the Down: %v", got)
	}
	if got := sql(defaults); !slices.Equal(got, []string{"new_chat_messages 'surfsense'::text", "new_chat_threads 'surfsense'::text"}) {
		t.Errorf("defaults after the Down: %v", got)
	}
}
