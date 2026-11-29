package httptransport_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/httptransport"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/keycheck"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/keyscope"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/mcpserver"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/settings"
)

// verdicts stands in for the API's key check: each key has a fixed answer,
// and a key it does not list is the API being unreachable.
type verdicts map[string]keycheck.Verdict

// allAccess is the scope every working key here has, unless scopedKeys
// names another.
var allAccess = keyscope.Scope{Access: "all"}

// scopedKeys are the working keys with a scope of their own.
var scopedKeys = map[string]keyscope.Scope{
	"sc_pat_reader": {Access: "read", Groups: []string{"notes_search", "pubmed"}},
}

func (v verdicts) Check(_ context.Context, key string) (keycheck.Answer, error) {
	verdict, known := v[key]
	if !known {
		return keycheck.Answer{}, keycheck.ErrUnavailable
	}
	if verdict != keycheck.Valid {
		return keycheck.Answer{Verdict: verdict}, nil
	}
	scope, scoped := scopedKeys[key]
	if !scoped {
		scope = allAccess
	}
	return keycheck.Answer{Verdict: verdict, Scope: scope}, nil
}

// probeKeys is what the transport tests' API says: sc_pat_probe and
// sc_pat_remote work.
var probeKeys = verdicts{"sc_pat_probe": keycheck.Valid, "sc_pat_remote": keycheck.Valid, "sc_pat_revoked": keycheck.Invalid, "sc_pat_off": keycheck.AccessOff, "sc_pat_reader": keycheck.Valid}

func served(t *testing.T, configuration settings.Settings) *httptest.Server {
	t.Helper()
	server, _, err := mcpserver.Build(configuration)
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(httptransport.Build(server, probeKeys))
	t.Cleanup(front.Close)
	return front
}

// keysOnly is a backend nothing answers on: these tests stop at the
// transport.
func keysOnly() settings.Settings {
	return settings.Settings{
		BaseURL:        "http://127.0.0.1:1",
		APIPrefix:      "/api/v1",
		TimeoutSeconds: 1,
	}
}

