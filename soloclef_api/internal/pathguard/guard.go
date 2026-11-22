package pathguard

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
)

// Guard stands in front of the server's ServeMux and settles, before the mux
// sees a request, the paths whose segments ServeMux would read differently
// from the decoded path's: those with an escaped slash, an empty segment, or
// a "." or ".." segment.
//
// The API's rule is that a path is segmented as decoded, and that a path
// parameter is one non-empty segment. ServeMux reads paths another way: it
// splits the *escaped* path, so "ab%2Fcd" is one segment handed to the route
// as "ab/cd"; and it cleans "//", "/./" and "/../" and answers a 301 to the
// cleaned path without dispatching.
//
// It has to be in front and not in a handler for two reasons
// (cmd/api/router_test.go):
//
//   - ServeMux **redirects before it dispatches**. `/api/v1/model-connections//verify`
//     would be answered 301 to `/api/v1/model-connections/verify`, and no
//     handler, and so no wrapper on a handler, would ever run.
//   - most of the API's routes are behind the credential gate. A request for
//     `/api/v1/notebooks/a%2Fb/sources` names no route, and must be the same
//     404 with a credential or without; a check inside the route would come
//     after the gate's 401.
//
// # Scope: exactly what it changes
//
// A request passes through **untouched** unless its path is one ServeMux
// would clean (an empty segment, "." or "..") or one where an escaped slash
// makes the escaped segments differ from the decoded path's. Every ordinary
// request -- every request the web app or a client library sends -- is
// neither, so nothing about it is different: not the health probe and not a
// served route.
//
// For a path that is one of those, there are three outcomes, decided against
// **the routes the API serves** (Served):
//
//  1. The decoded path is one of the API's routes, each parameter one
//     non-empty segment. That route runs, with its path re-escaped so that
//     ServeMux sees the decoded segments. `/api/v1/notebooks/7%2Fsources` is
//     the sources of notebook 7, and `/api/v1/folders/./breadcrumb` is the
//     breadcrumb of the folder whose id is "." (which names none).
//
//  2. It is not, but ServeMux would have had the API answer for one of its
//     routes anyway -- by running one with a slash inside a parameter, or by
//     redirecting a path whose only fault is an empty segment towards one.
//     The answer is NotFound.
//
//  3. Anything else is left to ServeMux. That is every such path that names
//     no route of the API (the proxy does not send those), and the two
//     classes below.
//
// # What it deliberately leaves to ServeMux
//
//   - **"." and ".." where no parameter is** (`/api/v1/x/../pats`), which
//     ServeMux still redirects.
//   - **A trailing slash** (`/api/v1/pats/`, `/api/v1/pats//`, and
//     `/api/v1/pats/7%2F`, which decodes to one), which ServeMux answers with
//     its own 404.
//
// An empty segment is answered 404 with certainty because no route here can
// match across one: NewServed refuses a template that is not plain
// segments, so the API cannot grow a `{name...}` wildcard unnoticed.
type Guard struct {
	// Served is the routes the API answers, which is all the guard decides
	// against.
	Served Served
	// NotFound answers outcome 2. It is a handler and not a call to
	// WriteRouterNotFound so that the server can put the CSRF check in front
	// of it: a forged-looking write to an unroutable path is that check's 403
	// before it is a 404 (cmd/api).
	NotFound http.Handler
}

// Wrap puts the guard in front of the mux.
func (g Guard) Wrap(mux http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch outcome, routed := g.Served.read(request); outcome {
		case sameRoute:
			forwarded := request.Clone(request.Context())
			// Path already holds the decoded path; RawPath is the hint that
			// decides how it is escaped again, and so what ServeMux is shown.
			// It decodes back to the same path.
			forwarded.URL.RawPath = routed
			mux.ServeHTTP(response, forwarded)
		case noRoute:
			g.NotFound.ServeHTTP(response, request)
		case untouched:
			mux.ServeHTTP(response, request)
		}
	})
}

// NotFound is the router's bare 404 (RouterNotFound) as a handler, carrying
// the request's id.
func NotFound() http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		WriteRouterNotFound(response, requestcontext.IDFrom(request))
	})
}

// outcome is one of the guard's three (Guard, "Scope").
type outcome int

const (
	// untouched: ServeMux reads the path as decoded, or the path is not the
	// guard's to settle.
	untouched outcome = iota
	// sameRoute: the decoded path is one of the API's routes; run that one.
	sameRoute
	// noRoute: the decoded path is no route, where ServeMux would have
	// answered for one.
	noRoute
)

