package servererrors

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/getsentry/sentry-go"
)

// collector stands in for GlitchTip: it records every envelope it is sent.
type collector struct {
	server *httptest.Server
	mutex  sync.Mutex
	got    []sent
}

type sent struct {
	path, auth string
	body       string
}

func newCollector(t *testing.T) *collector {
	c := &collector{}
	c.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		c.mutex.Lock()
		c.got = append(c.got, sent{r.URL.Path, r.Header.Get("X-Sentry-Auth"), string(body)})
		c.mutex.Unlock()
	}))
	t.Cleanup(c.server.Close)
	return c
}

func (c *collector) dsn() string {
	return strings.Replace(c.server.URL, "http://", "http://serverkey@", 1) + "/16"
}

func (c *collector) received() []sent {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return append([]sent{}, c.got...)
}

func TestOffMeansNoReporterAndAnUntouchedLog(t *testing.T) {
	r, err := New(Settings{Enabled: false}, "api")
	if r != nil || err != nil {
		t.Fatal(r, err)
	}
	r.Flush() // nil-safe
	inner := slog.NewJSONHandler(io.Discard, nil)
	if LogHandler(inner, nil) != slog.Handler(inner) {
		t.Fatal("the log was wrapped with reporting off")
	}
}

func TestScrubLeavesNoPersonRequestOrSecret(t *testing.T) {
	event := sentry.NewEvent()
	event.User = sentry.User{ID: "42", Email: "ann@example.test", IPAddress: "192.0.2.1"}
	event.Request = &sentry.Request{URL: "https://notes.example.test/search?q=kids", Cookies: "session=s"}
	event.Message = "mail to ann@example.test failed"
	event.Exception = []sentry.Exception{{Type: "model call failed", Value: "POST https://proxy.example.test/v1/chat?key=K: key sc_pat_abcDEF123 refused"}}
	event.Contexts = map[string]sentry.Context{detailsContext: {"user_id": "u1", "job": "podcast", "note": "Bearer abc.def"}}
	event.Breadcrumbs = []*sentry.Breadcrumb{{Message: "to ann@example.test", Data: map[string]any{"url": "/x?q=1"}}}

	out := scrub(event)
	if !reflect.DeepEqual(out.User, sentry.User{}) || out.Request != nil {
		t.Fatalf("user or request kept: %+v %+v", out.User, out.Request)
	}
	all := out.Message + out.Exception[0].Value + out.Breadcrumbs[0].Message
	for _, gone := range []string{"ann@example.test", "key=K", "abcDEF123"} {
		if strings.Contains(all, gone) {
			t.Errorf("%q kept: %s", gone, all)
		}
	}
	details := out.Contexts[detailsContext]
	if _, ok := details["user_id"]; ok || details["job"] != "podcast" || details["note"] != "Bearer …" || out.Breadcrumbs[0].Data != nil {
		t.Fatalf("details: %v, crumb data %v", details, out.Breadcrumbs[0].Data)
	}
}

// An ERROR line becomes one report: titled by the log message, valued by its
// error, with where it was logged, its other details and none of the person's.
func TestAnErrorLineIsReported(t *testing.T) {
	c := newCollector(t)
	r, err := New(Settings{Enabled: true, DSN: c.dsn(), Environment: "staging"}, "worker")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(LogHandler(slog.NewJSONHandler(io.Discard, nil), r)).With("job", "podcast")
	log.Info("fine")
	log.Warn("the proxy is slow", "n", 1)
	log.WithGroup("turn").Error("the podcast failed", "request_id", "rid-1", "user_id", "u1",
		"error", errors.New("the voice refused ann@example.test"))
	r.Flush()

	got := c.received()
	if len(got) != 1 {
		t.Fatalf("%d reports, want 1", len(got))
	}
	if got[0].path != "/api/16/envelope/" || !strings.Contains(got[0].auth, "sentry_key=serverkey") {
		t.Fatalf("sent to %s with %q", got[0].path, got[0].auth)
	}
	for _, want := range []string{`"type":"the podcast failed"`, `"value":"the voice refused [email]"`, `"environment":"staging"`,
		`"component":"worker"`, `"job":"podcast"`, `"frames":[`, "TestAnErrorLineIsReported"} {
		if !strings.Contains(got[0].body, want) {
			t.Errorf("%s missing: %s", want, got[0].body)
		}
	}
	for _, gone := range []string{"ann@example.test", `"u1"`, "log/slog"} {
		if strings.Contains(got[0].body, gone) {
			t.Errorf("%s sent: %s", gone, got[0].body)
		}
	}
}

// A request's panic, recovered and logged at ERROR with "panic" and "stack",
// is reported with the frames of where it panicked and without the text stack.
func TestARecoveredPanicIsReportedWithWhereItHappened(t *testing.T) {
	c := newCollector(t)
	r, _ := New(Settings{Enabled: true, DSN: c.dsn(), Environment: "production"}, "api")
	log := slog.New(LogHandler(slog.NewJSONHandler(io.Discard, nil), r))
	func() {
		defer func() {
			if p := recover(); p != nil {
				log.Error("a request panicked", "panic", p, "stack", "goroutine 1 [running]: ...")
			}
		}()
		panicHere()
	}()
	r.Flush()
	got := c.received()
	if len(got) != 1 {
		t.Fatalf("%d reports, want 1", len(got))
	}
	if body := got[0].body; !strings.Contains(body, `"value":"nil map"`) || !strings.Contains(body, "panicHere") || strings.Contains(body, "goroutine 1") {
		t.Fatalf("%s", body)
	}
}

func panicHere() { panic("nil map") }

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "dsn")
	if err := os.WriteFile(good, []byte("https://k@errors.example.test/16\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad")
	_ = os.WriteFile(bad, []byte("not a dsn"), 0o600)
	env := func(values map[string]string) func(string) string {
		return func(name string) string { return values[name] }
	}

	off, err := LoadSettings(env(map[string]string{"W_ERROR_REPORTS_ENABLED": "false", "W_ERROR_REPORTS_SERVER_DSN_FILE": "/nowhere"}), "W_")
	if err != nil || off.Enabled {
		t.Fatalf("off: %+v %v", off, err)
	}
	on, err := LoadSettings(env(map[string]string{"W_ERROR_REPORTS_ENABLED": "true", "W_ERROR_REPORTS_SERVER_DSN_FILE": good, "W_ERROR_REPORTS_ENVIRONMENT": "production"}), "W_")
	if err != nil || !on.Enabled || on.DSN != "https://k@errors.example.test/16" || on.Environment != "production" {
		t.Fatalf("on: %+v %v", on, err)
	}
	for name, values := range map[string]map[string]string{
		"switch missing":     {},
		"switch not a word":  {"W_ERROR_REPORTS_ENABLED": "yes"},
		"on, nothing else":   {"W_ERROR_REPORTS_ENABLED": "true"},
		"on, not a DSN":      {"W_ERROR_REPORTS_ENABLED": "true", "W_ERROR_REPORTS_SERVER_DSN_FILE": bad, "W_ERROR_REPORTS_ENVIRONMENT": "production"},
		"on, no environment": {"W_ERROR_REPORTS_ENABLED": "true", "W_ERROR_REPORTS_SERVER_DSN_FILE": good},
	} {
		_, err := LoadSettings(env(values), "W_")
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "not a dsn") {
			t.Errorf("%s: the file's contents are quoted: %v", name, err)
		}
	}
}
