package apikeyscopes

import (
	"net/http"
	"slices"
)

// CurrentPath is the route a key reads its own scope from. Every key may
// call it: it is how a client (the MCP server) learns what to offer.
const CurrentPath = "/api/v1/pats/current"

// Scope is what one key may do.
type Scope struct {
	Access Access
	// Tools is empty for AccessAll and has at least one group otherwise
	// (Check).
	Tools []Tool
}

// The refusals of a scope a create asks for. The settings page never sends
// one of these; they are the answer to a hand-written request.
const (
	unknownAccess     = "Access must be all, read or write"
	unknownTool       = "Unknown tool group"
	allTakesNoTools   = "A key with all access lists no tool groups"
	limitedNeedsTools = "Choose at least one tool group"
	readCannotWrite   = "A read-only key cannot change documents"
)

// Check is the reason a scope cannot be stored, or "" when it can. It is the
// rule ck_personal_access_tokens_tools_fit holds the table to, said in words
// a person can act on, and checked first so the database's refusal is
// never what answers a request.
func (s Scope) Check() string {
	switch s.Access {
	case AccessAll:
		if len(s.Tools) > 0 {
			return allTakesNoTools
		}
		return ""
	case AccessRead, AccessWrite:
	default:
		return unknownAccess
	}
	if len(s.Tools) == 0 {
		return limitedNeedsTools
	}
	for _, tool := range s.Tools {
		g, known := find(tool)
		if !known {
			return unknownTool + ": " + string(tool)
		}
		if g.writes && s.Access == AccessRead {
			return readCannotWrite
		}
	}
	return ""
}

// Normalised is the scope with its groups in catalogue order and each once,
// so two keys given the same groups in a different order are stored alike.
func (s Scope) Normalised() Scope {
	if s.Access == AccessAll {
		return Scope{Access: AccessAll, Tools: []Tool{}}
	}
	ordered := make([]Tool, 0, len(s.Tools))
	for _, tool := range Tools() {
		if slices.Contains(s.Tools, tool) {
			ordered = append(ordered, tool)
		}
	}
	return Scope{Access: s.Access, Tools: ordered}
}

// FromStored reads the two columns as they come from the database.
func FromStored(access string, tools []string) Scope {
	scope := Scope{Access: Access(access), Tools: make([]Tool, len(tools))}
	for i, tool := range tools {
		scope.Tools[i] = Tool(tool)
	}
	return scope
}

// Stored is the scope as the two columns take it.
func (s Scope) Stored() (string, []string) {
	tools := make([]string, len(s.Tools))
	for i, tool := range s.Tools {
		tools[i] = string(tool)
	}
	return string(s.Access), tools
}

// Allows reports whether a key with this scope may use the route a request
// matched, given as the "METHOD /path" pattern the API's router chose for it
// (Routes). Matching is by that pattern, never by the path alone: a group
// that opens "/api/v1/documents/{document_id}" must not open
// "/api/v1/documents/search", which the router serves as a route of its own.
//
// A scope that fails Check allows nothing beyond CurrentPath: a row the
// database should never hold is treated as no access, not as full access.
func (s Scope) Allows(pattern string) bool {
	if pattern == currentPattern {
		return true
	}
	if s.Access == AccessAll && len(s.Tools) == 0 {
		return true
	}
	if pattern == "" || s.Check() != "" {
		return false
	}
	for _, tool := range s.Tools {
		g, _ := find(tool)
		if slices.Contains(g.routes, pattern) {
			return true
		}
	}
	return false
}

// currentPattern is CurrentPath as the router names it.
const currentPattern = http.MethodGet + " " + CurrentPath

// Routes names the route a request matches among the API's served routes
// ("METHOD /path" patterns), the way the API's router matches it: the
// standard library's mux with the same patterns, so precedence (a literal
// segment over a wildcard) is the router's own. "" is no route.
func Routes(served ...string) func(*http.Request) string {
	mux := http.NewServeMux()
	for _, pattern := range served {
		mux.Handle(pattern, http.NotFoundHandler())
	}
	return func(request *http.Request) string {
		_, pattern := mux.Handler(request)
		return pattern
	}
}
