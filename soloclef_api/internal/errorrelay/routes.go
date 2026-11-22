package errorrelay

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/humawriter"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/ratelimit"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
)

// The routes.
const (
	StatusPath = "/api/v1/errors"
	WebPath    = "/api/v1/errors/web"
	AppPath    = "/api/v1/errors/app"
)

// Served is the three routes as "METHOD /path" pairs.
func Served() []string {
	return []string{http.MethodGet + " " + StatusPath, http.MethodPost + " " + WebPath, http.MethodPost + " " + AppPath}
}

// Public is the same three: a report names no one, and a page that crashed
// before anyone signed in is worth hearing about too.
func Public() []string { return Served() }

// statusCacheSeconds: a client asks once per page load or app run, and only
// when it has an error to send; a change of the setting reaches it within
// this (docs/settings-reference.md).
const statusCacheSeconds = 300

// Routes serves both relays. A nil relay is off: its POST answers 404 and
// GET /api/v1/errors tells its client so.
type Routes struct {
	Web, App *Relay
	Errors   errorenvelope.Writer
}

// Wait waits for both relays' forwards under way: on shutdown.
func (routes Routes) Wait() {
	routes.Web.Wait()
	routes.App.Wait()
}

// Status is GET /api/v1/errors: which clients' reports this server takes. A
// client sends nothing while its own is false.
type Status struct {
	Web bool `json:"web" doc:"The website reports its errors to POST /api/v1/errors/web"`
	App bool `json:"app" doc:"The phone app reports its errors to POST /api/v1/errors/app"`
}

// Register mounts the three routes.
func (routes Routes) Register(api huma.API) {
	status, _ := json.Marshal(Status{Web: routes.Web.Enabled(), App: routes.App.Enabled()})
	huma.Register(api, huma.Operation{
		OperationID: "error-reports-status", Method: http.MethodGet, Path: StatusPath,
		Summary: "Which clients' error reports this server takes", Tags: []string{"errors"},
		Description: "Answers {\"web\": bool, \"app\": bool} to anyone. Each client reports its errors only while its own is true.",
	}, func(_ context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			response := humawriter.New(ctx)
			response.Header().Set("Content-Type", "application/json")
			response.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(statusCacheSeconds))
			response.WriteHeader(http.StatusOK)
			_, _ = response.Write(status)
		}}, nil
	})

	envelope := &huma.RequestBody{
		Description: "A Sentry envelope, at most 200 KB. Only its error events are forwarded.",
		Content: map[string]*huma.MediaType{
			"application/x-sentry-envelope": {Schema: &huma.Schema{Type: huma.TypeString}},
		},
	}
	for _, endpoint := range []struct {
		kind         Kind
		path, client string
		check        string
		relay        *Relay
	}{
		{Web, WebPath, "website", "an Origin header naming this deployment's website", routes.Web},
		{App, AppPath, "phone app", AppHeader + ": " + AppHeaderValue, routes.App},
	} {
		relay := endpoint.relay
		huma.Register(api, huma.Operation{
			OperationID: "error-report-" + string(endpoint.kind), Method: http.MethodPost, Path: endpoint.path,
			Summary: "Report an error of the " + endpoint.client, Tags: []string{"errors"},
			Description: "Forwards an error report from the " + endpoint.client + " to the collector (no sign-in;\n" +
				"no person is attached). Needs " + endpoint.check + ". 404 while error reports are off,\n" +
				"413 over 200 KB, 400 for anything but an envelope, 429 over 20 reports from one address\n" +
				"in 10 minutes or 300 from everyone in an hour (the report is dropped; Retry-After says how long to wait).",
			RequestBody: envelope,
		}, func(_ context.Context, _ *struct{}) (*huma.StreamResponse, error) {
			return &huma.StreamResponse{Body: func(ctx huma.Context) { routes.serve(ctx, relay) }}, nil
		})
	}
}

func (routes Routes) serve(ctx huma.Context, relay *Relay) {
	response := humawriter.New(ctx)
	requestID := requestcontext.ID(ctx.Context())
	if !relay.Enabled() {
		routes.Errors.Write(response, http.StatusNotFound, "Not Found", requestID)
		return
	}
	length := int64(-1)
	if text := strings.TrimSpace(ctx.Header("Content-Length")); text != "" {
		if parsed, err := strconv.ParseInt(text, 10, 64); err == nil {
			length = parsed
		}
	}
	result := relay.take(ctx.Context(), incoming{
		origin:        ctx.Header("Origin"),
		appHeader:     ctx.Header(AppHeader),
		contentLength: length,
		client:        ratelimit.CountedClient(ctx.Header, ctx.RemoteAddr()),
		body:          ctx.BodyReader(),
	})
	if result.status != http.StatusOK {
		if result.retryAfter > 0 {
			// The clients pause sending for this long instead of retrying.
			response.Header().Set("Retry-After", retryAfterSeconds(result.retryAfter))
		}
		routes.Errors.Write(response, result.status, result.message, requestID)
		return
	}
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(http.StatusOK)
	_, _ = response.Write([]byte("{}"))
}
