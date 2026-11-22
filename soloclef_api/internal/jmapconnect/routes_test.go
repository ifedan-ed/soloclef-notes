package jmapconnect

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/principal"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestbody"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/jmapaccounts"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/jmapmail"
)

const (
	ada = "aaaaaaaa-0000-4000-8000-000000000001"
	ben = "bbbbbbbb-0000-4000-8000-000000000002"
	box = "5a5a5a5a-0000-4000-8000-00000000000a"
)

// mailboxes stands in for jmapaccounts.Mail: Ada has one mailbox, the app
// password "fake-right" signs in, and what it was asked is kept.
type mailboxes struct {
	connected []string
}

var tested = time.Date(2026, 11, 20, 8, 30, 0, 0, time.UTC)

func (m *mailboxes) Accounts(_ context.Context, ownerID string) ([]jmapaccounts.Account, error) {
	if ownerID != ada {
		return nil, nil
	}
	return []jmapaccounts.Account{
		{ID: box, Label: "Work", ServerURL: "https://mail.example.test", Username: "ada@example.test",
			CanSend: true, LastTested: tested, CreatedAt: time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)},
		{ID: "other", Label: "Old", ServerURL: "https://mail.example.test", Username: "old@example.test",
			NeedsReconnect: true, LastTested: tested, LastTestError: "The mail server refused the sign-in."},
	}, nil
}

func (m *mailboxes) Test(_ context.Context, ownerID, accountID string) (jmapaccounts.Probe, error) {
	if ownerID != ada || accountID != box {
		return jmapaccounts.Probe{}, jmapaccounts.ErrNoAccount
	}
	return jmapaccounts.Probe{Mailboxes: 5, CanSend: true, Tested: tested}, nil
}

func (m *mailboxes) ConnectAppPassword(_ context.Context, ownerID, label, serverURL, username, password string) (jmapaccounts.Account, error) {
	m.connected = append(m.connected, ownerID+"|"+serverURL+"|"+username)
	if password != "fake-right" {
		return jmapaccounts.Account{}, &jmapmail.Failure{Message: "The mail server refused the sign-in.", SignIn: true}
	}
	return jmapaccounts.Account{ID: box, Label: label, ServerURL: serverURL, Username: username, LastTested: tested}, nil
}

func (m *mailboxes) Disconnect(_ context.Context, ownerID, accountID string) error {
	if ownerID != ada || accountID != box {
		return jmapaccounts.ErrNoAccount
	}
	return nil
}

type site struct {
	t       *testing.T
	boxes   *mailboxes
	handler http.Handler
	caller  *principal.Principal
}

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{t: t, boxes: &mailboxes{}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	routes := Routes{Mailboxes: s.boxes, Errors: errorenvelope.Writer{ReportURL: "https://notes.example.test/contact"}, Logger: logger}
	if err := routes.Check(); err != nil {
		t.Fatal(err)
	}
	api := humago.New(http.NewServeMux(), huma.DefaultConfig("test", "0"))
	routes.Register(api)
	withCaller := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.caller != nil {
			r = r.WithContext(principal.WithPrincipal(r.Context(), *s.caller))
		}
		api.Adapter().ServeHTTP(w, r)
	})
	// Every body these tests send decodes, so the middleware's other
	// branches are not reached.
	bodies := requestbody.Middleware{Covers: requestbody.CoveringRoutes(BodyRoutes()...)}
	s.handler = requestcontext.Middleware(logger, bodies.Wrap(withCaller))
	return s
}

func (s *site) do(caller *principal.Principal, method, path, body string) *httptest.ResponseRecorder {
	s.t.Helper()
	s.caller = caller
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	if strings.Contains(recorder.Body.String(), "fake-") {
		s.t.Fatalf("%s %s answered a credential: %s", method, path, recorder.Body.String())
	}
	return recorder
}

func session(userID string) *principal.Principal {
	return &principal.Principal{UserID: userID, Method: principal.MethodSession}
}

func apiKey(userID string) *principal.Principal {
	return &principal.Principal{UserID: userID, Method: principal.MethodPersonalAccessToken}
}

