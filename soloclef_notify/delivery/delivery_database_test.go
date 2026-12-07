package delivery_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"git.danvics.com/danvics/soloclef/soloclef_celery/celery"

	"git.danvics.com/danvics/soloclef/soloclef_notify/apns"
	"git.danvics.com/danvics/soloclef/soloclef_notify/apns/apnstest"
	"git.danvics.com/danvics/soloclef/soloclef_notify/delivery"
	"git.danvics.com/danvics/soloclef/soloclef_notify/fcm/fcmtest"
	"git.danvics.com/danvics/soloclef/soloclef_notify/internal/notifytest"
	"git.danvics.com/danvics/soloclef/soloclef_notify/livechange/livechangetest"
	"git.danvics.com/danvics/soloclef/soloclef_notify/notify"
)

// looking is a Presence of the accounts named in it.
type looking struct {
	mu    sync.Mutex
	users map[string]bool
	err   error
}

func (l *looking) Active(_ context.Context, userIDs []string, _ time.Time) (map[string]bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return nil, l.err
	}
	out := map[string]bool{}
	for _, id := range userIDs {
		out[id] = l.users[id]
	}
	return out, nil
}

type harness struct {
	pool      *pgxpool.Pool
	google    *fcmtest.Server
	apple     *apnstest.Server
	presence  *looking
	published *notifytest.Publisher
	jobs      *delivery.Jobs
	notifier  *notify.Notifier
	now       time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	pool := notifytest.Open(t)
	google := fcmtest.New(t)
	apple := apnstest.New(t)
	h := &harness{pool: pool, google: google, apple: apple, presence: &looking{users: map[string]bool{}}, published: &notifytest.Publisher{},
		now: time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h.jobs = &delivery.Jobs{
		Database: pool,
		Sending: delivery.Sending{
			FCM:  google.Client(t, log),
			APNs: apple.Client(t, log), APNsEnvironment: apns.Production,
			Origin: "https://notes.example.com",
		},
		Presence:  h.presence,
		Publisher: h.published,
		Timing:    delivery.Timing{Attempts: 3, Backoff: 30 * time.Second},
		Log:       log,
		Now:       func() time.Time { return h.now },
	}
	if err := h.jobs.Check(); err != nil {
		t.Fatal(err)
	}
	h.notifier = &notify.Notifier{Database: pool, Publisher: h.published, Changes: &livechangetest.Recorder{}, Log: log, Now: func() time.Time { return h.now }}
	return h
}

// fcmToken is an FCM registration token in the shape Google hands one over.
func fcmToken(name string) string {
	return name + ":APA91b" + strings.Repeat("Hk_-3", 30)
}

// phone registers an Android phone's FCM token for the account under a
// sign-in that is live, or one that was signed out.
func (h *harness) phone(t *testing.T, userID, token string, live bool) {
	t.Helper()
	h.device(t, userID, token, "fcm", "", live)
}

// iphone registers an APNs token of the environment for the account under
// a live sign-in, and answers the device's id.
func (h *harness) iphone(t *testing.T, userID, token, environment string) int64 {
	t.Helper()
	h.device(t, userID, token, "apns", environment, true)
	return notifytest.Int64(t, h.pool, `SELECT id FROM push_devices WHERE token = $1`, token)
}

func (h *harness) device(t *testing.T, userID, token, kind, environment string, live bool) {
	t.Helper()
	revoked := "NULL"
	if !live {
		revoked = "now()"
	}
	family := fmt.Sprintf("%08x-0000-4000-8000-%012x", time.Now().UnixNano()&0xffffffff, time.Now().UnixNano()&0xffffffffffff)
	notifytest.Exec(t, h.pool, fmt.Sprintf(`
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at, revoked_at, family_id)
		VALUES ($1::uuid, md5(random()::text), now() + interval '30 days', %s, $2::uuid)`, revoked), userID, family)
	notifytest.Exec(t, h.pool, `
		INSERT INTO push_devices (user_id, token, kind, apns_environment, platform, session_family_id)
		VALUES ($1::uuid, $2, $3::text, nullif($4, ''), CASE WHEN $3::text = 'fcm' THEN 'android' ELSE 'ios' END, $5::uuid)`, userID, token, kind, environment, family)
}

// studioRow writes a ready Studio output's row through the notifier, as
// the API's runner does, and answers its id.
func (h *harness) studioRow(t *testing.T, userID string) int64 {
	t.Helper()
	job := notifytest.Int64(t, h.pool, `
		INSERT INTO deliverable_jobs (user_id, kind, title, tool_call_id, status)
		VALUES ($1::uuid, 'video', 'Lecture', md5(random()::text), 'ready') RETURNING id`, userID)
	if err := h.notifier.StudioFinished(context.Background(), notify.StudioRun{UserID: userID, JobID: job}); err != nil {
		t.Fatal(err)
	}
	return notifytest.Int64(t, h.pool, `SELECT max(id) FROM notifications WHERE user_id = $1::uuid`, userID)
}

func deliverMessage(ids []int64, attempt int) *celery.Message {
	list := make([]any, len(ids))
	for i, id := range ids {
		list[i] = float64(id)
	}
	return &celery.Message{Task: notify.DeliverTask, Args: []any{list}, Retries: attempt}
}

// A row's push goes to every live phone of its owner and to no signed-out
// one, says only the generic title, the notebook at most and the path, and
// carries the unread count as the badge, in the data-only shape the app
// presents on Android.
func TestARowIsPushedToTheOwnersLivePhones(t *testing.T) {
	h := newHarness(t)
	user := notifytest.Account(t, h.pool)
	live1, live2, signedOut := fcmToken("live-1"), fcmToken("live-2"), fcmToken("signed-out")
	h.phone(t, user, live1, true)
	h.phone(t, user, live2, true)
	h.phone(t, user, signedOut, false)
	id := h.studioRow(t, user)

	if err := h.jobs.Deliver(context.Background(), deliverMessage([]int64{id}, 0)); err != nil {
		t.Fatal(err)
	}
	sent := h.google.Pushes()
	if len(sent) != 2 {
		t.Fatalf("sent %d messages: %+v", len(sent), sent)
	}
	for _, push := range sent {
		if push.Token == signedOut {
			t.Error("a signed-out phone was pushed")
		}
		if push.Data["title"] != "Video ready" || push.Data["message"] != "" || push.Data["channelId"] != "soloclef" || push.Data["badge"] != "1" {
			t.Errorf("data = %+v", push.Data)
		}
		var data map[string]any
		if err := json.Unmarshal([]byte(push.Data["body"]), &data); err != nil ||
			data["path"] != "/inbox" || data["kind"] != "output" || data["v"] != float64(1) || data["server"] != "https://notes.example.com" {
			t.Errorf("body = %q", push.Data["body"])
		}
		if push.Android.Priority != "HIGH" || push.Android.TTL != "86400s" {
			t.Errorf("android = %+v", push.Android)
		}
	}
}

// The badge is the inbox's own unread number: an unread row of a type no
// inbox tab lists (one an older version wrote) is not counted, so the icon
// never shows more than the app's Inbox tab, which the person can read down
// to zero. Before, the push counted every unread row and the app only the
// Status tab's, and the icon kept a number nothing in the app could clear.
func TestTheBadgeCountsOnlyTheInboxsTypes(t *testing.T) {
	h := newHarness(t)
	user := notifytest.Account(t, h.pool)
	token := fcmToken("badge")
	h.phone(t, user, token, true)
	notifytest.Exec(t, h.pool, `
		INSERT INTO notifications (user_id, type, title, message, read, metadata)
		VALUES ($1::uuid, 'announcement', 'Old', 'An older version wrote this', false, '{}')`, user)
	id := h.studioRow(t, user)

	if err := h.jobs.Deliver(context.Background(), deliverMessage([]int64{id}, 0)); err != nil {
		t.Fatal(err)
	}
	sent := h.google.Pushes()
	if len(sent) != 1 || sent[0].Data["badge"] != "1" {
		t.Fatalf("pushes = %+v, want one with badge 1 (the Studio row, not the stray one)", sent)
	}
}

// Each reason a push is held back holds it: a kind switched off, quiet
// hours, the person looking at Soloclef, and a row already read. The row
// stays in the inbox in every case.
func TestEachReasonToStaySilentIsObeyed(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, h *harness, user string, id int64)
	}{
		{"switched off", func(t *testing.T, h *harness, user string, _ int64) {
			notifytest.Exec(t, h.pool, `INSERT INTO push_preferences (user_id, choices) VALUES ($1::uuid, '{"output": false}')`, user)
		}},
		{"quiet hours", func(t *testing.T, h *harness, user string, _ int64) {
			// 12:00 UTC is 13:00 in Lagos, inside 12:30-14:00.
			notifytest.Exec(t, h.pool, `
				INSERT INTO push_preferences (user_id, choices, quiet_start_minute, quiet_end_minute, time_zone)
				VALUES ($1::uuid, '{}', 750, 840, 'Africa/Lagos')`, user)
		}},
		{"looking at Soloclef", func(_ *testing.T, h *harness, user string, _ int64) { h.presence.users[user] = true }},
		{"already read", func(t *testing.T, h *harness, _ string, id int64) {
			notifytest.Exec(t, h.pool, `UPDATE notifications SET read = true WHERE id = $1`, id)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			user := notifytest.Account(t, h.pool)
			h.phone(t, user, fcmToken("p-"+user[:8]), true)
			id := h.studioRow(t, user)
			c.setup(t, h, user, id)
			if err := h.jobs.Deliver(context.Background(), deliverMessage([]int64{id}, 0)); err != nil {
				t.Fatal(err)
			}
			if sent := h.google.Pushes(); len(sent) != 0 {
				t.Errorf("pushed: %+v", sent)
			}
		})
	}
}

