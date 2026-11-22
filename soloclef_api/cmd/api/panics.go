package main

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
)

// panicRecovery logs a request's panic at ERROR, with its stack, and then
// lets net/http end the request exactly as it would have: the connection is
// cut (http.ErrAbortHandler), so a half-written answer is never mistaken for
// a whole one. Without it net/http prints the panic to standard error, where
// it is neither JSON nor seen by the error reports (soloclef_errorreports,
// which report every ERROR line).
type panicRecovery struct {
	Logger *slog.Logger
}

func (p panicRecovery) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			// A handler that aborts on purpose is not a fault.
			if recovered != http.ErrAbortHandler {
				p.Logger.ErrorContext(request.Context(), "a request panicked",
					slog.String("request_id", requestcontext.IDFrom(request)),
					slog.String("method", request.Method),
					slog.String("path", request.URL.Path),
					slog.Any("panic", recovered),
					slog.String("stack", string(debug.Stack())))
			}
			panic(http.ErrAbortHandler)
		}()
		next.ServeHTTP(response, request)
	})
}
