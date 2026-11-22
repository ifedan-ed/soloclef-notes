package schema_test

import (
	"context"
	"slices"
	"testing"

	schema "git.danvics.com/danvics/soloclef/soloclef_schema"
)

// jmapAppPasswords is 00032, which made JMAP mailboxes app-password only
// and gave every mailbox its last test.
const jmapAppPasswords = 32

// Rolled back to before 00032, a database holds an app-password mailbox and
// one an OAuth sign-in connected. The Up keeps both rows, and their drafts,
// marks only the OAuth one to be reconnected, and drops the OAuth columns;
// the Down brings the columns back with every row an app password.
func TestJMAPMailboxesBecomeAppPasswordOnly(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	before := versionBefore(t, jmapAppPasswords)
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back to %d: %v", before, err)
	}
	exec(t, pool, `
INSERT INTO "user" (id, email) VALUES ('11111111-1111-4111-8111-111111111111', 'a@example.test');
INSERT INTO jmap_mail_accounts (id, user_id, label, server_url, username, auth, credentials, can_send) VALUES
 ('a0a0a0a0-0000-4000-8000-0000000000a1', '11111111-1111-4111-8111-111111111111', 'Password', 'https://mail.example.test', 'a@example.test', 'app_password', 'sealed', true);
INSERT INTO jmap_mail_accounts (id, user_id, label, server_url, username, auth, oauth_client_id, token_endpoint, credentials, can_send) VALUES
 ('b0b0b0b0-0000-4000-8000-0000000000b1', '11111111-1111-4111-8111-111111111111', 'Signed in', 'https://other.example.test', 'a@example.test', 'oauth', 'https://notes.example.test/client.json', 'https://other.example.test/auth/token', 'sealed', true);`)

	if _, err := schema.Migrate(ctx, pool, testKeys); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	sql := func(statement string) []string { return column[string](t, pool, statement) }
	if got := sql(`SELECT label || ' ' || needs_reconnect::text FROM jmap_mail_accounts ORDER BY label`); !slices.Equal(got, []string{"Password false", "Signed in true"}) {
		t.Errorf("rows after the Up: %v", got)
	}
	columns := `SELECT column_name::text FROM information_schema.columns WHERE table_name = 'jmap_mail_accounts'
		AND column_name IN ('auth', 'oauth_client_id', 'token_endpoint', 'revocation_endpoint', 'last_tested_at', 'last_test_error') ORDER BY 1`
	if got := sql(columns); !slices.Equal(got, []string{"last_test_error", "last_tested_at"}) {
		t.Errorf("columns after the Up: %v", got)
	}

	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back again: %v", err)
	}
	if got := sql(`SELECT auth FROM jmap_mail_accounts ORDER BY label`); !slices.Equal(got, []string{"app_password", "app_password"}) {
		t.Errorf("auth after the Down: %v", got)
	}
	if got := sql(columns); !slices.Equal(got, []string{"auth", "oauth_client_id", "revocation_endpoint", "token_endpoint"}) {
		t.Errorf("columns after the Down: %v", got)
	}
}
