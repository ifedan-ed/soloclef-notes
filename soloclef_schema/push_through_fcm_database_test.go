package schema_test

import (
	"context"
	"strings"
	"testing"

	schema "git.danvics.com/danvics/soloclef/soloclef_schema"
)

// pushThroughFCM is 00037: Android phones pushed through Google's FCM
// directly, Expo's tokens and tickets gone.
const pushThroughFCM = 37

// The Up deletes every Expo row (those phones register their FCM token on
// the new build's next start) and keeps the APNs ones; from then on a row is
// 'apns' with an environment or 'fcm' with none, and a token as long as an
// FCM token may grow fits. push_tickets is gone. Rolled back, the FCM rows
// go (the old code would hand them to Expo) and the old shape is back.
func TestAndroidPhonesMoveFromExpoTokensToFCM(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	const user = "33333333-3333-4333-8333-333333333333"
	apnsToken := strings.Repeat("ef", 32)
	before := versionBeneath(t, pushThroughFCM)
	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back to %d: %v", before, err)
	}
	exec(t, pool, `INSERT INTO "user" (id, email) VALUES ($1, 'fcm@example.test')`, user)
	exec(t, pool, `INSERT INTO push_devices (user_id, token, kind, apns_environment, platform) VALUES
 ($1, 'ExponentPushToken[android]', 'expo', NULL, 'android'),
 ($1, 'ExponentPushToken[old-iphone]', 'expo', NULL, 'ios'),
 ($1, $2, 'apns', 'production', 'ios')`, user, apnsToken)
	exec(t, pool, `INSERT INTO push_tickets (ticket_id, token) VALUES ('t-1', 'ExponentPushToken[android]')`)

	if _, err := schema.UpTo(ctx, pool, pushThroughFCM, testKeys); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	if tokens := column[string](t, pool, `SELECT token FROM push_devices WHERE user_id = $1 ORDER BY token`, user); strings.Join(tokens, ",") != apnsToken {
		t.Errorf("after the move the rows are %v; want the APNs one only", tokens)
	}
	if tables := column[string](t, pool, `SELECT tablename::text FROM pg_tables WHERE tablename = 'push_tickets'`); len(tables) != 0 {
		t.Error("push_tickets is still there")
	}
	insert := `INSERT INTO push_devices (user_id, token, kind, apns_environment, platform) VALUES ($1, $2, $3, $4, 'android')`
	refused(t, pool, "ck_push_devices_kind", insert, user, "expo-again", "expo", nil)
	refused(t, pool, "ck_push_devices_kind", insert, user, "fcm-with-env", "fcm", "production")
	long := strings.Repeat("a", 900) + ":" + strings.Repeat("b", 100)
	exec(t, pool, insert, user, long, "fcm", nil)

	if _, err := schema.DownTo(ctx, pool, before, testKeys); err != nil {
		t.Fatalf("rolling back %d: %v", pushThroughFCM, err)
	}
	// ::text: the column's type changed under the statement above, and a
	// prepared plan of the same text would be refused.
	if tokens := column[string](t, pool, `SELECT token::text FROM push_devices WHERE user_id = $1 ORDER BY token`, user); strings.Join(tokens, ",") != apnsToken {
		t.Errorf("rolled back, the rows are %v; want the APNs one only", tokens)
	}
	exec(t, pool, `INSERT INTO push_tickets (ticket_id, token) VALUES ('t-2', 'ExponentPushToken[x]')`)
	if _, err := schema.Migrate(ctx, pool, testKeys); err != nil {
		t.Fatalf("migrating again: %v", err)
	}
	exec(t, pool, `DELETE FROM "user" WHERE id = $1`, user)
}
