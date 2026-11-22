package jmapaccounts

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/jmapmail"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/mcptools"
)

// These tests stand up each JMAP server as its own loopback TLS server, so
// every server is its own origin as it is on the internet, and check what
// each was sent and what the rows were told.

// theAppPassword is the one password the fake servers accept.
const theAppPassword = "fake-app-password"

// fakeServer is a JMAP server: a session at /.well-known/jmap for the app
// password, and Mailbox/get on its API.
type fakeServer struct {
	server *httptest.Server
	origin string
	// api is the origin its session's URLs are on; "" is its own.
	api string

	mu       sync.Mutex
	received []string
	// secrets counts requests that carried an Authorization header.
	secrets int
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{}
	f.server = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	f.origin = f.server.URL
	return f
}

func (f *fakeServer) serve(response http.ResponseWriter, request *http.Request) {
	f.mu.Lock()
	f.received = append(f.received, request.URL.Path)
	if request.Header.Get("Authorization") != "" {
		f.secrets++
	}
	api := f.api
	f.mu.Unlock()
	if api == "" {
		api = f.origin
	}
	if _, password, ok := request.BasicAuth(); !ok || password != theAppPassword {
		response.WriteHeader(http.StatusUnauthorized)
		return
	}
	response.Header().Set("Content-Type", "application/json")
	switch request.URL.Path {
	case "/.well-known/jmap":
		_, _ = io.WriteString(response, `{"capabilities":{"urn:ietf:params:jmap:core":{},"urn:ietf:params:jmap:mail":{},"urn:ietf:params:jmap:submission":{}},`+
			`"accounts":{"A":{"name":"ada@example.test","accountCapabilities":{"urn:ietf:params:jmap:mail":{},"urn:ietf:params:jmap:submission":{}}}},`+
			`"primaryAccounts":{"urn:ietf:params:jmap:mail":"A"},"username":"ada@example.test","apiUrl":"`+api+`/jmap/"}`)
	case "/jmap/":
		_, _ = io.WriteString(response, `{"methodResponses":[["Mailbox/get",{"accountId":"A","list":[`+
			`{"id":"1","name":"Inbox","role":"inbox"},{"id":"2","name":"Sent","role":"sent"}]},"m"]],"sessionState":"s"}`)
	default:
		response.WriteHeader(http.StatusNotFound)
	}
}

// sentASecret reports whether any request to this server carried the
// password.
func (f *fakeServer) sentASecret() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.secrets > 0
}

func (f *fakeServer) paths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.received...)
}

// servers is the test's Network: each fake server by its origin, and
// anything else to the production policy, with a resolver that puts every
// name on a private address, so a request that escaped the fakes is
// refused the way a deployment refuses it.
type servers map[string]*fakeServer

func (n servers) Client(serverURL string) (*http.Client, error) {
	origin, err := jmapmail.Origin(serverURL)
	if err != nil {
		return nil, err
	}
	if fake, ok := n[origin]; ok {
		client := fake.server.Client()
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		return client, nil
	}
	return PublicNetwork{Internet: mcptools.PublicInternet{ConnectTimeout: time.Second,
		Resolve: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("10.1.2.3")}, nil
		}}}.Client(serverURL)
}

func network(all ...*fakeServer) servers {
	out := servers{}
	for _, fake := range all {
		out[fake.origin] = fake
	}
	return out
}

// memoryRows keeps saved mailboxes and recorded tests in memory: these
// tests are about what the server is asked and what is recorded, not about
// the table (the database test is).
type memoryRows struct {
	mu        sync.Mutex
	seal      Seal
	saved     map[string]stored
	tests     []string
	reconnect []string
}

func (m *memoryRows) Accounts(context.Context, string) ([]Account, error) { return nil, nil }

func (m *memoryRows) account(_ context.Context, _ string, accountID string) (stored, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.saved[accountID]
	if !ok {
		return stored{}, ErrNoAccount
	}
	return row, nil
}

func (m *memoryRows) MarkReconnect(_ context.Context, _ string, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reconnect = append(m.reconnect, accountID)
	return nil
}

func (m *memoryRows) RecordTest(_ context.Context, _ string, accountID, failure string, canSend *bool) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.saved[accountID]; !ok {
		return time.Time{}, ErrNoAccount
	}
	entry := "pass"
	if failure != "" {
		entry = "fail: " + failure
	} else if canSend == nil {
		entry = "pass without can_send"
	}
	m.tests = append(m.tests, entry)
	return time.Unix(1700000000, 0), nil
}

func (m *memoryRows) Save(_ context.Context, _ string, mailbox NewMailbox) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.saved == nil {
		m.saved = map[string]stored{}
	}
	account := Account{ID: "box", ServerURL: mailbox.ServerURL, Username: mailbox.Username, CanSend: mailbox.CanSend}
	m.saved["box"] = stored{Account: account, Sealed: mailbox.Sealed}
	return account, nil
}

func (m *memoryRows) Remove(_ context.Context, _ string, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.saved[accountID]; !ok {
		return ErrNoAccount
	}
	delete(m.saved, accountID)
	return nil
}

const ada = "aaaaaaaa-0000-4000-8000-000000000001"

