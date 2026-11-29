package apikeyscopes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/principal"
)

// serve runs one request through the guard as the given caller and reports
// the status and whether the route behind it ran.
func serve(t *testing.T, caller *principal.Principal, method, path string) (int, bool, string) {
	t.Helper()
	ran := false
	handler := Guard{Route: route}.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		ran = true
		w.WriteHeader(http.StatusOK)
	}))
	r := httptest.NewRequest(method, path, nil)
	if caller != nil {
		r = r.WithContext(principal.WithPrincipal(r.Context(), *caller))
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w.Code, ran, w.Body.String()
}

func key(access string, tools ...string) *principal.Principal {
	return &principal.Principal{UserID: "u", Method: principal.MethodPersonalAccessToken, KeyID: 1,
		KeyAccess: access, KeyTools: tools}
}

// A read-only key cannot add or delete a document: the route never runs
// and the answer says what to do.
func TestTheGuardRefusesAReadOnlyKeysWrites(t *testing.T) {
	readOnly := key("read", "notes_search", "documents_read")
	for _, call := range [][2]string{
		{http.MethodPost, "/api/v1/documents"},
		{http.MethodDelete, "/api/v1/documents/9"},
	} {
		status, ran, body := serve(t, readOnly, call[0], call[1])
		if status != http.StatusForbidden || ran || !strings.Contains(body, "does not have access") {
			t.Errorf("%s %s: %d ran=%v %s", call[0], call[1], status, ran, body)
		}
	}
	if status, ran, _ := serve(t, readOnly, http.MethodGet, "/api/v1/documents/9"); status != http.StatusOK || !ran {
		t.Errorf("a read of its own group: %d ran=%v", status, ran)
	}
}

// A session, and a full-access key, pass whatever they ask; the guard
// never answers for a caller the gate did not resolve.
func TestTheGuardLeavesSessionsAndFullKeysAlone(t *testing.T) {
	session := &principal.Principal{UserID: "u", Method: principal.MethodSession, SessionID: "s"}
	for name, caller := range map[string]*principal.Principal{
		"session": session, "all-access key": key("all"), "no caller": nil,
	} {
		if status, ran, _ := serve(t, caller, http.MethodDelete, "/api/v1/documents/9"); status != http.StatusOK || !ran {
			t.Errorf("%s: %d ran=%v", name, status, ran)
		}
	}
}