// Served is the method-and-path pairs the API answers, held twice: cut
// into segments, for the questions asked about a decoded path, and in a
// ServeMux, for the one question only ServeMux can answer.
type Served struct {
	routes []template
	// mux is ServeMux's own reading of the same templates, asked which route
	// a path it would clean is redirected *towards*. Asking the real thing
	// is surer than a second hand-written copy of its cleaning and matching.
	mux *http.ServeMux
}

// template is one served route, cut into segments.
type template struct {
	method   string
	segments []segment
}

// segment is one literal, or a parameter (whose name the guard never needs).
type segment struct {
	literal   string
	parameter bool
}

// NewServed reads pairs written as cmd/api's servedRoutes() writes them:
// "GET /api/v1/folders/{folder_id}/breadcrumb".
//
// A template must be plain segments: a literal, or one `{name}` filling the
// whole segment. That is every route the API has, and it is refused rather
// than tolerated when it is not, because the guard's 404 for an empty segment
// rests on no route here being able to match across one (Guard, "What it
// deliberately leaves to ServeMux"). A `{name...}` wildcard or a trailing slash
// would break that silently.
func NewServed(pairs ...string) (Served, error) {
	served := Served{mux: http.NewServeMux()}
	seen := make(map[string]bool, len(pairs))
	for _, pair := range pairs {
		method, address, spaced := strings.Cut(pair, " ")
		if !spaced || method == "" || !strings.HasPrefix(address, "/") || len(address) < 2 {
			return Served{}, fmt.Errorf("served route %q is not \"METHOD /path\"", pair)
		}
		if seen[pair] {
			// ServeMux panics on a pattern registered twice; say it plainly.
			return Served{}, fmt.Errorf("served route %q is listed twice", pair)
		}
		seen[pair] = true

		route := template{method: method}
		for _, written := range strings.Split(address[1:], "/") {
			switch {
			case written == "":
				return Served{}, fmt.Errorf("served route %q has an empty segment or a trailing slash", pair)
			case strings.HasPrefix(written, "{") && strings.HasSuffix(written, "}"):
				name := written[1 : len(written)-1]
				if name == "" || name == "$" || strings.ContainsAny(name, "{}.:") {
					return Served{}, fmt.Errorf("served route %q has a parameter that is not one plain segment: %q", pair, written)
				}
				route.segments = append(route.segments, segment{parameter: true})
			case strings.ContainsAny(written, "{}"):
				return Served{}, fmt.Errorf("served route %q has a segment that is partly a parameter: %q", pair, written)
			default:
				route.segments = append(route.segments, segment{literal: written})
			}
		}
		served.routes = append(served.routes, route)
		served.mux.Handle(pair, http.NotFoundHandler())
	}
	return served, nil
}

// read decides one request's outcome. For sameRoute it also returns the
// escaped path to send on.
func (s Served) read(request *http.Request) (outcome, string) {
	// ServeMux does not clean a CONNECT request's path, and no route takes
	// one.
	if request.Method == http.MethodConnect {
		return untouched, ""
	}
	escaped := request.URL.EscapedPath()
	decoded := request.URL.Path

	// The two tests for "ServeMux reads it as decoded". ServeMux cleans the *escaped*
	// path and redirects when cleaning changed it; and its segments are the
	// decoded path's segments unless an escaped slash is hiding in one.
	tidy := tidied(escaped) == escaped
	sameSegments := strings.Count(escaped, "/") == strings.Count(decoded, "/")
	if tidy && sameSegments {
		return untouched, ""
	}

	// Outcome 1: the decoded path is one of the API's routes.
	if s.decodedMatches(request.Method, decoded) {
		return sameRoute, escapedBySegment(decoded)
	}

	// Outcome 2 or 3. Whether the path, as it was written, is one of the
	// API's routes with *something* -- or nothing -- where each parameter
	// goes.
	addressed := s.addressedTo(request.Method, escaped)

	if tidy {
		// Only an escaped slash is wrong with this path, and the decoded
		// path is no route. ServeMux would run the API's route with the
		// slash inside a parameter -- or, when a parameter is nothing *but*
		// an escaped slash, would take it for a trailing slash and answer
		// its own plain-text 404.
		//
		// Unless the slash is the *end* of the decoded path
		// (`/api/v1/pats/7%2F`): that is a trailing slash, which this guard
		// leaves to ServeMux.
		if addressed && !strings.HasSuffix(decoded, "/") {
			return noRoute, ""
		}
		return untouched, ""
	}

	// ServeMux would redirect. Only an empty segment makes the 404 certain
	// (Guard, "What it deliberately leaves to ServeMux").
	if hasDotSegment(escaped) || !hasEmptySegment(escaped) {
		return untouched, ""
	}
	// The route ServeMux would redirect *towards*: the one the cleaned path
	// reaches. `/api/v1//pats` is not addressed to a route as written -- it
	// has a segment too many -- but its 301 would send the client on to one.
	_, towards := s.mux.Handler(request)
	if addressed || towards != "" {
		return noRoute, ""
	}
	return untouched, ""
}

