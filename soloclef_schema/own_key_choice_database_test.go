package schema_test

import (
	"context"
	"slices"
	"testing"

	schema "git.danvics.com/danvics/soloclef/soloclef_schema"
)

// ownKeyChoice is 00034, which keeps an account's choice of its own key or
// the server's on the row of its own key.
const ownKeyChoice = 34

// A key stored before 00034 is the one chosen; afterwards every row must
// name one of the two choices, and the column has no default. The Down
// keeps the keys and drops the choice.
func TestOwnKeysChooseThemselvesAndChoicesAreExact(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	before := versionBefore(t, ownKeyChoice)
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back to %d: %v", before, err)
	}
	exec(t, pool, `
INSERT INTO "user" (id, email) VALUES ('11111111-1111-4111-8111-111111111111', 'a@example.test');
INSERT INTO web_search_connections (user_id, provider, api_key, key_mask) VALUES
 ('11111111-1111-4111-8111-111111111111', 'exa', 'sealed', '••••1234');`)
	if _, err := schema.UpTo(ctx, pool, ownKeyChoice, testKeys); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	if got := column[string](t, pool, `SELECT provider || ' ' || uses FROM web_search_connections`); !slices.Equal(got, []string{"exa own"}) {
		t.Errorf("rows after the Up: %v", got)
	}
	refused(t, pool, "ck_web_search_connections_uses", `UPDATE web_search_connections SET uses = 'user'`)
	// No default: a row that does not say which key it chooses is refused.
	refused(t, pool, "uses", `INSERT INTO web_search_connections (user_id, provider, api_key, key_mask)
		VALUES ('11111111-1111-4111-8111-111111111111', 'tavily', 'sealed', '••••5678')`)
	exec(t, pool, `UPDATE web_search_connections SET uses = 'server'`)

	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back again: %v", err)
	}
	if got := column[string](t, pool, `SELECT provider FROM web_search_connections`); !slices.Equal(got, []string{"exa"}) {
		t.Errorf("rows after the Down: %v", got)
	}
}
