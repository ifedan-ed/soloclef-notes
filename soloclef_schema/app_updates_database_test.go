package schema_test

import (
	"context"
	"strings"
	"testing"

	schema "git.danvics.com/danvics/soloclef/soloclef_schema"
)

// appUpdates is 00038: the phone app's over-the-air updates, served by the
// API itself instead of Expo's service.
const appUpdates = 38

// The Up makes the four tables and holds a row to the shapes the protocol
// allows (an asset's key is a SHA-256 in base64url; a platform is ios or
// android; a kind is update or rollback). A file in use by an update cannot
// be deleted from under it, and deleting the update takes its file list
// with it. Rolled back, the tables are gone, and they come back again.
func TestAppUpdatesEnterAndLeaveTheSchema(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	before := versionBeneath(t, appUpdates)
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back to %d: %v", before, err)
	}
	if _, err := schema.UpTo(ctx, pool, appUpdates, testKeys); err != nil {
		t.Fatalf("migrating: %v", err)
	}

	hash := strings.Repeat("A", 43)
	const update = "0193a3c4-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
	asset := `INSERT INTO app_update_assets (hash, content_type, size, body, body_gzip, body_br) VALUES ($1, 'image/png', 1, 'x', 'x', 'x')`
	exec(t, pool, asset, hash)
	refused(t, pool, "app_update_assets_hash_check", asset, "not-a-hash")
	row := `INSERT INTO app_updates (id, channel, platform, runtime_version, kind, body, signature) VALUES ($1, $2, $3, 'rt', $4, '{}', 'sig')`
	exec(t, pool, row, update, "production", "ios", "update")
	refused(t, pool, "app_updates_platform_check", row, "0193a3c4-5e6f-4a8b-9c0d-000000000001", "production", "web", "update")
	refused(t, pool, "app_updates_kind_check", row, "0193a3c4-5e6f-4a8b-9c0d-000000000002", "production", "ios", "nothing")
	refused(t, pool, "app_updates_channel_check", row, "0193a3c4-5e6f-4a8b-9c0d-000000000003", "Production", "ios", "update")
	exec(t, pool, `INSERT INTO app_update_files (update_id, hash) VALUES ($1, $2)`, update, hash)
	refused(t, pool, "app_update_files_hash_fkey", `DELETE FROM app_update_assets WHERE hash = $1`, hash)
	exec(t, pool, `DELETE FROM app_updates WHERE id = $1`, update)
	if files := column[string](t, pool, `SELECT hash FROM app_update_files`); len(files) != 0 {
		t.Errorf("deleting the update left its file list: %v", files)
	}

	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back %d: %v", appUpdates, err)
	}
	if tables := column[string](t, pool, `SELECT tablename::text FROM pg_tables WHERE tablename LIKE 'app_update%'`); len(tables) != 0 {
		t.Errorf("rolled back, still there: %v", tables)
	}
	if _, err := schema.Migrate(ctx, pool, testKeys); err != nil {
		t.Fatalf("migrating again: %v", err)
	}
}
