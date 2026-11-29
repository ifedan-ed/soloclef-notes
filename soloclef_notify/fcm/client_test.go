package fcm_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_notify/fcm"
	"git.danvics.com/danvics/soloclef/soloclef_notify/fcm/fcmtest"
	"git.danvics.com/danvics/soloclef/soloclef_notify/pushsend"
)

// token is an FCM registration token of the shape Google hands one over.
func token(name string) string {
	return name + ":APA91b" + strings.Repeat("Qz-_7", 30)
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// recording is a log whose lines a test can read.
type recording struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (r *recording) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.Write(p)
}

func (r *recording) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.String()
}

func message(to string) pushsend.Message {
	badge := 3
	return pushsend.Message{
		To: to, Title: "Your video is ready", Body: "Heart sounds",
		Data:  map[string]any{"kind": "output", "path": "/notebooks/4", "v": 1, "server": "https://notes.example"},
		Sound: "default", Badge: &badge, ChannelID: "soloclef", ThreadID: "output",
		CollapseID: "output:4", TTL: 24 * time.Hour,
	}
}

func send(t *testing.T, c *fcm.Client, messages ...pushsend.Message) []pushsend.Ticket {
	t.Helper()
	tickets, err := c.Send(context.Background(), messages)
	if err != nil {
		t.Fatal(err)
	}
	if len(tickets) != len(messages) {
		t.Fatalf("%d tickets for %d messages", len(tickets), len(messages))
	}
	return tickets
}

// A push goes as one data-only message in the keys expo-notifications
// presents on Android, with the app's data as JSON under "body" (where the
// app reads it on a tap, as on an iPhone), high priority, the TTL in
// seconds and the collapse key; accepted, it carries FCM's message name.
func TestAPushIsDataOnlyInTheShapeTheAppPresents(t *testing.T) {
	fake := fcmtest.New(t)
	tickets := send(t, fake.Client(t, quiet()), message(token("phone")))
	if !tickets[0].Accepted || !strings.HasPrefix(tickets[0].Reference, "projects/"+fcmtest.ProjectID+"/messages/") {
		t.Fatalf("ticket %+v", tickets[0])
	}
	pushes := fake.Pushes()
	if len(pushes) != 1 {
		t.Fatalf("%d pushes", len(pushes))
	}
	p := pushes[0]
	want := map[string]string{"title": "Your video is ready", "message": "Heart sounds", "channelId": "soloclef", "tag": "output:4", "badge": "3"}
	for key, value := range want {
		if p.Data[key] != value {
			t.Errorf("data[%s] = %q, want %q", key, p.Data[key], value)
		}
	}
	if _, has := p.Data["sound"]; has {
		t.Error(`"sound" is set: expo-notifications would look for a sound file of that name`)
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(p.Data["body"]), &data); err != nil || data["kind"] != "output" || data["path"] != "/notebooks/4" || data["server"] != "https://notes.example" {
		t.Errorf("body = %q", p.Data["body"])
	}
	if p.Android.Priority != "HIGH" || p.Android.TTL != "86400s" || p.Android.CollapseKey != "output:4" {
		t.Errorf("android %+v", p.Android)
	}
}

// One access token serves every push until five minutes before it runs
// out; then one new one is asked for, by one request however many pushes
// are in flight.
func TestTheAccessTokenIsKeptUntilShortlyBeforeItEnds(t *testing.T) {
	fake := fcmtest.New(t)
	client := fake.Client(t, quiet())
	now := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	client.Now = func() time.Time { return now }

	batch := make([]pushsend.Message, 40)
	for i := range batch {
		batch[i] = message(token("p" + string(rune('a'+i%26)) + string(rune('a'+i/26))))
	}
	for _, ticket := range send(t, client, batch...) {
		if !ticket.Accepted {
			t.Fatalf("ticket %+v", ticket)
		}
	}
	if n := fake.Grants(); n != 1 {
		t.Fatalf("%d access tokens for one batch, want 1", n)
	}
	now = now.Add(54 * time.Minute)
	send(t, client, message(token("later")))
	if n := fake.Grants(); n != 1 {
		t.Fatalf("a new token %d minutes in; the first was good for an hour", 54)
	}
	now = now.Add(2 * time.Minute) // 56 minutes: within five of the end
	send(t, client, message(token("renewed")))
	if n := fake.Grants(); n != 2 {
		t.Fatalf("%d access tokens after the first neared its end, want 2", n)
	}
	pushes := fake.Pushes()
	if pushes[len(pushes)-1].Access == pushes[0].Access {
		t.Error("the renewed push went with the old access token")
	}
}

