package documents

import (
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/corsmirror"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
)

// failures writes this slice's 500s, and there are two kinds of them.
//
// A 500 either carries the CORS headers or it does not
// (internal/corsmirror.Suppress):
//
//   - the chunk routes, the status poll, the counts and the title search
//     answer a failed read with `caught`, which keeps the CORS headers, so
//     the browser can read the envelope.
//   - the version routes and the restore answer with `uncaught`, which
//     suppresses them.
//
// The body is the same sanitised envelope either way: a 500's own reason
// never leaves the server.
//
// A route that catches still has one `uncaught` failure: an answer that
// could not be encoded.
type failures struct {
	ctx       huma.Context
	errors    errorenvelope.Writer
	logger    *slog.Logger
	response  http.ResponseWriter
	requestID string
	// what is the sentence the log line opens with, naming the route.
	what string
}

func (f failures) caught(reason string, cause error) {
	f.log(reason, cause)
	f.errors.Write(f.response, http.StatusInternalServerError, errorenvelope.GenericServerMessage, f.requestID)
}

func (f failures) uncaught(reason string, cause error) {
	f.log(reason, cause)
	corsmirror.Suppress(f.ctx.Context())
	f.errors.Write(f.response, http.StatusInternalServerError, errorenvelope.GenericServerMessage, f.requestID)
}

func (f failures) log(reason string, cause error) {
	attributes := []slog.Attr{
		slog.String("request_id", f.requestID),
		slog.String("reason", reason),
	}
	if cause != nil {
		attributes = append(attributes, slog.String("error", cause.Error()))
	}
	f.logger.LogAttrs(f.ctx.Context(), slog.LevelError, f.what, attributes...)
}

// The reasons a failure is logged with, named once because several routes
// give them.
const (
	noCaller         = "the route ran without an authenticated caller"
	documentTooWide  = "the document id is wider than any statement can carry"
	chunkTooWide     = "the chunk id is wider than any statement can carry"
	versionTooWide   = "the version number is wider than any statement can carry"
	offsetTooWide    = "the page offset is wider than any statement can carry"
	documentUnread   = "could not read the document"
	answerUnrendered = "could not render the answer"
)
