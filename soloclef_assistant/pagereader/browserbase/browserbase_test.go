package browserbase

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"git.danvics.com/danvics/soloclef/soloclef_agent/citation"
	"git.danvics.com/danvics/soloclef/soloclef_agent/event"
	"git.danvics.com/danvics/soloclef/soloclef_agent/tool"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader"
)

// fake is Browserbase as this reader uses it: the two session routes and a
// browser that speaks the DevTools Protocol commands the reader sends. A
// page is "drawn by script": its HTML exists only in the browser (shown),
// which is what the crawler cannot see.
type fake struct {
	t      *testing.T
	server *httptest.Server

	mu sync.Mutex
	// created are the bodies of POST /v1/sessions; released the sessions
	// ended; keys the API keys sent.
	created  []map[string]any
	released []string
	keys     []string
	// status, when set, is the answer to POST /v1/sessions.
	status int
	// shown maps an address to what the browser shows there: where it
	// ends up and its HTML.
	shown map[string]shownPage
	// opened are the addresses the browser was sent to.
	opened []string
}

type shownPage struct {
	href, html string
	fail       bool
}

func newFake(t *testing.T) *fake {
	f := &fake{t: t, shown: map[string]shownPage{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.created = append(f.created, body)
		f.keys = append(f.keys, r.Header.Get("X-BB-API-Key"))
		status := f.status
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"no"}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "sess-1", "connectUrl": "ws" + strings.TrimPrefix(f.server.URL, "http") + "/connect?signingKey=abc"})
	})
	mux.HandleFunc("POST /v1/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["status"] != "REQUEST_RELEASE" {
			t.Errorf("a session was updated with %v, not released", body)
		}
		f.mu.Lock()
		f.released = append(f.released, r.PathValue("id"))
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"id": r.PathValue("id"), "status": "COMPLETED"})
	})
	mux.HandleFunc("/connect", f.browser)
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

// browser plays Chrome: one tab per createTarget, navigation fires the
// load event, and Runtime.evaluate answers the two expressions the reader
// sends (the text's length, then the page as JSON).
func (f *fake) browser(w http.ResponseWriter, r *http.Request) {
	conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		f.t.Errorf("upgrade: %v", err)
		return
	}
	defer conn.Close()
	tabs := map[string]string{} // session -> address
	n := 0
	for {
		var message struct {
			ID        int64           `json:"id"`
			Method    string          `json:"method"`
			SessionID string          `json:"sessionId"`
			Params    json.RawMessage `json:"params"`
		}
		if err := conn.ReadJSON(&message); err != nil {
			return
		}
		answer := func(result any) {
			_ = conn.WriteJSON(map[string]any{"id": message.ID, "sessionId": message.SessionID, "result": result})
		}
		var params map[string]any
		_ = json.Unmarshal(message.Params, &params)
		switch message.Method {
		case "Target.createTarget":
			n++
			answer(map[string]any{"targetId": "target-" + string(rune('0'+n))})
		case "Target.attachToTarget":
			answer(map[string]any{"sessionId": "tab-" + params["targetId"].(string)})
		case "Page.enable", "Target.closeTarget":
			answer(map[string]any{})
		case "Page.navigate":
			address := params["url"].(string)
			tabs[message.SessionID] = address
			f.mu.Lock()
			f.opened = append(f.opened, address)
			page := f.shown[address]
			f.mu.Unlock()
			if page.fail {
				answer(map[string]any{"frameId": "f", "errorText": "net::ERR_NAME_NOT_RESOLVED"})
				continue
			}
			answer(map[string]any{"frameId": "f"})
			// An unrelated event first, as a real browser sends many.
			_ = conn.WriteJSON(map[string]any{"method": "Page.frameStartedLoading", "sessionId": message.SessionID, "params": map[string]any{}})
			_ = conn.WriteJSON(map[string]any{"method": "Page.loadEventFired", "sessionId": message.SessionID, "params": map[string]any{}})
		case "Runtime.evaluate":
			f.mu.Lock()
			page := f.shown[tabs[message.SessionID]]
			f.mu.Unlock()
			expression := params["expression"].(string)
			if strings.HasPrefix(expression, "document.body") {
				answer(map[string]any{"result": map[string]any{"type": "number", "value": len(page.html)}})
				continue
			}
			limit := len(page.html)
			if at := strings.Index(expression, "slice(0, "); at >= 0 {
				limit = min(limit, leadingNumber(expression[at+len("slice(0, "):]))
			}
			value, _ := json.Marshal(map[string]any{"href": page.href, "length": len(page.html), "html": page.html[:limit]})
			answer(map[string]any{"result": map[string]any{"type": "string", "value": string(value)}})
		default:
			f.t.Errorf("the reader sent %s, which the fake does not know", message.Method)
			answer(map[string]any{})
		}
	}
}

// leadingNumber is the number s starts with: the limit the reader put in
// its expression.
func leadingNumber(s string) int {
	value := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		value = value*10 + int(c-'0')
	}
	return value
}

