package websearchconnect

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/jackc/pgx/v5/pgxpool"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/principal"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestbody"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/testpostgres"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/keychoice"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader/browserbase"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/websearch"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/sealedsecret"
)

// The tests run over the real statements: the variable names a throwaway
// Postgres (testpostgres empties it).
const databaseVariable = "SOLOCLEF_API_TEST_WEBSEARCHCONNECT_DATABASE"

// verifier is the provider: it accepts the keys it is told to, and records
// what it was asked.
type verifier struct {
	answers map[string]error
	asked   []string
}

func (v *verifier) Verify(_ context.Context, provider websearch.Provider, key string) error {
	v.asked = append(v.asked, string(provider)+":"+key)
	return v.answers[key]
}

type harness struct {
	t        *testing.T
	handler  http.Handler
	caller   principal.Principal
	verifier *verifier
	browser  *browserVerifier
	seal     sealedsecret.Seal
	routes   Routes
}

// browserVerifier is Browserbase: one key and project are accepted.
type browserVerifier struct{ asked []string }

func (b *browserVerifier) Verify(_ context.Context, account browserbase.Account) error {
	b.asked = append(b.asked, account.APIKey+"/"+account.ProjectID)
	switch {
	case account.APIKey != "fake-bb-key-000000":
		return browserbase.ErrKeyRejected
	case account.ProjectID != "proj-1":
		return browserbase.ErrProjectUnknown
	}
	return nil
}

// noServerKeys is a deployment with no key of its own for any provider.
var noServerKeys = map[string]bool{"exa": false, "tavily": false, Browserbase: false}

func newHarness(t *testing.T, rows Rows, serverKeys ...map[string]bool) *harness {
	t.Helper()
	seal, err := sealedsecret.New("fake-deployment-secret", sealedsecret.WebSearchKey)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, seal: seal, verifier: &verifier{answers: map[string]error{
		"fake-rejected-key-0000": websearch.ErrKeyRejected, "fake-spent-key-000000": websearch.ErrQuota,
		"fake-unreachable-0000": websearch.ErrUnavailable,
	}}, caller: principal.Principal{UserID: testpostgres.Alice, Method: principal.MethodSession}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := noServerKeys
	if len(serverKeys) > 0 {
		server = serverKeys[0]
	}
	h.browser = &browserVerifier{}
	h.routes = Routes{Rows: rows, Verifier: h.verifier, Browser: h.browser, ServerKeys: server, Seal: seal, Errors: errorenvelope.Writer{ReportURL: "https://notes.example/contact"}, Logger: logger}
	if err := h.routes.Check(); err != nil {
		t.Fatal(err)
	}
	api := humago.New(http.NewServeMux(), huma.DefaultConfig("test", "0"))
	h.routes.Register(api)
	withCaller := http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		api.Adapter().ServeHTTP(response, request.WithContext(principal.WithPrincipal(request.Context(), h.caller)))
	})
	bodies := requestbody.Middleware{Covers: requestbody.CoveringRoutes(BodyRoutes()...)}
	h.handler = requestcontext.Middleware(logger, bodies.Wrap(withCaller))
	return h
}

func (h *harness) send(method, path, body string) (int, string) {
	h.t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	h.handler.ServeHTTP(recorder, request)
	answered := recorder.Body.String()
	// No answer ever carries a key, in the clear or sealed.
	if strings.Contains(answered, "fake-") || strings.Contains(answered, "v1:") {
		h.t.Fatalf("%s %s answered a key: %s", method, path, answered)
	}
	return recorder.Code, answered
}

const (
	exaPath         = "/api/v1/connectors/web-search/exa"
	browserbasePath = "/api/v1/connectors/web-search/browserbase"
)

const tavilyPath = "/api/v1/connectors/web-search/tavily"

// chosenKeys is the reader the chat's tools use, over the same table, with
// a server key for Tavily alone.
func chosenKeys(pool *pgxpool.Pool, seal sealedsecret.Seal) websearch.ChosenKeys {
	return websearch.ChosenKeys{Server: map[websearch.Provider]string{websearch.Tavily: "server-tavily"}, Pool: pool, Seal: seal}
}

