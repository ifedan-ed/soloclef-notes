package schema_test

import (
	"context"
	"slices"
	"testing"

	schema "git.danvics.com/danvics/soloclef/soloclef_schema"
)

// hearthConnectionName is 00039, which renames the file connection made
// under its old default name to "Hearth (WebDAV) connection".
const hearthConnectionName = 39

// Migration 39 renames only file connections still called by the old
// default "Nextcloud": a name the person chose stays, and so does a
// connection of another type that happens to be called "Nextcloud".
// Rolled back, the old default comes back on those rows alone.
func TestTheFileConnectionIsCalledHearth(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	const ada = "11111111-1111-4111-8111-111111111111"
	before := versionBefore(t, hearthConnectionName)
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back to %d: %v", before, err)
	}
	exec(t, pool, `INSERT INTO "user" (id, email) VALUES ($1, 'a@example.test')`, ada)
	exec(t, pool, `INSERT INTO search_source_connectors (id, user_id, name, connector_type, config) VALUES
		(1, $1, 'Nextcloud', 'NEXTCLOUD_CONNECTOR', '{}'),
		(2, $1, 'My cloud', 'NEXTCLOUD_CONNECTOR', '{}'),
		(3, $1, 'Nextcloud', 'MCP_CONNECTOR', '{}')`, ada)

	if _, err := schema.UpTo(ctx, pool, hearthConnectionName, testKeys); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	names := column[string](t, pool, `SELECT name FROM search_source_connectors ORDER BY id`)
	if !slices.Equal(names, []string{"Hearth (WebDAV) connection", "My cloud", "Nextcloud"}) {
		t.Errorf("names after the migration: %v", names)
	}
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back %d: %v", hearthConnectionName, err)
	}
	names = column[string](t, pool, `SELECT name FROM search_source_connectors ORDER BY id`)
	if !slices.Equal(names, []string{"Nextcloud", "My cloud", "Nextcloud"}) {
		t.Errorf("names rolled back: %v", names)
	}
}
