// Package apikeyscopes decides what an API key may do.
//
// A key has a level (Access) and, below the full level, the tool groups it
// may use (Tool). Each group opens a fixed list of routes: the REST calls the
// MCP server's tools of that group make. A limited key reaches those routes
// and the route that describes the key itself (CurrentPath), and nothing
// else; a full-access key reaches every route an API key ever could.
//
// The decision is made once, inside the gate, for every request a key makes
// (guard.go), so no route asks and a route added later is closed to a
// limited key until a group names it. The MCP server reads the same scope
// (CurrentPath) to list only the tools a key may call, but the API's refusal
// here is what makes a scope hold: a client that skips the MCP server and
// calls REST directly meets the same rule.
package apikeyscopes

import (
	"net/http"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/academicsearch"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/documentdeletion"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/documentlibrary"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/documentsearch"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/uploads"
)

// Access is a key's level, as personal_access_tokens.access stores it.
type Access string

const (
	// AccessAll is every route an API key can reach: what every key made
	// before scopes existed has, and what a script or agent given the whole
	// account is made with.
	AccessAll Access = "all"
	// AccessRead is the read groups listed on the key, and no change.
	AccessRead Access = "read"
	// AccessWrite is the groups listed on the key, which may include
	// changing documents.
	AccessWrite Access = "write"
)

// Tool is one group of tools a limited key may be given, as
// personal_access_tokens.tools stores it. The names are the database's
// (00036_api_key_scopes.sql checks them) and the MCP server's
// (soloclef_mcp_go/internal/keyscope maps each to its tools).
type Tool string

const (
	NotesSearch    Tool = "notes_search"
	DocumentsRead  Tool = "documents_read"
	DocumentsWrite Tool = "documents_write"
	PubMed         Tool = "pubmed"
	Arxiv          Tool = "arxiv"
	Preprints      Tool = "preprints"
)

// group is a Tool's place in the catalogue: whether it changes anything, and
// the routes it opens ("METHOD /path" patterns, as http.ServeMux reads them).
type group struct {
	tool   Tool
	writes bool
	routes []string
}

// catalogue is every group, in the order the settings page lists them.
// Each route is taken from the package that serves it, so a path that moves
// moves here too.
var catalogue = []group{
	{tool: NotesSearch, routes: []string{
		http.MethodPost + " " + documentsearch.Path,
	}},
	{tool: DocumentsRead, routes: []string{
		http.MethodGet + " " + documentlibrary.ListPath,
		http.MethodGet + " " + documentlibrary.OnePath,
	}},
	{tool: DocumentsWrite, writes: true, routes: []string{
		http.MethodPost + " " + documentlibrary.ListPath,
		http.MethodPost + " " + documentlibrary.SavePath,
		http.MethodPost + " " + uploads.Path,
		http.MethodDelete + " " + documentdeletion.Path,
	}},
	{tool: PubMed, routes: []string{http.MethodPost + " " + academicsearch.PubMedPath}},
	{tool: Arxiv, routes: []string{http.MethodPost + " " + academicsearch.ArxivPath}},
	{tool: Preprints, routes: []string{http.MethodPost + " " + academicsearch.PreprintPath}},
}

// Tools is every group's name, in catalogue order.
func Tools() []Tool {
	names := make([]Tool, len(catalogue))
	for i, g := range catalogue {
		names[i] = g.tool
	}
	return names
}

func find(tool Tool) (group, bool) {
	for _, g := range catalogue {
		if g.tool == tool {
			return g, true
		}
	}
	return group{}, false
}

// Patterns is every route some group opens, and CurrentPath: the routes a
// limited key can ever reach. The API's own test checks each is one it
// serves, so a route that moves without its group following is a failing
// test and not a tool that silently stops working.
func Patterns() []string {
	patterns := []string{currentPattern}
	for _, g := range catalogue {
		patterns = append(patterns, g.routes...)
	}
	return patterns
}
