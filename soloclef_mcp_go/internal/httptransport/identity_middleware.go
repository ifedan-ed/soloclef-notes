// Package httptransport wraps the SDK's MCP endpoint with identity and CORS for
// the remote transport.
//
// CORS is outermost so a keyless browser preflight is answered before the
// identity check. /health is a public path, exempt from the credential check.
package httptransport

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/callercredential"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/keycheck"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/keyscope"
)

// KeyChecker is the API's verdict on a key (*keycheck.Checker).
type KeyChecker interface {
	Check(ctx context.Context, key string) (keycheck.Answer, error)
}

// What a refused caller is told. An agent's setup screen shows these words
// when it fails to connect, so each says what to do next.
const (
	missingKeyMessage = "Missing Soloclef Notes API key. Send 'Authorization: " +
		"Bearer sc_pat_...' (or an X-API-Key header)."
	invalidKeyMessage = "This Soloclef Notes API key is not valid: it is mistyped, " +
		"revoked or expired. Make a new one in Settings, API access."
	accessOffMessage = "API access is switched off for this Soloclef Notes account. " +
		"Turn it on in Settings, API access."
	unavailableMessage = "Soloclef Notes could not check the API key just now. Try again shortly."
)

// identityMiddleware establishes the caller's credential for each request, or
// refuses a request whose credential is missing or that the API refuses.
//
// The key is checked with the API before any MCP message is answered, so an
// agent with a bad key fails at initialize, where its setup shows the error,
// and not at its first tool call. The API stays the one judge (the check asks
// it, and every tool call is checked there again); this only makes its answer
// visible at connect time.
type identityMiddleware struct {
	next        http.Handler
	publicPaths map[string]bool
	keys        KeyChecker
}

func (m *identityMiddleware) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if m.publicPaths[request.URL.Path] {
		m.next.ServeHTTP(writer, request)
		return
	}
	credential := callercredential.FromHeaders(request.Header)
	if credential == "" {
		writeJSON(writer, 401, map[string]string{"error": "unauthorized", "message": missingKeyMessage})
		return
	}
	answer, err := m.keys.Check(request.Context(), credential)
	verdict := answer.Verdict
	switch {
	case err != nil:
		// Fail closed: a key the API could not judge is not let through, and
		// it is a 503, not a 401, so a client does not tell the person their
		// working key is wrong.
		slog.Warn("an API key could not be checked", "error", err)
		writeJSON(writer, http.StatusServiceUnavailable, map[string]string{
			"error": "unavailable", "message": unavailableMessage})
		return
	case verdict == keycheck.Invalid:
		// RFC 6750's challenge, with no resource_metadata: there is no
		// sign-in to point a client at, only a key to fix.
		writer.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", error_description="`+invalidKeyMessage+`"`)
		writeJSON(writer, http.StatusUnauthorized, map[string]string{
			"error": "invalid_token", "message": invalidKeyMessage})
		return
	case verdict == keycheck.AccessOff:
		// 403, as the API answers it: the key is genuine, and a new one
		// would not help.
		writeJSON(writer, http.StatusForbidden, map[string]string{
			"error": "api_access_off", "message": accessOffMessage})
		return
	}
	// The key and what it may do travel with the request: the REST client
	// sends the key on, and the server lists and allows only the tools of
	// its scope (internal/keyscope).
	ctx := callercredential.Bind(request.Context(), credential)
	ctx = keyscope.Bind(ctx, answer.Scope)
	m.next.ServeHTTP(writer, request.WithContext(ctx))
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	encoded, err := json.Marshal(body)
	if err != nil {
		http.Error(writer, "", http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = writer.Write(encoded)
}
