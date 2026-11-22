package prompts

import (
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/corsmirror"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
)

// writeFailure is this module's 500, and it is **always** the one without
// CORS headers (internal/corsmirror.Suppress): the response carries no
// Access-Control-* headers at all, so a cross-origin page cannot read it.
//
// That is one rule for the whole module rather than a decision per route, so
// there is one helper.
func writeFailure(ctx huma.Context, errors errorenvelope.Writer, logger *slog.Logger,
	response http.ResponseWriter, requestID, reason string, cause error, message string) {
	attributes := []slog.Attr{
		slog.String("request_id", requestID),
		slog.String("reason", reason),
	}
	if cause != nil {
		attributes = append(attributes, slog.String("error", cause.Error()))
	}
	logger.LogAttrs(ctx.Context(), slog.LevelError, message, attributes...)
	corsmirror.Suppress(ctx.Context())
	errors.Write(response, http.StatusInternalServerError, errorenvelope.GenericServerMessage, requestID)
}
