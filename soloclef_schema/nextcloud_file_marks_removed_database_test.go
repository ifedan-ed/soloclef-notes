package schema_test

import (
	"context"
	"slices"
	"testing"

	schema "git.danvics.com/danvics/soloclef/soloclef_schema"
)

// nextcloudFileChangesAlwaysAsk is 00035, which removed the "ask first"
// marks on the chat's two Nextcloud file changes.
const nextcloudFileChangesAlwaysAsk = 35

// Migration 35 removes the chat's own marks on creating and binning a
// Nextcloud file, and only those: the reading tools' marks and a connected
// app's tool of the same name are kept. Rolled back, nothing comes back.
func TestNextcloudFileChangeMarksAreRemoved(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	const ada = "11111111-1111-4111-8111-111111111111"
	before := versionBefore(t, nextcloudFileChangesAlwaysAsk)
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back to %d: %v", before, err)
	}
	exec(t, pool, `INSERT INTO "user" (id, email) VALUES ($1, 'a@example.test')`, ada)
	exec(t, pool, `INSERT INTO search_source_connectors (id, user_id, name, connector_type, config) VALUES
		(7, $1, 'Files app', 'MCP_CONNECTOR', '{"cached_tools": {"tools": [{"name": "create_nextcloud_file"}]}}')`, ada)
	exec(t, pool, `INSERT INTO agent_ask_first_tools (user_id, connector_id, tool) VALUES
		($1, NULL, 'create_nextcloud_file'), ($1, NULL, 'trash_nextcloud_file'),
		($1, NULL, 'read_nextcloud_file'), ($1, 7, 'create_nextcloud_file')`, ada)

	if _, err := schema.UpTo(ctx, pool, nextcloudFileChangesAlwaysAsk, testKeys); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	left := column[string](t, pool, `SELECT coalesce(connector_id::text, 'chat') || '/' || tool FROM agent_ask_first_tools ORDER BY 1`)
	if !slices.Equal(left, []string{"7/create_nextcloud_file", "chat/read_nextcloud_file"}) {
		t.Errorf("the marks left are %v", left)
	}
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back %d: %v", nextcloudFileChangesAlwaysAsk, err)
	}
	if kept := column[int64](t, pool, `SELECT count(*) FROM agent_ask_first_tools`); kept[0] != 2 {
		t.Errorf("rolled back, %d marks", kept[0])
	}
}
