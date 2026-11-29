package apikeyscopes

import (
	"net/http"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/principal"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
)

// OutOfScope is the refusal of a request the key's scope does not cover.
// It is a 403, like a key whose account has API access off: the key is
// genuine, and only a key made with more access would help.
const OutOfScope = "This API key does not have access to this. Make a key with that access in Settings, API keys."

// Guard refuses an API key's request outside its scope. It runs inside the
// gate (which put the caller in the context) and before every route, so a
// route never has to ask.
type Guard struct {
	Errors errorenvelope.Writer
	// Route names the route a request matched (Routes, over every route the
	// API serves).
	Route func(*http.Request) string
}

func (g Guard) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		caller, known := principal.FromContext(request.Context())
		// A session is its person and has no scope. An unknown caller is
		// the gate's to answer, and it already has.
		if !known || caller.Method != principal.MethodPersonalAccessToken {
			next.ServeHTTP(response, request)
			return
		}
		if !FromStored(caller.KeyAccess, caller.KeyTools).Allows(g.Route(request)) {
			g.Errors.Write(response, http.StatusForbidden, OutOfScope, requestcontext.IDFrom(request))
			return
		}
		next.ServeHTTP(response, request)
	})
}
