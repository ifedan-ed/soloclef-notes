package schema_test

import (
	"context"
	"slices"
	"testing"

	schema "git.danvics.com/danvics/soloclef/soloclef_schema"
)

// browserbaseConnections is 00033, which lets an account keep its own
// Browserbase account beside its Exa and Tavily keys.
const browserbaseConnections = 33

// An Exa row made before 00033 is unchanged by it; a Browserbase row needs
// its project, and only a Browserbase row may have one. The Down removes
// the Browserbase rows and the column.
func TestBrowserbaseConnectionsKeepTheirProject(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	before := versionBefore(t, browserbaseConnections)
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back to %d: %v", before, err)
	}
	exec(t, pool, `
INSERT INTO "user" (id, email) VALUES ('11111111-1111-4111-8111-111111111111', 'a@example.test');
INSERT INTO web_search_connections (user_id, provider, api_key, key_mask) VALUES
 ('11111111-1111-4111-8111-111111111111', 'exa', 'sealed', '••••1234');`)
	if _, err := schema.UpTo(ctx, pool, browserbaseConnections, testKeys); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	exec(t, pool, `INSERT INTO web_search_connections (user_id, provider, api_key, key_mask, project_id) VALUES
 ('11111111-1111-4111-8111-111111111111', 'browserbase', 'sealed', '••••abcd', 'proj-1')`)
	refused(t, pool, "ck_web_search_connections_project", `UPDATE web_search_connections SET project_id = NULL WHERE provider = 'browserbase'`)
	refused(t, pool, "ck_web_search_connections_project", `UPDATE web_search_connections SET project_id = 'p' WHERE provider = 'exa'`)
	sql := func(statement string) []string { return column[string](t, pool, statement) }
	if got := sql(`SELECT provider || ' ' || coalesce(project_id, '-') FROM web_search_connections ORDER BY provider`); !slices.Equal(got, []string{"browserbase proj-1", "exa -"}) {
		t.Errorf("rows after the Up: %v", got)
	}
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back again: %v", err)
	}
	if got := sql(`SELECT provider FROM web_search_connections ORDER BY provider`); !slices.Equal(got, []string{"exa"}) {
		t.Errorf("rows after the Down: %v", got)
	}
}