// mailOver is a Mail over the fake servers and memory rows.
func mailOver(t *testing.T, n servers) (*Mail, *memoryRows) {
	t.Helper()
	seal, err := NewSeal("deployment-secret")
	if err != nil {
		t.Fatal(err)
	}
	rows := &memoryRows{seal: seal}
	mail := &Mail{SignIn: SignIn{Rows: rows, Seal: seal, Now: time.Now, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
		Client: jmapmail.Client{Network: n, Timeout: 5 * time.Second, AttachmentTimeout: 5 * time.Second}}
	if err := mail.Check(); err != nil {
		t.Fatal(err)
	}
	return mail, rows
}

func TestAnAppPasswordConnectsWithOneRequestAndIsSealed(t *testing.T) {
	own := newFakeServer(t)
	mail, rows := mailOver(t, network(own))
	account, err := mail.ConnectAppPassword(context.Background(), ada, "", own.origin, "ada@example.test", theAppPassword)
	if err != nil || !account.CanSend || account.ServerURL != own.origin {
		t.Fatalf("connect = %+v, %v", account, err)
	}
	if got := own.paths(); len(got) != 1 || got[0] != "/.well-known/jmap" {
		t.Fatalf("the server received %v", got)
	}
	if sealed := rows.saved["box"].Sealed; sealed == "" || strings.Contains(sealed, theAppPassword) {
		t.Fatalf("stored in the clear or not at all: %q", sealed)
	}
}

func TestAWrongAppPasswordStoresNothing(t *testing.T) {
	own := newFakeServer(t)
	mail, rows := mailOver(t, network(own))
	_, err := mail.ConnectAppPassword(context.Background(), ada, "", own.origin, "ada@example.test", "wrong")
	if !jmapmail.IsSignInRefused(err) || len(rows.saved) != 0 {
		t.Fatalf("a wrong password: %v, saved %v", err, rows.saved)
	}
}

// A session that names another origin as the server's own is refused with
// that origin, and the password is never sent there.
func TestAnAppPasswordIsNeverSentToAnotherOrigin(t *testing.T) {
	typed, other := newFakeServer(t), newFakeServer(t)
	typed.api = other.origin
	mail, rows := mailOver(t, network(typed, other))
	_, err := mail.ConnectAppPassword(context.Background(), ada, "", typed.origin, "ada@example.test", theAppPassword)
	var failure *jmapmail.Failure
	if !errors.As(err, &failure) || !strings.Contains(failure.Message, "calls itself "+other.origin) {
		t.Fatalf("not the session's refusal: %v", err)
	}
	if other.sentASecret() || len(rows.saved) != 0 {
		t.Errorf("the password went to %s, or a mailbox was stored (%+v)", other.origin, rows.saved)
	}
}

func TestATestIsRecordedPassOrFail(t *testing.T) {
	own := newFakeServer(t)
	mail, rows := mailOver(t, network(own))
	ctx := context.Background()
	account, err := mail.ConnectAppPassword(ctx, ada, "", own.origin, "ada@example.test", theAppPassword)
	if err != nil {
		t.Fatal(err)
	}
	probe, err := mail.Test(ctx, ada, account.ID)
	if err != nil || probe.Mailboxes != 2 || !probe.CanSend || probe.Tested.IsZero() {
		t.Fatalf("test = %+v, %v", probe, err)
	}
	// The password is deleted at the server: the test fails, is recorded
	// with the reason, and marks the mailbox to be reconnected.
	sealed, _ := rows.seal.Close(ada, Secrets{Password: "deleted"})
	rows.saved[account.ID] = stored{Account: account, Sealed: sealed}
	if _, err := mail.Test(ctx, ada, account.ID); !jmapmail.IsSignInRefused(err) {
		t.Fatalf("a refused test: %v", err)
	}
	if len(rows.tests) != 2 || rows.tests[0] != "pass" || !strings.HasPrefix(rows.tests[1], "fail: ") {
		t.Fatalf("recorded %v", rows.tests)
	}
	if len(rows.reconnect) != 1 {
		t.Fatalf("not marked to reconnect: %v", rows.reconnect)
	}
}

func TestAMailboxMarkedToReconnectIsNeverOpened(t *testing.T) {
	own := newFakeServer(t)
	mail, rows := mailOver(t, network(own))
	// A row as an earlier sign-in left it: tokens, not a password, and
	// marked to reconnect.
	sealed, _ := rows.seal.Close(ada, Secrets{})
	rows.saved = map[string]stored{"old": {Account: Account{ID: "old", ServerURL: own.origin, Username: "ada@example.test",
		NeedsReconnect: true}, Sealed: sealed}}
	_, err := mail.Open(context.Background(), ada, "old")
	var failure *jmapmail.Failure
	if !errors.As(err, &failure) || !failure.SignIn || failure.Message != ReconnectMessage || own.sentASecret() {
		t.Fatalf("open of a row to reconnect: %v", err)
	}
	// Unmarked but without a password (damaged), it is still refused
	// before anything is sent.
	rows.saved["old"] = stored{Account: Account{ID: "old", ServerURL: own.origin, Username: "ada@example.test"}, Sealed: sealed}
	if _, err := mail.Open(context.Background(), ada, "old"); !jmapmail.IsSignInRefused(err) || own.sentASecret() {
		t.Fatalf("open of a row without a password: %v", err)
	}
}

func TestDisconnectRemovesTheRow(t *testing.T) {
	own := newFakeServer(t)
	mail, rows := mailOver(t, network(own))
	ctx := context.Background()
	account, err := mail.ConnectAppPassword(ctx, ada, "", own.origin, "ada@example.test", theAppPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := mail.Disconnect(ctx, ada, account.ID); err != nil || len(rows.saved) != 0 {
		t.Fatalf("disconnect: %v, %v", err, rows.saved)
	}
	if err := mail.Disconnect(ctx, ada, account.ID); !IsNoAccount(err) {
		t.Fatalf("a second disconnect: %v", err)
	}
}
