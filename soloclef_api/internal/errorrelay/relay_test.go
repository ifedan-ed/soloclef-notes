package errorrelay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/ratelimit"
)

const siteOrigin = "https://notes.example.test"

// collector stands in for GlitchTip: it records every envelope it is sent.
type collector struct {
	server *httptest.Server
	mutex  sync.Mutex
	got    []forwarded
	status int
}

type forwarded struct {
	path, auth, contentType string
	body                    string
}

func newCollector(t *testing.T) *collector {
	c := &collector{status: http.StatusOK}
	c.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		c.mutex.Lock()
		c.got = append(c.got, forwarded{r.URL.Path, r.Header.Get("X-Sentry-Auth"), r.Header.Get("Content-Type"), string(body)})
		status := c.status
		c.mutex.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(c.server.Close)
	return c
}

// dsn is the collector's DSN for project 14.
func (c *collector) dsn() string {
	return strings.Replace(c.server.URL, "http://", "http://realkey@", 1) + "/14"
}

func (c *collector) received() []forwarded {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return append([]forwarded{}, c.got...)
}

// memoryBudget is the limiter's own in-process counter; down makes it fail.
type memoryBudget struct {
	ratelimit.MemoryCounter
	down bool
}

func (b *memoryBudget) Hit(ctx context.Context, key string, window time.Duration, cost int64) (int64, error) {
	if b.down {
		return 0, errors.New("the counter is down")
	}
	return b.MemoryCounter.Hit(ctx, key, window, cost)
}

type logBuffer struct {
	mutex sync.Mutex
	bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.Buffer.Write(p)
}

func (l *logBuffer) String() string {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.Buffer.String()
}

type server struct {
	api    huma.API
	routes Routes
	log    *logBuffer
}

// newServer mounts both relays on one collector and budget; off leaves the
// relays nil.
func newServer(t *testing.T, c *collector, budget Counter, off bool) server {
	t.Helper()
	logs := &logBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	routes := Routes{Errors: errorenvelope.Writer{}}
	if !off {
		var err error
		if routes.Web, err = New(Options{Kind: Web, DSN: c.dsn(), WebOrigin: siteOrigin, Environment: "staging", Budget: budget, Logger: logger}); err != nil {
			t.Fatal(err)
		}
		if routes.App, err = New(Options{Kind: App, DSN: c.dsn(), Environment: "staging", Budget: budget, Logger: logger}); err != nil {
			t.Fatal(err)
		}
	}
	api := humago.New(http.NewServeMux(), huma.DefaultConfig("test", "0"))
	routes.Register(api)
	return server{api: api, routes: routes, log: logs}
}

// post sends a report from address with the headers given as name, value
// pairs, and waits for its forward.
func (s server) post(path, body, address string, headers ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.RemoteAddr = address + ":5555"
	request.Header.Set("Content-Type", "application/x-sentry-envelope")
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	recorder := httptest.NewRecorder()
	s.api.Adapter().ServeHTTP(recorder, request)
	s.routes.Wait()
	return recorder
}

func (s server) fromSite(body, address string) *httptest.ResponseRecorder {
	return s.post(WebPath, body, address, "Origin", siteOrigin)
}

func (s server) fromApp(body, address string) *httptest.ResponseRecorder {
	return s.post(AppPath, body, address, AppHeader, AppHeaderValue)
}

// report is an envelope as a careless sender could make one: a placeholder
// DSN, tracing context, one event full of what must not go on, and a session.
func report() string {
	event := `{"event_id":"0123456789abcdef0123456789abcdef","level":"error","platform":"javascript",` +
		`"exception":{"values":[{"type":"TypeError","value":"x is undefined for ann@example.test",` +
		`"stacktrace":{"frames":[{"filename":"https://notes.example.test/_next/static/chunks/app.js?v=abc123","lineno":3,"vars":{"password":"hunter2"}}]}}]},` +
		`"user":{"id":"42","email":"ann@example.test","ip_address":"{{auto}}"},"extra":{"note":"what she typed"},` +
		`"server_name":"Ann's iPhone","environment":"production","sdk":{"name":"soloclef.web","settings":{"infer_ip":"auto"}},` +
		`"contexts":{"device":{"name":"Ann's iPhone","model":"iPhone16,1"},"os":{"name":"iOS","version":"26.1"}},` +
		`"request":{"url":"https://notes.example.test/dashboard/3?q=private+words","headers":{"User-Agent":"Mozilla/5.0","Referer":"https://notes.example.test/x?q=1","Cookie":"session=s3cret"},"cookies":{"session":"s3cret"},"data":"pw=hunter2"},` +
		`"breadcrumbs":[{"category":"fetch","data":{"method":"GET","url":"/api/v1/search?q=private","status_code":200,"request_headers":{"Authorization":"Bearer sc_pat_SECRETkey123"}}}]}`
	return `{"event_id":"0123456789abcdef0123456789abcdef","dsn":"https://public@notes.example.test/0","sent_at":"2026-11-22T10:00:00Z",` +
		`"trace":{"public_key":"public","trace_id":"abc"}}` + "\n" +
		`{"type":"event","length":` + strconv.Itoa(len(event)) + "}\n" + event + "\n" +
		`{"type":"session"}` + "\n" + `{"sid":"s","status":"ok"}` + "\n"
}

