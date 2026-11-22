package corsmirror

import (
	"context"
	"io"
	"net/http"
)

// Not every response carries the CORS headers when the request carried an
// Origin. There are two kinds of failure answer:
//
//	a refusal             a 401, a 403, a 404, a 422, and a 500 for a
//	                      failure the route caught itself — gets the
//	                      headers, so a browser can read the envelope.
//	an uncaught 500       a failure the route did not catch, or one while
//	                      the answer was being encoded — goes out with no
//	                      CORS headers at all.
//
// Which a route's 500 is, is decided per route, for example:
//
//	GET /api/v1/logs/2200000000              -> 500, CORS headers present
//	DELETE /api/v1/pats/2200000000           -> 500, none
//
// Keeping the headers on every 500 would be simpler and is a candidate
// clean-up; until then each route says which kind it writes.
//
// Suppress is how a route says "this is the second kind". It cannot be done by
// deleting the headers afterwards, because a Huma handler writes through a
// huma.Context rather than the http.ResponseWriter the middleware holds — so
// Middleware defers setting them until the response starts and reads this flag
// then.

type suppressedKey struct{}

// WithSuppression gives the request a flag a handler can set. Middleware adds
// it, so a handler can always call Suppress.
func WithSuppression(ctx context.Context) context.Context {
	suppressed := false
	return context.WithValue(ctx, suppressedKey{}, &suppressed)
}

// Suppress says this response must carry no CORS headers: it is an uncaught
// 500.
func Suppress(ctx context.Context) {
	if flag, ok := ctx.Value(suppressedKey{}).(*bool); ok {
		*flag = true
	}
}

func suppressed(ctx context.Context) bool {
	flag, ok := ctx.Value(suppressedKey{}).(*bool)
	return ok && *flag
}

// deferredHeaders writes the CORS headers when the response starts, which is
// the only moment at which the flag above is settled.
type deferredHeaders struct {
	http.ResponseWriter
	add     func(http.Header)
	started bool
}

func (d *deferredHeaders) WriteHeader(status int) {
	if !d.started {
		d.started = true
		d.add(d.Header())
	}
	d.ResponseWriter.WriteHeader(status)
}

func (d *deferredHeaders) Write(body []byte) (int, error) {
	if !d.started {
		d.WriteHeader(http.StatusOK)
	}
	return d.ResponseWriter.Write(body)
}

// Unwrap is how http.ResponseController reaches the real writer, which is what
// a route that ever needs to flush or to set a deadline should use. This
// wrapper deliberately does not implement http.Flusher itself: nothing here
// flushes as it goes (the routes that stream a file send one body of a known
// length), and claiming the interface would make httputil.ReverseProxy flush
// a response it has no reason to.
func (d *deferredHeaders) Unwrap() http.ResponseWriter {
	return d.ResponseWriter
}

// ReadFrom passes a whole-body copy down to the writer underneath, which for
// a file is how it reaches net/http's sendfile. The headers this wrapper
// exists to add are added first, exactly as in Write: a body that arrives
// this way starts the response too.
//
// It is not the Flusher that Unwrap's comment declines. Nothing consults
// ReadFrom unless a handler copies a reader into the response, and the copy
// it then does is the one the handler asked for.
func (d *deferredHeaders) ReadFrom(source io.Reader) (int64, error) {
	if !d.started {
		d.WriteHeader(http.StatusOK)
	}
	if reader, offered := d.ResponseWriter.(io.ReaderFrom); offered {
		return reader.ReadFrom(source)
	}
	// Shown to io.Copy as a plain writer, or it would find this method again.
	return io.Copy(struct{ io.Writer }{d.ResponseWriter}, source)
}
