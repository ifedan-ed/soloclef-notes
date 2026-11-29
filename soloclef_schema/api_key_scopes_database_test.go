package schema_test

import (
	"context"
	"slices"
	"testing"

	schema "git.danvics.com/danvics/soloclef/soloclef_schema"
)

// apiKeyScopes is 00036, which gives every API key a level and the tool
// groups it may use.
const apiKeyScopes = 36

// A key made before 00036 keeps full access; afterwards a key must say what
// it may do, a read-only key cannot list the document-changing group, and
// an unknown group is refused. The Down keeps the keys.
func TestKeysMadeBeforeScopesKeepFullAccessAndScopesAreExact(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	before := versionBefore(t, apiKeyScopes)
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back to %d: %v", before, err)
	}
	exec(t, pool, `
INSERT INTO "user" (id, email) VALUES ('11111111-1111-4111-8111-111111111111', 'a@example.test');
INSERT INTO personal_access_tokens (user_id, token_hash, token_prefix, label) VALUES
 ('11111111-1111-4111-8111-111111111111', 'hash-old', 'sc_pat_old', 'Old');`)
	if _, err := schema.UpTo(ctx, pool, apiKeyScopes, testKeys); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	if got := column[string](t, pool, `SELECT label || ' ' || access || ' ' || cardinality(tools) FROM personal_access_tokens`); !slices.Equal(got, []string{"Old all 0"}) {
		t.Errorf("rows after the Up: %v", got)
	}

	insert := `INSERT INTO personal_access_tokens (user_id, token_hash, token_prefix, label, access, tools)
		VALUES ('11111111-1111-4111-8111-111111111111', $1, 'sc_pat_x', 'x', $2, $3)`
	// No default: a key that does not say what it may do is refused.
	refused(t, pool, "access", `INSERT INTO personal_access_tokens (user_id, token_hash, token_prefix, label)
		VALUES ('11111111-1111-4111-8111-111111111111', 'h0', 'sc_pat_x', 'x')`)
	refused(t, pool, "ck_personal_access_tokens_access", insert, "h1", "admin", []string{"pubmed"})
	refused(t, pool, "ck_personal_access_tokens_tools_known", insert, "h2", "read", []string{"chat"})
	refused(t, pool, "ck_personal_access_tokens_tools_fit", insert, "h3", "read", []string{"notes_search", "documents_write"})
	refused(t, pool, "ck_personal_access_tokens_tools_fit", insert, "h4", "read", []string{})
	refused(t, pool, "ck_personal_access_tokens_tools_fit", insert, "h5", "all", []string{"pubmed"})
	if _, err := pool.Exec(ctx, insert, "h6", "read", []string{"notes_search", "documents_read"}); err != nil {
		t.Fatalf("a read-only key: %v", err)
	}
	if _, err := pool.Exec(ctx, insert, "h7", "write", []string{"documents_read", "documents_write"}); err != nil {
		t.Fatalf("a read-and-write key: %v", err)
	}

	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back again: %v", err)
	}
	if got := column[string](t, pool, `SELECT token_hash FROM personal_access_tokens ORDER BY id`); !slices.Equal(got, []string{"hash-old", "h6", "h7"}) {
		t.Errorf("rows after the Down: %v", got)
	}
}