// FCM refusing the access token (Google revoked it) drops it: a new one is
// asked for and the push sent again at once, and that one is kept for the
// next pushes.
func TestARefusedAccessTokenIsReplacedAndThePushSentAgain(t *testing.T) {
	fake := fcmtest.New(t)
	client := fake.Client(t, quiet())
	send(t, client, message(token("first")))
	fake.RevokeAccess()
	tickets := send(t, client, message(token("second")))
	if !tickets[0].Accepted {
		t.Fatalf("ticket %+v", tickets[0])
	}
	if n := fake.Grants(); n != 2 {
		t.Fatalf("%d grants, want 2", n)
	}
	send(t, client, message(token("third")))
	if n := fake.Grants(); n != 2 {
		t.Errorf("the replacement token was not kept: %d grants", n)
	}
}

// Google's answers as decisions: a token FCM says is unregistered, or a
// token it calls invalid, is gone; an INVALID_ARGUMENT about the message is
// not the phone's fault and keeps its token; 429 and 5xx are tried again;
// a refusal of this server's account is logged once and keeps the tokens.
func TestFCMsAnswersAreDecisions(t *testing.T) {
	logs := &recording{}
	fake := fcmtest.New(t)
	client := fake.Client(t, slog.New(slog.NewTextHandler(logs, nil)))
	cases := []struct {
		why    string
		answer fcmtest.Answer
		gone   bool
		retry  bool
		code   string
	}{
		{"unregistered", fcmtest.Answer{Status: 404, Code: "UNREGISTERED", Message: "Requested entity was not found."}, true, false, "UNREGISTERED"},
		{"invalid token (field)", fcmtest.Answer{Status: 400, Code: "INVALID_ARGUMENT", Message: "Invalid value", TokenField: true}, true, false, "INVALID_ARGUMENT"},
		{"invalid token (sentence)", fcmtest.Answer{Status: 400, Code: "INVALID_ARGUMENT", Message: "The registration token is not a valid FCM registration token"}, true, false, "INVALID_ARGUMENT"},
		{"invalid message", fcmtest.Answer{Status: 400, Code: "INVALID_ARGUMENT", Message: "Invalid value at 'message.android.ttl'"}, false, false, "INVALID_ARGUMENT"},
		{"quota", fcmtest.Answer{Status: 429, Code: "QUOTA_EXCEEDED", Message: "Quota exceeded"}, false, true, "QUOTA_EXCEEDED"},
		{"unavailable", fcmtest.Answer{Status: 503, Code: "UNAVAILABLE", Message: "The service is unavailable."}, false, true, "UNAVAILABLE"},
		{"internal", fcmtest.Answer{Status: 500, Code: "INTERNAL", Message: "Internal error"}, false, true, "INTERNAL"},
		{"sender mismatch", fcmtest.Answer{Status: 403, Code: "SENDER_ID_MISMATCH", Message: "SenderId mismatch"}, false, false, "SENDER_ID_MISMATCH"},
		{"third party", fcmtest.Answer{Status: 401, Code: "THIRD_PARTY_AUTH_ERROR", Message: "APNs certificate"}, false, false, "UNAUTHENTICATED"},
	}
	for _, c := range cases {
		to := token(strings.NewReplacer(" ", "-", "(", "", ")", "").Replace(c.why))
		// A 401 is answered twice: the client asks for a new access token
		// and tries once more before it gives up.
		fake.Answer(to, c.answer, c.answer)
		got := send(t, client, message(to))[0]
		if got.Accepted || got.Gone != c.gone || got.Retry != c.retry || got.Error != c.code {
			t.Errorf("%s: %+v", c.why, got)
		}
	}
	if n := strings.Count(logs.String(), "refused this server's FCM service account"); n != 2 {
		t.Errorf("the account's refusals were logged %d times, want once a batch (2)\n%s", n, logs)
	}
}

// A stored token that is not an FCM token is never sent: it is gone.
func TestATokenOfAnotherShapeIsGoneUnsent(t *testing.T) {
	fake := fcmtest.New(t)
	for _, bad := range []string{"ExponentPushToken[abc]", "short", strings.Repeat("a", 1025), "has space:" + strings.Repeat("a", 30)} {
		got := send(t, fake.Client(t, quiet()), message(bad))[0]
		if !got.Gone {
			t.Errorf("%.30q: %+v", bad, got)
		}
	}
	if len(fake.Pushes()) != 0 || fake.Grants() != 0 {
		t.Error("a token of another shape reached Google")
	}
}