// decodedMatches is whether the decoded path is one of the API's routes: the
// same number of segments, each literal equal, each parameter `[^/]+` --
// anything that is not empty, including "." and "..". The method is compared
// exactly; a GET route answers no HEAD here.
func (s Served) decodedMatches(method, decoded string) bool {
	if !strings.HasPrefix(decoded, "/") {
		return false
	}
	given := strings.Split(decoded[1:], "/")
	for _, route := range s.routes {
		if route.method != method || len(route.segments) != len(given) {
			continue
		}
		matched := true
		for i, wanted := range route.segments {
			if given[i] == "" || (!wanted.parameter && given[i] != wanted.literal) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// addressedTo is whether the escaped path has one of the API's routes'
// literals in their places and the same number of segments, **whatever** is
// where the parameters go -- including nothing at all, and including an
// escaped slash.
//
// It is the hand-written half of "would the API have answered for one of
// its routes", and it exists for the shapes the real ServeMux cannot be
// asked about, because ServeMux does not dispatch them to the route they
// name:
//
//   - `POST /api/v1/model-connections//verify`: the redirect's target,
//     `/api/v1/model-connections/verify`, is no POST route of the API, and
//     yet the request plainly names one and ServeMux would answer it a 301.
//   - `POST /api/v1/model-connections/%2F/verify`: ServeMux unescapes the
//     segment to "/", takes that for a trailing slash, and matches nothing.
//
// A literal is compared unescaped, as ServeMux compares it.
func (s Served) addressedTo(method, escaped string) bool {
	given := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	for _, route := range s.routes {
		if route.method != method || len(route.segments) != len(given) {
			continue
		}
		matched := true
		for i, wanted := range route.segments {
			if wanted.parameter {
				continue
			}
			literal, err := url.PathUnescape(given[i])
			if err != nil || literal != wanted.literal {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// tidied is net/http's unexported cleanPath, which is what ServeMux compares
// a request's escaped path with before it decides to redirect: path.Clean,
// with the trailing slash put back.
func tidied(escaped string) string {
	if escaped == "" {
		return "/"
	}
	if escaped[0] != '/' {
		escaped = "/" + escaped
	}
	cleaned := path.Clean(escaped)
	if escaped[len(escaped)-1] == '/' && cleaned != "/" {
		cleaned += "/"
	}
	return cleaned
}

// hasDotSegment is whether the path has a literal "." or ".." segment, the
// two ServeMux resolves. "%2E" is not one: ServeMux cleans the escaped path,
// so an escaped dot is an ordinary segment to it, as to the decoded reading.
func hasDotSegment(escaped string) bool {
	for _, given := range strings.Split(escaped, "/") {
		if given == "." || given == ".." {
			return true
		}
	}
	return false
}

// hasEmptySegment is whether the path has an empty segment that is not just
// a run of trailing slashes: `/api/v1/pats//` is a trailing slash, which
// the guard leaves to ServeMux, not an empty segment.
func hasEmptySegment(escaped string) bool {
	return strings.Contains(strings.TrimRight(escaped, "/"), "//")
}

// escapedBySegment writes a decoded path so that ServeMux sees exactly the
// decoded segments: every slash in it is a separator, and a "." or ".."
// segment is escaped, because the API treats those as ordinary values and
// ServeMux would resolve a literal one and redirect.
func escapedBySegment(decoded string) string {
	given := strings.Split(decoded, "/")
	for i, part := range given {
		switch part {
		case ".":
			given[i] = "%2E"
		case "..":
			given[i] = "%2E%2E"
		default:
			given[i] = url.PathEscape(part)
		}
	}
	return strings.Join(given, "/")
}