func TestAppPasswordMailboxes(t *testing.T) {
	s := newSite(t)
	body := `{"server_url":"https://mail.example.test","username":"ada@example.test","app_password":" fake-right ","label":"Mine"}`
	// Connecting stores a credential and makes this process connect: a
	// person in a session only.
	if got := s.do(apiKey(ada), http.MethodPost, AccountsPath, body); got.Code != http.StatusForbidden {
		t.Fatalf("an API key connected a mailbox: %d", got.Code)
	}
	if got := s.do(session(ada), http.MethodPost, AccountsPath, strings.Replace(body, "https://", "http://", 1)); got.Code != http.StatusBadRequest {
		t.Errorf("a plain-http server was taken: %d %s", got.Code, got.Body)
	}
	if got := s.do(session(ada), http.MethodPost, AccountsPath, `{"server_url":"https://mail.example.test"}`); got.Code != http.StatusUnprocessableEntity {
		t.Errorf("a form without its fields: %d", got.Code)
	}
	wrong := s.do(session(ada), http.MethodPost, AccountsPath, strings.Replace(body, "fake-right", "wrong", 1))
	if wrong.Code != http.StatusBadRequest || !strings.Contains(wrong.Body.String(), "refused the sign-in") {
		t.Errorf("a refused sign-in: %d %s", wrong.Code, wrong.Body)
	}
	added := s.do(session(ada), http.MethodPost, AccountsPath, body)
	var account shownAccount
	if added.Code != http.StatusCreated || json.Unmarshal(added.Body.Bytes(), &account) != nil || account.Label != "Mine" ||
		account.LastTestedAt == nil || *account.LastTestedAt != "2026-11-20T08:30:00Z" || account.LastTestError != nil {
		t.Fatalf("adding = %d %s", added.Code, added.Body)
	}
	listed := s.do(apiKey(ada), http.MethodGet, AccountsPath, "")
	var accounts []map[string]any
	if listed.Code != http.StatusOK || json.Unmarshal(listed.Body.Bytes(), &accounts) != nil || len(accounts) != 2 {
		t.Fatalf("list = %d %s", listed.Code, listed.Body)
	}
	if _, has := accounts[0]["auth"]; has || accounts[0]["can_send"] != true || accounts[0]["last_test_error"] != nil ||
		accounts[1]["last_test_error"] != "The mail server refused the sign-in." || accounts[1]["needs_reconnect"] != true ||
		accounts[1]["created_at"] != nil {
		t.Errorf("list = %s", listed.Body)
	}
	testedNow := s.do(session(ada), http.MethodPost, strings.Replace(AccountTestPath, "{account_id}", box, 1), "")
	if testedNow.Code != http.StatusOK || !strings.Contains(testedNow.Body.String(), `"mailbox_count":5`) ||
		!strings.Contains(testedNow.Body.String(), `"tested_at":"2026-11-20T08:30:00Z"`) {
		t.Errorf("test = %d %s", testedNow.Code, testedNow.Body)
	}
	if got := s.do(session(ben), http.MethodDelete, strings.Replace(AccountPath, "{account_id}", box, 1), ""); got.Code != http.StatusNotFound {
		t.Errorf("Ben removed Ada's mailbox: %d", got.Code)
	}
	removed := s.do(session(ada), http.MethodDelete, strings.Replace(AccountPath, "{account_id}", box, 1), "")
	if removed.Code != http.StatusNoContent || removed.Body.Len() != 0 {
		t.Errorf("remove = %d %s", removed.Code, removed.Body)
	}
}

// The sign-in path that was removed answers nothing: no route is left
// behind for a browser or a mail server to reach.
func TestNoOAuthRoutesAreServed(t *testing.T) {
	s := newSite(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/connectors/jmap/oauth"},
		{http.MethodPost, "/api/v1/connectors/jmap/oauth/connect"},
		{http.MethodGet, "/api/v1/auth/jmap/mail/connector/callback"},
		{http.MethodGet, "/api/v1/connectors/jmap/oauth-client.json"},
	} {
		if got := s.do(session(ada), route.method, route.path, ""); got.Code != http.StatusNotFound && got.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s answered %d", route.method, route.path, got.Code)
		}
	}
	if got := len(ServedRoutes()); got != 4 {
		t.Errorf("%d routes served", got)
	}
}
