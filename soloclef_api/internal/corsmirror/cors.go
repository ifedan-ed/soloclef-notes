// Package corsmirror puts the CORS headers on the API's answers to a
// cross-origin request from an allowed origin.
//
// Only simple requests are covered: the web app is served from the same
// origin as the API behind the proxy, and the phone app is not a browser, so
// nothing here answers a preflight (OPTIONS). What a browser on an allowed
// origin needs back is the echoed origin, the credentials flag, the exposed
// header and Vary.
package corsmirror

import (
	"net/http"
	"regexp"
	"strings"
)

// loopbackOrigins lets a self-hosted deployment be reached on localhost
// without configuring anything.
var loopbackOrigins = regexp.MustCompile(`^https?://(localhost|127\.0\.0\.1)(:\d+)?$`)

// alwaysAllowed are the two origins of a local web development server.
// They name no server.
var alwaysAllowed = []string{"http://localhost:3000", "http://127.0.0.1:3000"}

// exposedHeaders are the response headers a cross-origin script may read:
// a download's filename.
const exposedHeaders = "Content-Disposition"

// Policy is the allowlist. Origins come from configuration
// (SOLOCLEF_API_ALLOWED_ORIGINS), because each names a deployment's server.
type Policy struct {
	allowed map[string]bool
}

// NewPolicy takes the origins this deployment allows, each exactly as a
// browser sends it (the frontend URL, and its www variant if it has one).
func NewPolicy(origins []string) Policy {
	allowed := map[string]bool{}
	for _, origin := range append(origins, alwaysAllowed...) {
		if trimmed := strings.TrimSpace(origin); trimmed != "" {
			allowed[trimmed] = true
		}
	}
	return Policy{allowed: allowed}
}

// Allows reports whether this origin gets CORS headers back.
func (p Policy) Allows(origin string) bool {
	return p.allowed[origin] || loopbackOrigins.MatchString(origin)
}

// Middleware adds the headers to an allowed cross-origin request's response. A
// request with no Origin, or one from an origin that is not allowed, is served
// without them.
//
// The headers are written when the response **starts**, not before the handler
// runs, because whether they belong on it is not settled until then: an
// uncaught 500 carries none, and the handler is what knows that
// (suppress.go).
func (p Policy) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		origin := request.Header.Get("Origin")
		request = request.WithContext(WithSuppression(request.Context()))
		ctx := request.Context()

		deferred := &deferredHeaders{ResponseWriter: response, add: func(header http.Header) {
			if origin == "" || suppressed(ctx) {
				return
			}
			// These two go on every request that carries an Origin, allowed
			// or not; only the echoed origin and Vary are conditional.
			header.Set("Access-Control-Allow-Credentials", "true")
			header.Set("Access-Control-Expose-Headers", exposedHeaders)
			if p.Allows(origin) {
				header.Set("Access-Control-Allow-Origin", origin)
				header.Add("Vary", "Origin")
			}
		}}
		next.ServeHTTP(deferred, request)
	})
}