// resolve is a resolver that gives the test's names public addresses, and
// one name a private one.
func resolve(_ context.Context, host string) ([]netip.Addr, error) {
	if host == "intranet.example" {
		return []netip.Addr{netip.MustParseAddr("10.0.0.5")}, nil
	}
	return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
}

// oneAccount gives every person the same account, as a deployment's own
// account is given to everyone who chose it.
type oneAccount struct{ account Account }

func (o oneAccount) Account(context.Context, string) (Account, bool, error) {
	return o.account, true, nil
}

func (f *fake) reader(t *testing.T, change func(*Settings)) *Reader {
	s := Settings{
		APIURL: f.server.URL, Accounts: oneAccount{Account{APIKey: "bb_test_key", ProjectID: "proj-1"}}, HTTP: f.server.Client(),
		MaxPages: 3, PageTimeout: 5 * time.Second, Settle: time.Second, SessionTimeout: 2 * time.Minute,
		MaxHTMLChars: 100_000, MaxChars: 10_000,
		Allow: pagereader.PublicAddress, Resolve: resolve,
	}
	if change != nil {
		change(&s)
	}
	r, err := New(s)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func call(t *testing.T, r *Reader, urls ...string) (string, error) {
	args, _ := json.Marshal(map[string]any{"urls": urls})
	return r.Tool("ada").Run(context.Background(), tool.Call{Name: ToolName, Args: args, Citations: citation.NewRegistry()})
}

const appPage = `<html><head><title>Tide tables</title><script src="app.js"></script></head>
<body><nav>Home | About</nav><main><h1>Tide tables</h1><p>High water at Lagos is at 06:12 and 18:40 today, drawn by the page's script after it loaded.</p></main></body></html>`

func TestARenderedPageIsReadCitedAndTheSessionReleased(t *testing.T) {
	f := newFake(t)
	f.shown["https://tides.example/lagos"] = shownPage{href: "https://tides.example/lagos#today", html: appPage}
	out, err := call(t, f.reader(t, nil), "https://tides.example/lagos")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "=== [1] https://tides.example/lagos | success |") || !strings.Contains(out, "High water at Lagos is at 06:12") {
		t.Fatalf("the page was not read and cited:\n%s", out)
	}
	if strings.Contains(out, "Home | About") {
		t.Errorf("the page's navigation was kept:\n%s", out)
	}
	if len(f.created) != 1 || len(f.released) != 1 || f.released[0] != "sess-1" {
		t.Fatalf("sessions created %v, released %v; want one of each", f.created, f.released)
	}
	if f.keys[0] != "bb_test_key" || f.created[0]["projectId"] != "proj-1" {
		t.Errorf("the session was opened with key %q and body %v", f.keys[0], f.created[0])
	}
	settings := f.created[0]["browserSettings"].(map[string]any)
	if settings["recordSession"] != false || settings["logSession"] != false {
		t.Errorf("the session records what is read: %v", settings)
	}
	if f.created[0]["timeout"] != float64(120) {
		t.Errorf("the session's timeout is %v, want 120 seconds", f.created[0]["timeout"])
	}
	// The page reader's card reads the result, as it does web_crawl's.
	card, ok := pagereader.Card(event.Event{Tool: ToolName, Text: out})
	if !ok || card.(pagereader.CardPayload).Succeeded != 1 {
		t.Errorf("the card did not read the result: %v %v", card, ok)
	}
}

func TestAPrivateAddressIsRefusedWithoutOpeningABrowser(t *testing.T) {
	f := newFake(t)
	out, err := call(t, f.reader(t, nil), "http://intranet.example/admin", "http://169.254.169.254/latest/meta-data", "ftp://files.example/x")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, "| failed |") != 3 || !strings.Contains(out, "not on the public internet") || !strings.Contains(out, "Only http and https") {
		t.Fatalf("the addresses were not refused:\n%s", out)
	}
	if len(f.created) != 0 {
		t.Errorf("a browser session was opened for addresses that are all refused")
	}
}

func TestAPageThatMovesToAPrivateAddressIsNotRead(t *testing.T) {
	f := newFake(t)
	f.shown["https://short.example/x"] = shownPage{href: "http://10.1.2.3/inside", html: "<html><body><p>secret inside text</p></body></html>"}
	out, err := call(t, f.reader(t, nil), "https://short.example/x")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "secret inside text") || !strings.Contains(out, "not on the public internet") {
		t.Fatalf("a page that ended at a private address was read:\n%s", out)
	}
	if len(f.released) != 1 {
		t.Errorf("the session was not released")
	}
}

func TestPagesShareOneSessionAndAFailedOneSaysWhy(t *testing.T) {
	f := newFake(t)
	f.shown["https://a.example/"] = shownPage{href: "https://a.example/", html: appPage}
	f.shown["https://gone.example/"] = shownPage{fail: true}
	f.shown["https://empty.example/"] = shownPage{href: "https://empty.example/", html: "<html><body><script>1</script></body></html>"}
	out, err := call(t, f.reader(t, nil), "https://a.example/", "https://gone.example/", "https://empty.example/")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 || len(f.opened) != 3 {
		t.Fatalf("%d sessions for %d pages; want one session", len(f.created), len(f.opened))
	}
	if !strings.HasPrefix(out, "Read 1 of 3 pages.") || !strings.Contains(out, "could not open this address") || !strings.Contains(out, "shows no readable text") {
		t.Fatalf("the pages were not each reported:\n%s", out)
	}
}