// sessionOnly is a valid envelope with nothing to forward: the budget tests
// count requests with it without calling the collector.
const sessionOnly = `{"dsn":"https://public@notes.example.test/0"}` + "\n" + `{"type":"session"}` + "\n" + `{"sid":"s"}` + "\n"

func TestAReportIsScrubbedAndForwardedWithTheRealKey(t *testing.T) {
	c := newCollector(t)
	s := newServer(t, c, &memoryBudget{}, false)
	if got := s.fromSite(report(), "203.0.113.5"); got.Code != http.StatusOK || got.Body.String() != "{}" {
		t.Fatalf("answered %d %s", got.Code, got.Body.String())
	}
	sent := c.received()
	if len(sent) != 1 {
		t.Fatalf("%d forwards, want 1", len(sent))
	}
	f := sent[0]
	if f.path != "/api/14/envelope/" || f.contentType != "application/x-sentry-envelope" ||
		!strings.Contains(f.auth, "sentry_key=realkey") {
		t.Fatalf("forwarded to %s as %s with %q", f.path, f.contentType, f.auth)
	}
	lines := strings.Split(strings.TrimSpace(f.body), "\n")
	if len(lines) != 3 {
		t.Fatalf("the forward has %d lines, want header, item, event: %s", len(lines), f.body)
	}
	var header map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil || header["dsn"] != c.dsn() || header["trace"] != nil {
		t.Fatalf("header %s", lines[0])
	}
	var item struct {
		Type   string
		Length int
	}
	if err := json.Unmarshal([]byte(lines[1]), &item); err != nil || item.Type != "event" || item.Length != len(lines[2]) {
		t.Fatalf("item %s for an event of %d bytes", lines[1], len(lines[2]))
	}
	event := lines[2]
	for _, gone := range []string{"ann@example.test", "Ann's iPhone", "s3cret", "hunter2", "private", "SECRETkey123",
		"Referer", "v=abc123", `"user"`, `"extra"`, `"vars"`, "auto"} {
		if strings.Contains(event, gone) {
			t.Errorf("%q forwarded: %s", gone, event)
		}
	}
	for _, kept := range []string{`"environment":"staging"`, `"infer_ip":"never"`, `"User-Agent":"Mozilla/5.0"`,
		`"url":"https://notes.example.test/dashboard/3"`, `"model":"iPhone16,1"`, `"type":"TypeError"`, `"lineno":3`,
		`"filename":"https://notes.example.test/_next/static/chunks/app.js"`, `"status_code":200`} {
		if !strings.Contains(event, kept) {
			t.Errorf("%s lost: %s", kept, event)
		}
	}
}

func TestTheWebRelayTakesOnlyTheSitesOwnPages(t *testing.T) {
	c := newCollector(t)
	s := newServer(t, c, &memoryBudget{}, false)
	for name, origin := range map[string]string{"none": "", "another site": "https://evil.example.test", "the site over http": "http://notes.example.test"} {
		got := s.post(WebPath, report(), "203.0.113.5", "Origin", origin)
		if got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "own pages") {
			t.Errorf("%s: answered %d %s", name, got.Code, got.Body.String())
		}
	}
	if len(c.received()) != 0 {
		t.Fatal("a refused report was forwarded")
	}
}

func TestTheAppRelayNeedsTheAppsHeader(t *testing.T) {
	c := newCollector(t)
	s := newServer(t, c, &memoryBudget{}, false)
	for name, value := range map[string]string{"none": "", "another client": "web"} {
		if got := s.post(AppPath, report(), "203.0.113.5", AppHeader, value); got.Code != http.StatusForbidden {
			t.Errorf("%s: answered %d", name, got.Code)
		}
	}
	// The site's Origin is no pass to the app's door.
	if got := s.post(AppPath, report(), "203.0.113.5", "Origin", siteOrigin); got.Code != http.StatusForbidden {
		t.Errorf("the site's Origin opened the app's relay: %d", got.Code)
	}
	if got := s.fromApp(report(), "203.0.113.5"); got.Code != http.StatusOK || len(c.received()) != 1 {
		t.Fatalf("the app's own report: %d, %d forwards", got.Code, len(c.received()))
	}
}