func TestAddingChoosingAndRemovingOverTheRealStatements(t *testing.T) {
	pool := testpostgres.Open(t, databaseVariable)
	h := newHarness(t, Store{Pool: pool}, map[string]bool{"exa": false, "tavily": true, Browserbase: false})
	ctx := context.Background()
	keys := chosenKeys(pool, h.seal)

	// Nothing added: Tavily is on the server's key, the others not set up.
	if status, answered := h.send(http.MethodGet, ListPath, ""); status != http.StatusOK ||
		answered != `{"providers":[{"provider":"exa","server_key":false,"own_key":null,"uses":null},`+
			`{"provider":"tavily","server_key":true,"own_key":null,"uses":"server"},`+
			`{"provider":"browserbase","server_key":false,"own_key":null,"uses":null}]}` {
		t.Fatalf("nothing added: %d %s", status, answered)
	}
	// Choosing the server's key with none of her own stores nothing and
	// answers what is so; her own cannot be chosen before it is added; the
	// server's cannot be chosen where there is none.
	if status, answered := h.send(http.MethodPut, tavilyPath+"/uses", `{"uses":"server"}`); status != http.StatusOK || !strings.Contains(answered, `"uses":"server"`) {
		t.Errorf("server with no own key: %d %s", status, answered)
	}
	if status, answered := h.send(http.MethodPut, tavilyPath+"/uses", `{"uses":"own"}`); status != http.StatusConflict || !strings.Contains(answered, noOwnKey) {
		t.Errorf("own before adding: %d %s", status, answered)
	}
	if status, answered := h.send(http.MethodPut, exaPath+"/uses", `{"uses":"server"}`); status != http.StatusConflict || !strings.Contains(answered, noServerKey) {
		t.Errorf("a server key that is not there: %d %s", status, answered)
	}

	// Adding a key checks it, stores it sealed and chooses it.
	status, answered := h.send(http.MethodPut, tavilyPath, `{"api_key": "  fake-tavily-key-123456789  "}`)
	if status != http.StatusOK || !strings.Contains(answered, `"provider":"tavily","server_key":true,"own_key":{"key_mask":"••••6789","project_id":null,"added_at":`) ||
		!strings.HasSuffix(answered, `"uses":"own"}`) {
		t.Fatalf("add: %d %s", status, answered)
	}
	if len(h.verifier.asked) != 1 || h.verifier.asked[0] != "tavily:fake-tavily-key-123456789" {
		t.Errorf("the provider was asked %v", h.verifier.asked)
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT api_key FROM web_search_connections WHERE user_id = $1 AND provider = 'tavily'`, testpostgres.Alice).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "fake-") {
		t.Fatalf("the key is stored in the clear: %s", stored)
	}
	// Opened by the very reader the chat's tools use, whatever case the
	// token spelt the id in.
	key, found, err := keys.Key(ctx, strings.ToUpper(testpostgres.Alice), websearch.Tavily)
	if err != nil || !found || key != (websearch.Key{Value: "fake-tavily-key-123456789", Own: true}) {
		t.Fatalf("the chat reads %+v, %v, %v", key, found, err)
	}

	// She chooses the server's key: the tools follow, her key is kept.
	if status, answered := h.send(http.MethodPut, tavilyPath+"/uses", `{"uses":"server"}`); status != http.StatusOK ||
		!strings.Contains(answered, `"key_mask":"••••6789"`) || !strings.HasSuffix(answered, `"uses":"server"}`) {
		t.Fatalf("choose server: %d %s", status, answered)
	}
	if key, _, _ := keys.Key(ctx, testpostgres.Alice, websearch.Tavily); key != (websearch.Key{Value: "server-tavily"}) {
		t.Errorf("after choosing the server's key the chat reads %+v", key)
	}
	// Replacing her key chooses it again.
	if status, _ := h.send(http.MethodPut, tavilyPath, `{"api_key": "fake-tavily-key-second-02"}`); status != http.StatusOK {
		t.Fatalf("replace answered %d", status)
	}
	if key, _, _ := keys.Key(ctx, testpostgres.Alice, websearch.Tavily); key != (websearch.Key{Value: "fake-tavily-key-second-02", Own: true}) {
		t.Errorf("after the replacement the chat reads %+v", key)
	}

	// A Browserbase account is stored with its project and opened, as the
	// browser reader opens it, as the account's own; with no server account
	// it is the only one, and choosing the server's is refused.
	if status, answered := h.send(http.MethodPut, browserbasePath, `{"api_key": "fake-bb-key-000000", "project_id": "proj-1"}`); status != http.StatusOK ||
		!strings.Contains(answered, `"project_id":"proj-1"`) || !strings.HasSuffix(answered, `"uses":"own"}`) {
		t.Fatalf("Browserbase add: %d %s", status, answered)
	}
	account, found, err := websearch.ChosenBrowserbase{Pool: pool, Seal: h.seal}.Account(ctx, testpostgres.Alice)
	if err != nil || !found || account != (browserbase.Account{APIKey: "fake-bb-key-000000", ProjectID: "proj-1", Own: true}) {
		t.Fatalf("the browser reads %+v, %v, %v", account, found, err)
	}
	if status, _ := h.send(http.MethodPut, browserbasePath+"/uses", `{"uses":"server"}`); status != http.StatusConflict {
		t.Errorf("Browserbase's server account chosen where there is none: %d", status)
	}

	// The other account sees nothing of hers and cannot remove or choose it.
	h.caller = principal.Principal{UserID: testpostgres.Bob, Method: principal.MethodSession}
	if _, answered := h.send(http.MethodGet, ListPath, ""); strings.Contains(answered, `"own_key":{`) {
		t.Errorf("Bob sees %s", answered)
	}
	if status, _ := h.send(http.MethodDelete, tavilyPath, ""); status != http.StatusNotFound {
		t.Errorf("Bob's remove answered %d", status)
	}
	if status, _ := h.send(http.MethodPut, tavilyPath+"/uses", `{"uses":"own"}`); status != http.StatusConflict {
		t.Errorf("Bob chose a key he has not added: %d", status)
	}

	// Removing her key leaves the server's, the only one there is.
	h.caller = principal.Principal{UserID: testpostgres.Alice, Method: principal.MethodSession}
	if status, _ := h.send(http.MethodDelete, tavilyPath, ""); status != http.StatusNoContent {
		t.Fatalf("remove answered %d", status)
	}
	if key, _, _ := keys.Key(ctx, testpostgres.Alice, websearch.Tavily); key != (websearch.Key{Value: "server-tavily"}) {
		t.Errorf("after removing her key the chat reads %+v", key)
	}
	if status, _ := h.send(http.MethodDelete, tavilyPath, ""); status != http.StatusNotFound {
		t.Errorf("a second remove answered %d", status)
	}
}

// memoryRows is Rows for the refusals, which must never reach a statement.
type memoryRows struct{ writes int }

func (m *memoryRows) Connections(context.Context, string) ([]Connected, error) {
	// The account's own Exa key, with the server's chosen.
	return []Connected{{Provider: "exa", KeyMask: "••••6789", Uses: keychoice.Server}}, nil
}
func (m *memoryRows) Connect(_ context.Context, _, provider, _, mask, project string) (Connected, error) {
	m.writes++
	return Connected{Provider: provider, KeyMask: mask, ProjectID: project, Uses: keychoice.Own}, nil
}
func (m *memoryRows) Choose(context.Context, string, string, keychoice.Uses) (Connected, bool, error) {
	m.writes++
	return Connected{}, false, nil
}
func (m *memoryRows) Disconnect(context.Context, string, string) (bool, error) { return false, nil }

func TestWhatIsRefusedAndNeverStored(t *testing.T) {
	rows := &memoryRows{}
	h := newHarness(t, rows)
	for name, c := range map[string]struct {
		path, body string
		status     int
		says       string
	}{
		"no key":                    {exaPath, `{"api_key": "  "}`, http.StatusUnprocessableEntity, keyRequired},
		"a key with a space":        {exaPath, `{"api_key": "fake key"}`, http.StatusUnprocessableEntity, keyMalformed},
		"a key that is a number":    {exaPath, `{"api_key": 5}`, http.StatusUnprocessableEntity, "string"},
		"a provider not offered":    {"/api/v1/connectors/web-search/bing", `{"api_key": "k"}`, http.StatusNotFound, unknownProvider},
		"a key Exa refuses":         {exaPath, `{"api_key": "fake-rejected-key-0000"}`, http.StatusUnprocessableEntity, "Exa rejected this key"},
		"a spent account":           {exaPath, `{"api_key": "fake-spent-key-000000"}`, http.StatusUnprocessableEntity, "out of credit"},
		"Exa unreachable":           {exaPath, `{"api_key": "fake-unreachable-0000"}`, http.StatusBadGateway, "could not be reached"},
		"Browserbase, no project":   {browserbasePath, `{"api_key": "fake-bb-key-000000"}`, http.StatusUnprocessableEntity, projectRequired},
		"a project id with a slash": {browserbasePath, `{"api_key": "fake-bb-key-000000", "project_id": "a/b"}`, http.StatusUnprocessableEntity, projectMalformed},
		"a Browserbase key refused": {browserbasePath, `{"api_key": "fake-bb-other-0000", "project_id": "proj-1"}`, http.StatusUnprocessableEntity, "Browserbase rejected this key"},
		"a project the key lacks":   {browserbasePath, `{"api_key": "fake-bb-key-000000", "project_id": "proj-2"}`, http.StatusUnprocessableEntity, "no project with that id"},
		"a choice that is neither":  {exaPath + "/uses", `{"uses": "both"}`, http.StatusUnprocessableEntity, usesRequired},
		"a choice not given":        {exaPath + "/uses", `{}`, http.StatusUnprocessableEntity, usesRequired},
		"the server's, none here":   {exaPath + "/uses", `{"uses": "server"}`, http.StatusConflict, noServerKey},
		"choosing for no provider":  {"/api/v1/connectors/web-search/bing/uses", `{"uses": "own"}`, http.StatusNotFound, unknownProvider},
	} {
		if status, answered := h.send(http.MethodPut, c.path, c.body); status != c.status || !strings.Contains(answered, c.says) {
			t.Errorf("%s: answered %d %s, want %d saying %q", name, status, answered, c.status, c.says)
		}
	}
	// Connecting is a person's decision: an API key or an agent cannot.
	for _, method := range []principal.Method{principal.MethodPersonalAccessToken} {
		h.caller = principal.Principal{UserID: testpostgres.Alice, Method: method}
		for _, verb := range []string{http.MethodPut, http.MethodDelete} {
			if status, _ := h.send(verb, exaPath, `{"api_key": "fake-exa-key-123456789"}`); status != http.StatusForbidden {
				t.Errorf("%s by %v answered %d", verb, method, status)
			}
		}
		if status, _ := h.send(http.MethodPut, exaPath+"/uses", `{"uses": "own"}`); status != http.StatusForbidden {
			t.Errorf("a choice by %v answered %d", method, status)
		}
	}
	if rows.writes != 0 {
		t.Errorf("%d refused requests were stored", rows.writes)
	}
}

// A Browserbase account is connected with its project, checked first.
func TestABrowserbaseAccountIsConnectedWithItsProject(t *testing.T) {
	rows := &memoryRows{}
	h := newHarness(t, rows)
	status, answered := h.send(http.MethodPut, browserbasePath, `{"api_key": "fake-bb-key-000000", "project_id": "proj-1"}`)
	if status != http.StatusOK || !strings.Contains(answered, `"provider":"browserbase","server_key":false,"own_key":{"key_mask":`) ||
		!strings.Contains(answered, `"project_id":"proj-1"`) || rows.writes != 1 {
		t.Fatalf("connect: %d %s", status, answered)
	}
	if len(h.browser.asked) != 1 || h.browser.asked[0] != "fake-bb-key-000000/proj-1" {
		t.Errorf("Browserbase was asked %v", h.browser.asked)
	}
}

// The server's key is never shown: the list says only that there is one.
// An account whose own key is stored with the server's chosen is on the
// server's key, and its key's mask is still its own to see.
func TestTheServersKeyIsNeverShown(t *testing.T) {
	rows := &memoryRows{}
	h := newHarness(t, rows, map[string]bool{"exa": true, "tavily": false, Browserbase: true})
	status, answered := h.send(http.MethodGet, ListPath, "")
	if status != http.StatusOK || !strings.HasPrefix(answered, `{"providers":[{"provider":"exa","server_key":true,"own_key":{"key_mask":"••••6789","project_id":null,"added_at":`) ||
		!strings.HasSuffix(answered, `"uses":"server"},{"provider":"tavily","server_key":false,"own_key":null,"uses":null},`+
			`{"provider":"browserbase","server_key":true,"own_key":null,"uses":"server"}]}`) {
		t.Fatalf("list: %d %s", status, answered)
	}
}

func TestRoutesRefuseAHalfSaidServerKeys(t *testing.T) {
	seal, _ := sealedsecret.New("fake-deployment-secret", sealedsecret.WebSearchKey)
	base := Routes{Rows: &memoryRows{}, Verifier: &verifier{}, Browser: &browserVerifier{}, Seal: seal,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for name, keys := range map[string]map[string]bool{
		"Browserbase not said": {"exa": true, "tavily": false},
		"a provider not one":   {"exa": true, "tavily": false, Browserbase: false, "bing": true},
	} {
		routes := base
		routes.ServerKeys = keys
		if routes.Check() == nil {
			t.Errorf("%s was taken", name)
		}
	}
}
