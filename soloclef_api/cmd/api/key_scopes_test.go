package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/apikeyscopes"
)

// Every route an API key's tool group opens is a route this API serves. A
// route that moved without its group following would leave the group's
// tool refused for every limited key; this says so at test time.
func TestEveryKeyScopeRouteIsServed(t *testing.T) {
	answered := set(servedRoutes())
	for _, pattern := range apikeyscopes.Patterns() {
		if _, ok := answered[pattern]; !ok {
			t.Errorf("%s opens to a limited key but is not served", pattern)
		}
	}
}

// The guard names a request's route among the real routes, so a literal
// beside a group's wildcard is the literal's, not the group's.
func TestTheKeyGuardMatchesTheRealRoutes(t *testing.T) {
	route := apikeyscopes.Routes(servedRoutes()...)
	scope := apikeyscopes.Scope{Access: apikeyscopes.AccessRead, Tools: []apikeyscopes.Tool{apikeyscopes.DocumentsRead}}
	for path, allowed := range map[string]bool{
		"/api/v1/documents/42":        true,
		"/api/v1/documents":           true,
		"/api/v1/documents/search":    false,
		"/api/v1/documents/42/chunks": false,
	} {
		got := scope.Allows(route(httptest.NewRequest(http.MethodGet, path, nil)))
		if got != allowed {
			t.Errorf("GET %s: allowed %v, want %v", path, got, allowed)
		}
	}
}