func TestALongPageIsCutAndSaysSo(t *testing.T) {
	f := newFake(t)
	long := "<html><body><main><p>" + strings.Repeat("word ", 5000) + "</p></main></body></html>"
	f.shown["https://long.example/"] = shownPage{href: "https://long.example/", html: long}
	out, err := call(t, f.reader(t, func(s *Settings) { s.MaxHTMLChars = 2000 }), "https://long.example/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Cut: the rendered page is larger than 2000 bytes") {
		t.Fatalf("a cut page did not say so:\n%s", out[:min(len(out), 600)])
	}
}

func TestARefusedKeyFailsTheCallInOneSentence(t *testing.T) {
	for status, want := range map[int]string{
		http.StatusUnauthorized:    "refused this server's key",
		http.StatusPaymentRequired: "quota",
		http.StatusTooManyRequests: "busy",
		http.StatusBadGateway:      "HTTP 502",
	} {
		f := newFake(t)
		f.status = status
		_, err := call(t, f.reader(t, nil), "https://a.example/")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("HTTP %d: got %v, want an error saying %q", status, err, want)
		}
	}
}

func TestEverySettingIsRequired(t *testing.T) {
	f := newFake(t)
	for name, change := range map[string]func(*Settings){
		"api url":         func(s *Settings) { s.APIURL = "" },
		"accounts":        func(s *Settings) { s.Accounts = nil },
		"http":            func(s *Settings) { s.HTTP = nil },
		"pages":           func(s *Settings) { s.MaxPages = 0 },
		"page timeout":    func(s *Settings) { s.PageTimeout = 0 },
		"settle":          func(s *Settings) { s.Settle = s.PageTimeout },
		"session timeout": func(s *Settings) { s.SessionTimeout = time.Second },
		"html":            func(s *Settings) { s.MaxHTMLChars = 0 },
		"chars":           func(s *Settings) { s.MaxChars = 0 },
		"allow":           func(s *Settings) { s.Allow = nil },
	} {
		s := Settings{
			APIURL: f.server.URL, Accounts: oneAccount{Account{APIKey: "k", ProjectID: "p"}}, HTTP: f.server.Client(),
			MaxPages: 1, PageTimeout: 5 * time.Second, Settle: time.Second, SessionTimeout: time.Minute,
			MaxHTMLChars: 10, MaxChars: 10, Allow: pagereader.PublicAddress, Resolve: resolve,
		}
		change(&s)
		if _, err := New(s); err == nil {
			t.Errorf("%s: New accepted settings without it", name)
		}
	}
}

func TestTheToolAsksEveryTime(t *testing.T) {
	f := newFake(t)
	if got := f.reader(t, nil).Tool("ada"); got.Approval != tool.AlwaysAsk || got.Validate() != nil {
		t.Fatalf("the browser reader is %v (%v); it must ask every time", got.Approval, got.Validate())
	}
}

// people's own accounts: Ada connected one, Ben none.
type people map[string]Account

func (p people) Account(_ context.Context, userID string) (Account, bool, error) {
	account, ok := p[userID]
	return account, ok, nil
}

// A person who chose their own account has their pages opened with their
// own key and project, a
// person without one is not offered the browser and is refused if a call
// arrives anyway, and a refusal names their key, not the server's.
func TestEachPersonsPagesOpenWithTheirOwnAccount(t *testing.T) {
	f := newFake(t)
	r := f.reader(t, func(s *Settings) {
		s.Accounts = people{"ada": {APIKey: "ada_key", ProjectID: "ada-proj", Own: true}}
	})
	if ok, err := r.Available(context.Background(), "ada"); !ok || err != nil {
		t.Fatalf("Ada's browser: %v, %v", ok, err)
	}
	if ok, _ := r.Available(context.Background(), "ben"); ok {
		t.Fatal("Ben, with no account, was offered the browser")
	}
	f.shown["https://a.example/"] = shownPage{href: "https://a.example/", html: appPage}
	if _, err := call(t, r, "https://a.example/"); err != nil {
		t.Fatal(err)
	}
	if f.keys[0] != "ada_key" || f.created[0]["projectId"] != "ada-proj" {
		t.Fatalf("opened with %q in %v", f.keys[0], f.created[0]["projectId"])
	}
	args, _ := json.Marshal(map[string]any{"urls": []string{"https://a.example/"}})
	if _, err := r.Tool("ben").Run(context.Background(), tool.Call{Name: ToolName, Args: args, Citations: citation.NewRegistry()}); err == nil {
		t.Fatal("Ben's call ran without an account")
	}
	f.status = http.StatusUnauthorized
	if _, err := call(t, r, "https://a.example/"); err == nil || !strings.Contains(err.Error(), "the user's key") {
		t.Fatalf("a refused own key: %v", err)
	}
}
