// Package websearchconnect is an account's keys for the built-in outside
// services the chat and the notebook research box use: Exa and Tavily
// (web search) and Browserbase (the browser for pages drawn by
// JavaScript).
//
//	GET    /api/v1/connectors/web-search                  every provider: the server has a key or not, the account's own key's mask, which is used
//	PUT    /api/v1/connectors/web-search/{provider}       add the account's own key (or replace it), checked first; it is then the one used
//	DELETE /api/v1/connectors/web-search/{provider}       remove the account's own key
//	PUT    /api/v1/connectors/web-search/{provider}/uses  choose which key is used: "server" or "own"
//
// # Whose key
//
// A deployment may give each service a key of its own (internal/config);
// any account may add its own key as well. Each account chooses, per
// service, which of the two its calls use, by the one rule every tier
// follows (soloclef_assistant/keychoice): without a key of its own it uses
// the server's, when there is one; adding a key chooses it; and nothing
// ever moves from one key to the other by itself. The server's key is
// never answered, masked or otherwise: the list says only that there is
// one.
//
// # How an account's key is kept
//
// A provider's key is added here, not by adding its MCP server, so the key
// is never dug out of whatever headers or address a server was saved with:
//
//   - the key is checked against the provider before it is saved, with the
//     very request the tools make (websearch.Verify, browserbase.Verify;
//     Browserbase's project with it), so a typo is said at the form and not
//     in the middle of a chat;
//   - it is stored sealed (sealedsecret, the web search purpose, bound to
//     the owner) and opened only for a use; no answer carries more of it
//     than its mask;
//   - adding, removing and choosing are a person's decision: a session
//     only, never an API key or an agent, as for an MCP server.
//
// Every statement names the owner (queries.sql).
package websearchconnect

import (
	"context"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/keychoice"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader/browserbase"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/websearch"
)

// The paths.
const (
	ListPath     = "/api/v1/connectors/web-search"
	ProviderPath = "/api/v1/connectors/web-search/{provider}"
	UsesPath     = "/api/v1/connectors/web-search/{provider}/uses"
)

// BodyRoutes is every route of this package that reads a small JSON body
// through the buffered reader, as "METHOD path" (cmd/api buffers them).
func BodyRoutes() []string { return []string{"PUT " + ProviderPath, "PUT " + UsesPath} }

// Served is every route of this package, as "METHOD path".
func Served() []string {
	return []string{"GET " + ListPath, "PUT " + ProviderPath, "DELETE " + ProviderPath, "PUT " + UsesPath}
}

// Browserbase is the browser's row and path name (websearch's stored name).
const Browserbase = websearch.BrowserbaseProvider

// Connected is an account's own key for one provider, as stored.
type Connected struct {
	Provider string
	KeyMask  string
	// ProjectID is a Browserbase account's project; "" for the others.
	ProjectID string
	// Uses is the account's choice between this key and the server's.
	Uses keychoice.Uses
	// ConnectedAt is when the key now stored was added.
	ConnectedAt time.Time
}

// Rows is the package's statements (store.go over Postgres).
type Rows interface {
	Connections(ctx context.Context, ownerID string) ([]Connected, error)
	// Connect stores a provider's sealed key (and Browserbase's project),
	// replacing one stored before, and chooses it.
	Connect(ctx context.Context, ownerID, provider, sealedKey, keyMask, projectID string) (Connected, error)
	// Choose sets which key the account uses for a provider it has a key
	// of its own for; found is false when it has none.
	Choose(ctx context.Context, ownerID, provider string, uses keychoice.Uses) (chosen Connected, found bool, err error)
	// Disconnect removes it; removed is false when there was none.
	Disconnect(ctx context.Context, ownerID, provider string) (removed bool, err error)
}

// Verifier asks a search provider whether a key is one it accepts
// (websearch.Search.Verify).
type Verifier interface {
	Verify(ctx context.Context, provider websearch.Provider, key string) error
}

// BrowserVerifier asks Browserbase whether an account's key and project
// are ones it accepts (browserbase.Verifier).
type BrowserVerifier interface {
	Verify(ctx context.Context, account browserbase.Account) error
}
