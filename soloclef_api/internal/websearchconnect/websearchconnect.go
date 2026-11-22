// Package websearchconnect is an account's connections to the outside
// services the chat and the notebook research box use with a key: Exa and
// Tavily (web search) and Browserbase (the browser for pages drawn by
// JavaScript).
//
//	GET    /api/v1/connectors/web-search              every provider: its key mode, connected or not, the key's mask
//	PUT    /api/v1/connectors/web-search/{provider}   connect one (or replace its key), checked first
//	DELETE /api/v1/connectors/web-search/{provider}   disconnect one
//
// # Whose key: the deployment's key mode
//
// Each provider has a key mode the deployment sets (internal/config,
// keymode): server, the deployment's own key for everyone, which no
// account can see, replace or remove; or user, each account's own key,
// connected here. Browserbase may also be off. The list says each
// provider's mode, and for a server-mode one never anything of the key; a
// connect or a disconnect of a provider that is not in user mode is
// refused. Keys an account stored while a provider was in user mode stay
// in the table, unread, and come back if the deployment returns to user.
//
// # How an account's key is kept
//
// A provider is connected here, not by adding its MCP server, so the key
// is never dug out of whatever headers or address a server was saved with:
//
//   - the key is checked against the provider before it is saved, with the
//     very request the tools make (websearch.Verify, browserbase.Verify), so
//     a typo is said at the form and not in the middle of a chat;
//   - it is stored sealed (sealedsecret, the web search purpose, bound to
//     the owner) and opened only for a use; no answer carries more of it
//     than its mask;
//   - connecting and disconnecting are a person's decision: a session only,
//     never an API key or an agent, as for an MCP server.
//
// Every statement names the owner (queries.sql).
package websearchconnect

import (
	"context"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader/browserbase"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/websearch"
)

// The paths.
const (
	ListPath     = "/api/v1/connectors/web-search"
	ProviderPath = "/api/v1/connectors/web-search/{provider}"
)

// BodyRoutes is every route of this package that reads a small JSON body
// through the buffered reader, as "METHOD path" (cmd/api buffers them).
func BodyRoutes() []string { return []string{"PUT " + ProviderPath} }

// Served is every route of this package, as "METHOD path".
func Served() []string {
	return []string{"GET " + ListPath, "PUT " + ProviderPath, "DELETE " + ProviderPath}
}

// Browserbase is the browser's row and path name (websearch's stored name).
const Browserbase = websearch.BrowserbaseProvider

// Connected is one provider's connection as stored.
type Connected struct {
	Provider string
	KeyMask  string
	// ProjectID is a Browserbase account's project; "" for the others.
	ProjectID string
	// ConnectedAt is when the key now stored was connected.
	ConnectedAt time.Time
}

// Rows is the package's statements (store.go over Postgres).
type Rows interface {
	Connections(ctx context.Context, ownerID string) ([]Connected, error)
	// Connect stores a provider's sealed key (and Browserbase's project),
	// replacing one stored before.
	Connect(ctx context.Context, ownerID, provider, sealedKey, keyMask, projectID string) (Connected, error)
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