func post(t *testing.T, address string, header, value string) (int, http.Header, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), "POST", address,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if header != "" {
		request.Header.Set(header, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Header, string(body)
}

// A keyless request gets a plain 401 that says how to send a key, and no
// challenge: there is no sign-in to point a client at.
func TestAKeylessRequestIsToldToSendAKey(t *testing.T) {
	front := served(t, keysOnly())
	status, headers, body := post(t, front.URL+"/mcp", "", "")
	if status != 401 {
		t.Errorf("status %d, want 401", status)
	}
	if challenge := headers.Get("WWW-Authenticate"); challenge != "" {
		t.Errorf("a challenge was sent: %s", challenge)
	}
	const want = `{"error":"unauthorized","message":"Missing Soloclef Notes API key. ` +
		`Send 'Authorization: Bearer sc_pat_...' (or an X-API-Key header)."}`
	if body != want {
		t.Errorf("body is\n %s\nwant\n %s", body, want)
	}
}

// A client that cannot set Authorization sends the key as X-API-Key instead.
func TestAKeyMayArriveInEitherHeader(t *testing.T) {
	front := served(t, keysOnly())
	for _, each := range []struct{ header, value string }{
		{"Authorization", "Bearer sc_pat_probe"},
		{"X-API-Key", "sc_pat_probe"},
	} {
		status, _, _ := post(t, front.URL+"/mcp", each.header, each.value)
		if status != 200 {
			t.Errorf("%s: status %d, want the request to get through", each.header, status)
		}
	}
}

// A key the API refuses is refused before any MCP message is answered: a
// revoked key is a 401 with a Bearer challenge, an account with API access off
// a 403, and a key the API could not judge a 503 (never let through).
func TestAKeyTheAPIRefusesNeverReachesTheEndpoint(t *testing.T) {
	front := served(t, keysOnly())
	for _, each := range []struct {
		key, code, challenge string
		status               int
	}{
		{"sc_pat_revoked", "invalid_token", `Bearer error="invalid_token"`, 401},
		{"sc_pat_off", "api_access_off", "", 403},
		{"sc_pat_unreachable", "unavailable", "", 503},
	} {
		status, headers, body := post(t, front.URL+"/mcp", "Authorization", "Bearer "+each.key)
		if status != each.status || !strings.Contains(body, `"error":"`+each.code+`"`) {
			t.Errorf("%s: %d %s, want %d %s", each.key, status, body, each.status, each.code)
		}
		if challenge := headers.Get("WWW-Authenticate"); !strings.HasPrefix(challenge, each.challenge) || (each.challenge == "" && challenge != "") {
			t.Errorf("%s: challenge %q, want %q", each.key, challenge, each.challenge)
		}
	}
}

// An Authorization header whose scheme is not Bearer carries no credential, and
// neither does an empty bearer.
func TestANonBearerOrEmptyCredentialIsNoCredential(t *testing.T) {
	front := served(t, keysOnly())
	for _, value := range []string{"Bearer ", "Bearer    ", "Basic abc123"} {
		status, _, _ := post(t, front.URL+"/mcp", "Authorization", value)
		if status != 401 {
			t.Errorf("%q: status %d, want 401", value, status)
		}
	}
}

// The health probe is read with no credential; the OAuth discovery
// documents some clients probe first are not served at all, so no client is
// pointed at a sign-in that does not exist.
func TestOnlyTheHealthProbeNeedsNoCredential(t *testing.T) {
	front := served(t, keysOnly())
	response, err := http.Get(front.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 200 || string(body) != `{"status":"ok"}` {
		t.Errorf("the probe answered %d %s", response.StatusCode, body)
	}
	for _, path := range []string{
		"/.well-known/oauth-protected-resource",
		"/.well-known/oauth-protected-resource/mcp",
		"/.well-known/oauth-authorization-server",
	} {
		// With a key, so the answer is the router's and not the key check's.
		request, _ := http.NewRequest(http.MethodGet, front.URL+path, nil)
		request.Header.Set("Authorization", "Bearer sc_pat_probe")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("%s answered %d, want 404", path, response.StatusCode)
		}
	}
}

// A keyless browser preflight is answered before the credential check, and the
// session id is exposed so a browser-based client can read it.
func TestAPreflightIsAnsweredWithoutACredential(t *testing.T) {
	front := served(t, keysOnly())
	request, err := http.NewRequestWithContext(context.Background(), "OPTIONS",
		front.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		t.Errorf("preflight answered %d", response.StatusCode)
	}
	if exposed := response.Header.Get("Access-Control-Expose-Headers"); exposed != "Mcp-Session-Id" {
		t.Errorf("exposed headers are %q", exposed)
	}
}

// rpc posts one JSON-RPC message with the key and returns the SSE body.
func rpc(t *testing.T, address, key, message string) string {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), "POST", address, strings.NewReader(message))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Authorization", "Bearer "+key)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// A read-only key is listed only its tools, and a call to another tool is
// refused in words before it reaches the API; a full-access key is listed
// every tool.
func TestAKeyIsListedAndAllowedOnlyItsScopesTools(t *testing.T) {
	front := served(t, keysOnly())
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

	limited := rpc(t, front.URL+"/mcp", "sc_pat_reader", list)
	for _, tool := range []string{"soloclef_search_knowledge_base", "soloclef_pubmed_search"} {
		if !strings.Contains(limited, `"name":"`+tool+`"`) {
			t.Errorf("the read-only key is not listed %s: %s", tool, limited)
		}
	}
	for _, tool := range []string{"soloclef_add_document", "soloclef_delete_document", "soloclef_arxiv_search", "soloclef_get_document"} {
		if strings.Contains(limited, `"name":"`+tool+`"`) {
			t.Errorf("the read-only key is listed %s", tool)
		}
	}
	full := rpc(t, front.URL+"/mcp", "sc_pat_probe", list)
	if strings.Count(full, `"name":"soloclef_`) != 10 {
		t.Errorf("the full-access key is listed %d tools", strings.Count(full, `"name":"soloclef_`))
	}

	refused := rpc(t, front.URL+"/mcp", "sc_pat_reader",
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"soloclef_delete_document","arguments":{"document_id":1}}}`)
	if !strings.Contains(refused, `"isError":true`) || !strings.Contains(refused, "does not have access to this tool") {
		t.Errorf("a delete by the read-only key: %s", refused)
	}
}
