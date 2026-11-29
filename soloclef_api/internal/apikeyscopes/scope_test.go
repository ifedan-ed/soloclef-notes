package apikeyscopes

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// served stands for the API's routes: every route a group opens, and
// routes beside them that no group opens, including one ("/documents/search")
// that a wildcard route's path would also match.
var served = append(Patterns(),
	http.MethodGet+" /api/v1/documents/search",
	http.MethodGet+" /api/v1/threads",
	http.MethodGet+" /api/v1/users/me/settings",
	http.MethodPost+" /api/v1/pats",
)

var route = Routes(served...)

// call is one request, and the scope question it asks.
type call struct{ method, path string }

func (c call) allowedBy(scope Scope) bool {
	return scope.Allows(route(httptest.NewRequest(c.method, c.path, nil)))
}

func request(method, path string) call { return call{method, path} }

// A read-only key reaches the reads of its groups and nothing else: not the
// writes, not another group's routes, not the rest of the API.
func TestAReadOnlyKeyReachesOnlyItsGroupsReads(t *testing.T) {
	scope := Scope{Access: AccessRead, Tools: []Tool{NotesSearch, DocumentsRead, PubMed}}
	for _, allowed := range []call{
		request(http.MethodPost, "/api/v1/documents/search-semantic"),
		request(http.MethodGet, "/api/v1/documents"),
		request(http.MethodGet, "/api/v1/documents/42"),
		request(http.MethodPost, "/api/v1/academic-search/pubmed"),
		request(http.MethodGet, CurrentPath),
	} {
		if !allowed.allowedBy(scope) {
			t.Errorf("%s %s refused", allowed.method, allowed.path)
		}
	}
	for _, refused := range []call{
		request(http.MethodPost, "/api/v1/documents"),
		request(http.MethodDelete, "/api/v1/documents/42"),
		request(http.MethodPost, "/api/v1/documents/42/save"),
		request(http.MethodPost, "/api/v1/documents/fileupload"),
		request(http.MethodPost, "/api/v1/academic-search/arxiv"),
		request(http.MethodGet, "/api/v1/users/me/settings"),
		request(http.MethodGet, "/api/v1/threads"),
		request(http.MethodGet, "/api/v1/documents/search"),
		request(http.MethodPost, "/api/v1/pats"),
		request(http.MethodGet, "/api/v1/no-such-route"),
	} {
		if refused.allowedBy(scope) {
			t.Errorf("%s %s allowed", refused.method, refused.path)
		}
	}
}

// A read-and-write key given the document-changing group may add, save,
// upload and delete documents.
func TestAWriteKeyReachesTheDocumentChanges(t *testing.T) {
	scope := Scope{Access: AccessWrite, Tools: []Tool{DocumentsWrite}}
	for _, allowed := range []call{
		request(http.MethodPost, "/api/v1/documents"),
		request(http.MethodDelete, "/api/v1/documents/42"),
		request(http.MethodPost, "/api/v1/documents/42/save"),
		request(http.MethodPost, "/api/v1/documents/fileupload"),
	} {
		if !allowed.allowedBy(scope) {
			t.Errorf("%s %s refused", allowed.method, allowed.path)
		}
	}
	if request(http.MethodGet, "/api/v1/documents").allowedBy(scope) {
		t.Error("a write group alone opened the document list")
	}
}

// A full-access key reaches everything, as every key did before scopes.
func TestAnAllAccessKeyReachesEverything(t *testing.T) {
	scope := Scope{Access: AccessAll}
	for _, path := range []string{"/api/v1/threads", "/api/v1/users/me/settings", "/api/v1/documents"} {
		if !request(http.MethodGet, path).allowedBy(scope) {
			t.Errorf("GET %s refused", path)
		}
	}
}

// A row the database should never hold (a read-only key with the writing
// group, an unknown level) is no access, never full access.
func TestAnImpossibleScopeAllowsNothing(t *testing.T) {
	for _, scope := range []Scope{
		{Access: AccessRead, Tools: []Tool{DocumentsWrite}},
		{Access: "admin", Tools: []Tool{PubMed}},
		{Access: AccessRead},
		{Access: "", Tools: nil},
		{Access: AccessAll, Tools: []Tool{PubMed}},
	} {
		if request(http.MethodPost, "/api/v1/academic-search/pubmed").allowedBy(scope) {
			t.Errorf("%+v allowed a search", scope)
		}
		if !request(http.MethodGet, CurrentPath).allowedBy(scope) {
			t.Errorf("%+v cannot describe itself", scope)
		}
	}
}

// Every group in the catalogue opens at least one route, and every route
// is a pattern the standard library accepts (a bad one panics at start).
func TestEveryGroupOpensRoutes(t *testing.T) {
	for _, g := range catalogue {
		if len(g.routes) == 0 {
			t.Errorf("%s opens no route", g.tool)
		}
	}
	if len(Tools()) != 6 {
		t.Errorf("groups: %v", Tools())
	}
}

func TestNormalisedIsCatalogueOrderOnce(t *testing.T) {
	got := Scope{Access: AccessRead, Tools: []Tool{Preprints, NotesSearch, Preprints}}.Normalised()
	if len(got.Tools) != 2 || got.Tools[0] != NotesSearch || got.Tools[1] != Preprints {
		t.Errorf("got %v", got.Tools)
	}
	if all := (Scope{Access: AccessAll}).Normalised(); all.Tools == nil || len(all.Tools) != 0 {
		t.Errorf("all access tools: %#v", all.Tools)
	}
}
