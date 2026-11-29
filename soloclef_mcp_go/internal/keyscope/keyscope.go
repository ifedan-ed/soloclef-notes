// Package keyscope holds what the caller's API key may do, for the life of
// one request, and turns it into the tools this server offers that caller.
//
// The API decides a key's scope and refuses every call outside it
// (soloclef_api/internal/apikeyscopes); this package only makes the same
// answer visible earlier: tools/list shows a client the tools its key may
// call, and tools/call refuses the others in words, rather than letting a
// model choose a tool whose every call would be refused.
package keyscope

import (
	"context"
	"slices"
)

// Scope is a key's scope as the API's GET /pats/current answers it.
type Scope struct {
	// Access is "all", "read" or "write".
	Access string
	// Groups are the tool groups of a "read" or "write" key; empty for
	// "all".
	Groups []string
}

// toolsOf is which of this server's tools each of the API's tool groups
// opens: the group opens exactly the REST routes these tools call
// (apikeyscopes' catalogue), so a tool listed here works for a key given
// its group. A group the API adds later and this table does not know opens
// no tool here until it is added.
var toolsOf = map[string][]string{
	"notes_search":    {"soloclef_search_knowledge_base"},
	"documents_read":  {"soloclef_list_documents", "soloclef_get_document"},
	"documents_write": {"soloclef_add_document", "soloclef_upload_file", "soloclef_update_document", "soloclef_delete_document"},
	"pubmed":          {"soloclef_pubmed_search"},
	"arxiv":           {"soloclef_arxiv_search"},
	"preprints":       {"soloclef_preprint_search"},
}

// Allows reports whether a key with this scope may call the tool.
func (s Scope) Allows(tool string) bool {
	if s.Access == "all" && len(s.Groups) == 0 {
		return true
	}
	if s.Access != "read" && s.Access != "write" {
		// Not a level the API answers: nothing, never everything.
		return false
	}
	for _, group := range s.Groups {
		if slices.Contains(toolsOf[group], tool) {
			return true
		}
	}
	return false
}

type contextKey struct{}

// Bind attaches the caller's scope to a request's context.
func Bind(ctx context.Context, scope Scope) context.Context {
	return context.WithValue(ctx, contextKey{}, scope)
}

// From is the scope bound to the request, and whether one was. Under stdio
// none is: the server runs as its one person with the key they configured,
// every tool is listed, and the API refuses a call outside that key's scope
// in its own words.
func From(ctx context.Context) (Scope, bool) {
	scope, bound := ctx.Value(contextKey{}).(Scope)
	return scope, bound
}

// Refusal is what a tool call outside the key's scope answers, as an errored
// tool result the model reads.
const Refusal = "This Soloclef Notes API key does not have access to this tool. " +
	"Make a key with that access in Settings, API keys."