// Google's token service down is a moment to wait out (the pushes are
// tried again); it refusing the account is a setting to fix, logged once.
func TestTheTokenServiceFailingIsRetriedOrNamedAsTheAccount(t *testing.T) {
	logs := &recording{}
	fake := fcmtest.New(t)
	client := fake.Client(t, slog.New(slog.NewTextHandler(logs, nil)))
	fake.FailTokens(http.StatusServiceUnavailable)
	if got := send(t, client, message(token("down")))[0]; !got.Retry {
		t.Errorf("token service down: %+v", got)
	}
	fake.FailTokens(http.StatusBadRequest, http.StatusBadRequest)
	tickets := send(t, client, message(token("a")), message(token("b")))
	for _, got := range tickets {
		if got.Retry || got.Gone || got.Error != "ACCESS_TOKEN" {
			t.Errorf("account refused: %+v", got)
		}
	}
	if n := strings.Count(logs.String(), "refused this server's FCM service account"); n != 1 {
		t.Errorf("logged %d times", n)
	}
	if strings.Contains(logs.String(), "PRIVATE KEY") {
		t.Error("the log carries the key")
	}
	if got := send(t, client, message(token("back")))[0]; !got.Accepted {
		t.Errorf("after the token service came back: %+v", got)
	}
}

// Data over FCM's 4 KB is refused here, not sent to be refused.
func TestAPushTooLargeIsNotSent(t *testing.T) {
	fake := fcmtest.New(t)
	m := message(token("big"))
	m.Body = strings.Repeat("x", 5000)
	if got := send(t, fake.Client(t, quiet()), m)[0]; got.Accepted || got.Gone || got.Retry || got.Error != "PayloadTooLarge" {
		t.Errorf("%+v", got)
	}
	if len(fake.Pushes()) != 0 {
		t.Error("it was sent")
	}
}

func TestABatchOverTheLimitIsRefused(t *testing.T) {
	fake := fcmtest.New(t)
	if _, err := fake.Client(t, quiet()).Send(context.Background(), make([]pushsend.Message, pushsend.MaxBatch+1)); err == nil {
		t.Fatal("a batch over the limit was taken")
	}
}

// The key file is read for what sending needs, and every refusal names the
// field, never a value (the file holds a private key).
func TestTheServiceAccountFileIsCheckedWithoutShowingIt(t *testing.T) {
	fake := fcmtest.New(t)
	good := fake.KeyFile(t)
	account, err := fcm.ParseAccount(good)
	if err != nil || account.ProjectID != fcmtest.ProjectID || account.ClientEmail != fcmtest.ClientEmail {
		t.Fatalf("%+v %v", account, err)
	}
	var fields map[string]string
	_ = json.Unmarshal(good, &fields)
	change := func(key, value string) []byte {
		copied := map[string]string{}
		for k, v := range fields {
			copied[k] = v
		}
		if value == "" {
			delete(copied, key)
		} else {
			copied[key] = value
		}
		raw, _ := json.Marshal(copied)
		return raw
	}
	for _, c := range []struct {
		why  string
		raw  []byte
		says string
	}{
		{"not JSON", []byte("AuthKey"), "not JSON"},
		{"another kind of key", change("type", "authorized_user"), "service_account"},
		{"no project", change("project_id", ""), "project_id"},
		{"no address", change("client_email", ""), "client_email"},
		{"no key", change("private_key", ""), "private_key"},
		{"a key that is not PEM", change("private_key", "secret-material-xyz"), "private_key is not a PEM"},
	} {
		_, err := fcm.ParseAccount(c.raw)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", c.why, err)
			continue
		}
		if strings.Contains(err.Error(), "secret-material") || strings.Contains(err.Error(), "BEGIN") {
			t.Errorf("%s: the error shows the key: %v", c.why, err)
		}
	}
}

func TestValidToken(t *testing.T) {
	for token, want := range map[string]bool{
		token("x"): true, "fGx3:" + strings.Repeat("A", 15): true,
		"ExponentPushToken[x]": false, "": false, "a:b": false, strings.Repeat("a", 1025): false,
	} {
		if fcm.ValidToken(token) != want {
			t.Errorf("%.20q: %v", token, !want)
		}
	}
}
