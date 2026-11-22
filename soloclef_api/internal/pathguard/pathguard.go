// Package pathguard holds the API's rule for reading a request path,
// where Go's ServeMux reads it differently.
//
// The API segments the **decoded** path: "ab%2Fcd" is two segments, a path
// parameter is one non-empty segment that never holds a slash, and "." and
// ".." are ordinary values. Nothing is tidied: a path with "//" in it names
// no route, and is answered RouterNotFound.
//
// Go's ServeMux splits the **escaped** path and unescapes each segment
// afterwards, so "ab%2Fcd" is one segment and the handler is handed "ab/cd".
// And before it matches anything it *cleans* the path -- "//", "/./" and
// "/../" -- and answers a 301 to the cleaned one, without dispatching. Left
// alone, a route would run for a path that names no route, and a path that
// names one would be redirected away.
//
// There are two places the rule is applied, and each exists because the
// other cannot do its job:
//
//   - a **route** asks Unroutable about its own parameters and answers
//     WriteRouterNotFound, then reads them through ValidUTF8Param. That
//     is what makes a route right by itself, and it is all a route mounted
//     alone needs.
//   - the **Guard** stands in front of the whole mux (guard.go). A route
//     cannot stop ServeMux redirecting, because ServeMux redirects before it
//     dispatches; and a route behind the credential gate cannot answer the
//     404 for a caller with no credential, because the gate's 401 comes
//     first.
//
// What the guard must do for every served route is written as rules in
// cmd/api/router_test.go.
package pathguard

import (
	"net/http"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// RouterNotFound is the body for a path no route matches. It is not the
// error envelope a route writes: it is the bare 404 -- 22 bytes,
// application/json -- with the CORS headers and the request id every
// response gets. It keeps its CORS headers; it is not one of the 500s that
// are answered without them (internal/corsmirror.Suppress).
const RouterNotFound = `{"detail":"Not Found"}`

// Unroutable is whether a path parameter holds something the API's rule
// could not have matched as one segment.
//
// A parameter is `[^/]+` over the *decoded* path, so "ab%2Fcd" is two
// segments and matches no route with one parameter in that place. Go's
// ServeMux matches segment by segment before unescaping, hands the handler
// "ab/cd", and would have the route answer in its own words where the answer
// is the router's 404. "%2f" is the same slash: the escape's case does not
// survive decoding.
//
// An empty parameter is not asked about here. ServeMux never reaches a
// handler with one -- it redirects, which is the Guard's to answer, not a
// route's.
func Unroutable(parameters ...string) bool {
	for _, parameter := range parameters {
		if strings.Contains(parameter, "/") {
			return true
		}
	}
	return false
}

// WriteRouterNotFound answers the router's bare 404 (RouterNotFound).
func WriteRouterNotFound(response http.ResponseWriter, requestID string) {
	response.Header().Set("X-Request-ID", requestID)
	wirejson.Send(response, http.StatusNotFound, []byte(RouterNotFound))
}

// ValidUTF8Param is a path parameter as a route reads it: what is not
// UTF-8 is replaced with U+FFFD rather than refused, so a parameter of
// "ab%FFcd" is looked up as "ab�cd" and names nothing. Go keeps the raw
// byte, and Postgres would refuse a statement carrying it -- a 500 where the
// answer is that the thing was not found.
//
// How many replacement characters a malformed run becomes cannot matter to a
// caller that only compares the parameter with stored text: what was not
// valid UTF-8 matches no stored value however it is repaired, so it is never
// echoed into an answer. A route that would *echo* the parameter must not
// rely on this function for the count.
func ValidUTF8Param(parameter string) string {
	return strings.ToValidUTF8(parameter, "�")
}