// Outside quiet hours, with another kind switched off, the push goes.
func TestQuietHoursOutsideTheirSpanLetThePushThrough(t *testing.T) {
	h := newHarness(t)
	user := notifytest.Account(t, h.pool)
	h.phone(t, user, fcmToken("q-"+user[:8]), true)
	notifytest.Exec(t, h.pool, `
		INSERT INTO push_preferences (user_id, choices, quiet_start_minute, quiet_end_minute, time_zone)
		VALUES ($1::uuid, '{"source": false}', 1320, 420, 'Africa/Lagos')`, user)
	id := h.studioRow(t, user)
	if err := h.jobs.Deliver(context.Background(), deliverMessage([]int64{id}, 0)); err != nil {
		t.Fatal(err)
	}
	if sent := h.google.Pushes(); len(sent) != 1 {
		t.Errorf("sent %d", len(sent))
	}
}

// FCM answering UNREGISTERED, or INVALID_ARGUMENT about the token, deletes
// that phone at once; an INVALID_ARGUMENT about the message keeps it, and so
// does one phone's failure the others' pushes.
func TestAPhoneThatIsGoneIsForgotten(t *testing.T) {
	h := newHarness(t)
	user := notifytest.Account(t, h.pool)
	gone, invalid, kept := fcmToken("gone-"+user[:8]), fcmToken("invalid-"+user[:8]), fcmToken("kept-"+user[:8])
	h.phone(t, user, gone, true)
	h.phone(t, user, invalid, true)
	h.phone(t, user, kept, true)
	h.google.Answer(gone, fcmtest.Answer{Status: http.StatusNotFound, Code: "UNREGISTERED", Message: "Requested entity was not found."})
	h.google.Answer(invalid, fcmtest.Answer{Status: http.StatusBadRequest, Code: "INVALID_ARGUMENT", Message: "Invalid value", TokenField: true})
	h.google.Answer(kept, fcmtest.Answer{Status: http.StatusBadRequest, Code: "INVALID_ARGUMENT", Message: "Invalid value at 'message.data'"})
	if err := h.jobs.Deliver(context.Background(), deliverMessage([]int64{h.studioRow(t, user)}, 0)); err != nil {
		t.Fatal(err)
	}
	left := notifytest.Int64(t, h.pool, `SELECT count(*) FROM push_devices WHERE token = ANY ($1::text[])`, []string{gone, invalid})
	if left != 0 {
		t.Errorf("%d phones FCM called gone are still registered", left)
	}
	if n := notifytest.Int64(t, h.pool, `SELECT count(*) FROM push_devices WHERE token = $1`, kept); n != 1 {
		t.Error("a phone was forgotten for a refusal of the message, not of its token")
	}
}