func TestAReportOverTheCapIsRefusedUnread(t *testing.T) {
	c := newCollector(t)
	budget := &memoryBudget{}
	s := newServer(t, c, budget, false)
	big := strings.Repeat("x", MaxReportBytes+1)
	// With its length said, it is refused before anything is counted.
	if got := s.fromSite(big, "203.0.113.5"); got.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("answered %d", got.Code)
	}
	// Exactly the cap is read (and then found not to be an envelope).
	if got := s.fromSite(strings.Repeat("x", MaxReportBytes), "203.0.113.5"); got.Code != http.StatusBadRequest {
		t.Fatalf("the cap itself: %d", got.Code)
	}
	// Without a length the read stops one byte past the cap.
	request := httptest.NewRequest(http.MethodPost, WebPath, io.MultiReader(strings.NewReader(big), strings.NewReader("more")))
	request.ContentLength = -1
	request.Header.Set("Origin", siteOrigin)
	recorder := httptest.NewRecorder()
	s.api.Adapter().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("an unsized report over the cap: %d", recorder.Code)
	}
	if len(c.received()) != 0 {
		t.Fatal("forwarded")
	}
}

func TestWhatIsNotAnEnvelopeIsRefused(t *testing.T) {
	c := newCollector(t)
	s := newServer(t, c, &memoryBudget{}, false)
	for name, body := range map[string]string{
		"JSON":                   `{"message":"hi"}` + "\n" + `{"oops"`,
		"no header":              "hello",
		"a length past the end":  `{}` + "\n" + `{"type":"event","length":999}` + "\n" + `{}`,
		"an event that isn't":    `{}` + "\n" + `{"type":"event"}` + "\n" + `[1,2]`,
		"too many items":         `{}` + "\n" + strings.Repeat(`{"type":"session"}`+"\n"+`{}`+"\n", maxItems+1),
		"an item with no type":   `{}` + "\n" + `{"length":2}` + "\n" + `{}`,
		"a negative item length": `{}` + "\n" + `{"type":"event","length":-1}` + "\n" + `{}`,
	} {
		if got := s.fromSite(body, "203.0.113.5"); got.Code != http.StatusBadRequest {
			t.Errorf("%s: answered %d", name, got.Code)
		}
	}
	// Valid, with nothing worth forwarding: taken, and nothing is sent.
	if got := s.fromSite(sessionOnly, "203.0.113.5"); got.Code != http.StatusOK || len(c.received()) != 0 {
		t.Fatalf("a session-only envelope: %d, %d forwards", got.Code, len(c.received()))
	}
}

// budgetTest is the shared body of the in-memory and the Valkey budget tests.
func budgetTest(t *testing.T, budget Counter) {
	c := newCollector(t)
	s := newServer(t, c, budget, false)
	for i := 0; i < perClientLimit; i++ {
		if got := s.fromSite(sessionOnly, "203.0.113.5"); got.Code != http.StatusOK {
			t.Fatalf("report %d: %d", i+1, got.Code)
		}
	}
	got := s.fromSite(sessionOnly, "203.0.113.5")
	if got.Code != http.StatusTooManyRequests || got.Header().Get("Retry-After") != "600" {
		t.Fatalf("over the address's budget: %d, Retry-After %q", got.Code, got.Header().Get("Retry-After"))
	}
	// Another address of the same IPv6 /64 is the same sender.
	for i := 0; i < perClientLimit; i++ {
		s.fromSite(sessionOnly, "2001:db8:1:2::1")
	}
	if got := s.fromSite(sessionOnly, "2001:db8:1:2::ffff"); got.Code != http.StatusTooManyRequests {
		t.Fatalf("the same /64 from another address: %d", got.Code)
	}
	// Another address, and the app's own budget, are untouched.
	if got := s.fromSite(sessionOnly, "198.51.100.7"); got.Code != http.StatusOK {
		t.Fatalf("another address: %d", got.Code)
	}
	if got := s.fromApp(sessionOnly, "203.0.113.5"); got.Code != http.StatusOK {
		t.Fatalf("the app from the same address: %d", got.Code)
	}
	// Everyone together: the site's hourly budget, spent from many
	// addresses (each well within its own), then refused for the next.
	spent := 2*perClientLimit + 1
	for i := 0; spent < overallLimit; i++ {
		address := "192.0.2." + strconv.Itoa(1+i/perClientLimit)
		if got := s.fromSite(sessionOnly, address); got.Code != http.StatusOK {
			t.Fatalf("report %d from %s: %d", spent+1, address, got.Code)
		}
		spent++
	}
	got = s.fromSite(sessionOnly, "198.51.100.200")
	if got.Code != http.StatusTooManyRequests || got.Header().Get("Retry-After") != "3600" {
		t.Fatalf("over everyone's budget: %d, Retry-After %q", got.Code, got.Header().Get("Retry-After"))
	}
}

func TestTheBudgetsInMemory(t *testing.T) {
	budgetTest(t, &memoryBudget{})
}

// The same budgets in the Valkey every replica counts in: opt-in, against a
// throwaway Valkey (SOLOCLEF_API_TEST_VALKEY_URL, database flushed first).
func TestTheBudgetsInValkey(t *testing.T) {
	address := os.Getenv("SOLOCLEF_API_TEST_VALKEY_URL")
	if address == "" {
		t.Skip("SOLOCLEF_API_TEST_VALKEY_URL is not set")
	}
	counter, err := ratelimit.NewValkeyCounter(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(counter.Close)
	flushValkey(t, address)
	budgetTest(t, counter)
}

func TestACounterThatFailsRefusesTheReport(t *testing.T) {
	c := newCollector(t)
	s := newServer(t, c, &memoryBudget{down: true}, false)
	if got := s.fromSite(report(), "203.0.113.5"); got.Code != http.StatusServiceUnavailable || got.Header().Get("Retry-After") != "" {
		t.Fatalf("answered %d", got.Code)
	}
	if len(c.received()) != 0 {
		t.Fatal("forwarded without a count")
	}
}

func TestACollectorThatRefusesIsAWarningWithoutTheReport(t *testing.T) {
	c := newCollector(t)
	c.status = http.StatusTooManyRequests
	s := newServer(t, c, &memoryBudget{}, false)
	if got := s.fromSite(report(), "203.0.113.5"); got.Code != http.StatusOK {
		t.Fatalf("answered %d", got.Code)
	}
	log := s.log.String()
	if !strings.Contains(log, `"level":"WARN"`) || !strings.Contains(log, `"status":429`) || strings.Contains(log, "TypeError") {
		t.Fatalf("log: %s", log)
	}
}

func TestOffTheRoutesAnswer404AndTheStatusSaysSo(t *testing.T) {
	c := newCollector(t)
	s := newServer(t, c, &memoryBudget{}, true)
	for _, got := range []*httptest.ResponseRecorder{s.fromSite(report(), "203.0.113.5"), s.fromApp(report(), "203.0.113.5")} {
		if got.Code != http.StatusNotFound {
			t.Errorf("answered %d", got.Code)
		}
	}
	if len(c.received()) != 0 {
		t.Fatal("forwarded while off")
	}
	if got := status(t, s); got != (Status{}) {
		t.Fatalf("status while off: %+v", got)
	}
	if got := status(t, newServer(t, c, &memoryBudget{}, false)); got != (Status{Web: true, App: true}) {
		t.Fatalf("status while on: %+v", got)
	}
}

func status(t *testing.T, s server) Status {
	t.Helper()
	recorder := httptest.NewRecorder()
	s.api.Adapter().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, StatusPath, nil))
	if recorder.Code != http.StatusOK || recorder.Header().Get("Cache-Control") != "public, max-age=300" {
		t.Fatalf("status answered %d, Cache-Control %q", recorder.Code, recorder.Header().Get("Cache-Control"))
	}
	var got Status
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestARelayIsBuiltOnlyWhole(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	good := Options{Kind: Web, DSN: "https://k@errors.example.test/14", WebOrigin: siteOrigin, Environment: "production", Budget: &memoryBudget{}, Logger: logger}
	if _, err := New(good); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Options){
		"not a DSN":          func(o *Options) { o.DSN = "https://errors.example.test/14" },
		"no budget":          func(o *Options) { o.Budget = nil },
		"no environment":     func(o *Options) { o.Environment = "" },
		"an origin and path": func(o *Options) { o.WebOrigin = siteOrigin + "/dashboard" },
		"no origin":          func(o *Options) { o.WebOrigin = "" },
	} {
		options := good
		change(&options)
		if _, err := New(options); err == nil {
			t.Errorf("%s: built", name)
		} else if strings.Contains(err.Error(), "k@") {
			t.Errorf("%s: the DSN's key is quoted: %v", name, err)
		}
	}
	if origin, err := OriginOf("https://notes.example.test/some/path/"); err != nil || origin != siteOrigin {
		t.Fatalf("OriginOf: %q %v", origin, err)
	}
}