// A request the service did not take is retried from the queue with a
// doubling wait, and given up on after the last attempt.
func TestATransientFailureIsRetriedFromTheQueue(t *testing.T) {
	h := newHarness(t)
	user := notifytest.Account(t, h.pool)
	phone := fcmToken("r-" + user[:8])
	h.phone(t, user, phone, true)
	id := h.studioRow(t, user)
	before := len(h.published.Messages())

	unavailable := fcmtest.Answer{Status: http.StatusServiceUnavailable, Code: "UNAVAILABLE", Message: "The service is unavailable."}
	h.google.Answer(phone, unavailable)
	if err := h.jobs.Deliver(context.Background(), deliverMessage([]int64{id}, 1)); err != nil {
		t.Fatal(err)
	}
	retries := h.published.Messages()[before:]
	if len(retries) != 1 || retries[0].Task != notify.DeliverTask || retries[0].Retries != 2 || retries[0].Countdown != time.Minute {
		t.Fatalf("retry = %+v", retries)
	}
	h.google.Answer(phone, unavailable)
	if err := h.jobs.Deliver(context.Background(), deliverMessage([]int64{id}, 2)); err != nil {
		t.Fatal(err)
	}
	if len(h.published.Messages()) != before+1 {
		t.Error("a push was retried after its last attempt")
	}
	// Presence that cannot be read is retried too, not guessed.
	h.presence.err = errors.New("valkey down")
	pushed := len(h.google.Pushes())
	if err := h.jobs.Deliver(context.Background(), deliverMessage([]int64{id}, 0)); err != nil {
		t.Fatal(err)
	}
	if got := h.published.Messages(); len(got) != before+2 || got[len(got)-1].Retries != 1 || len(h.google.Pushes()) != pushed {
		t.Errorf("presence failure: %+v", got[before:])
	}
}
