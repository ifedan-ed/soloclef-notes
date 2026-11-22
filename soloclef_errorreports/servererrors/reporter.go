// Package servererrors sends a Go process's own errors to the collector.
//
// It hooks into the log rather than into each place that fails: every such
// place already logs at ERROR (a request's panic too, in the API's recovery),
// so a log handler (LogHandler) turns those lines into reports and nothing
// else has to know that reporting exists. A report holds the line's message,
// its error, where it was logged and the line's other attributes, run through
// redact; never the person (no user id, no address), a request, a header or a
// body.
package servererrors

import (
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"

	"git.danvics.com/danvics/soloclef/soloclef_errorreports/redact"
)

// flushTimeout bounds how long a stopping process waits for reports still
// queued, so the error that stopped it is not lost with it.
const flushTimeout = 3 * time.Second

// Reporter sends one process's errors. A nil *Reporter is valid and reports
// nothing, so callers never branch on whether reporting is on.
type Reporter struct {
	client    *sentry.Client
	component string
}

// New makes the reporter for one process ("api", "worker", "indexer"), or
// nil when the settings have reporting off.
func New(settings Settings, component string) (*Reporter, error) {
	if !settings.Enabled {
		return nil, nil
	}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:         settings.DSN,
		Environment: settings.Environment,
		Release:     buildRevision(),
		// Nothing the SDK could collect by itself about a person or a
		// request; no HTTP integration is installed either, and scrub has
		// the last word on what goes.
		SendDefaultPII: false,
		// The host name is the container's id: noise, and on another
		// deployment it could be a machine's name.
		ServerName: component,
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event { return scrub(event) },
		// The module list is every dependency's version on every report
		// (go.sum says the same once), and the source lines around a frame
		// are read from disk, where an image built with -trimpath has none.
		Integrations: func(in []sentry.Integration) []sentry.Integration {
			out := in[:0]
			for _, integration := range in {
				if name := integration.Name(); name != "Modules" && name != "ContextifyFrames" {
					out = append(out, integration)
				}
			}
			return out
		},
		// Errors only: no tracing, no reports about dropped reports.
		DisableClientReports: true,
	})
	if err != nil {
		// The SDK's message can quote the DSN; the key in it is a secret.
		return nil, fmt.Errorf("error reports: the server DSN cannot be used")
	}
	return &Reporter{client: client, component: component}, nil
}

// Flush waits briefly for queued reports to go: on shutdown.
func (r *Reporter) Flush() {
	if r != nil {
		r.client.Flush(flushTimeout)
	}
}

// buildRevision is the commit the binary was built from, when the build
// recorded one (go build inside a git checkout). The images are built from a
// context without .git, so there it is empty and a report carries no release
// rather than a made-up one.
func buildRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" && setting.Value != "" {
			return setting.Value
		}
	}
	return ""
}

// detailsContext holds a log line's other attributes (the job, the route).
const detailsContext = "log"

// personKeys are log attributes that name a person (by id or by address) and
// stay out of reports, which name no one.
var personKeys = map[string]bool{
	"user": true, "user_id": true, "owner_id": true, "account": true, "account_id": true,
	"member": true, "username": true, "email": true, "address": true, "client": true, "ip": true,
}

// errorKeys hold a line's error: the report's value. The API and the worker
// log it as "error"; "err" and "panic" are taken as well.
var errorKeys = map[string]bool{"error": true, "err": true, "panic": true}

// capture turns one ERROR line into a report. The line's message is the
// report's type and its error the value, so reports group by where they were
// logged rather than by each error's changing text.
func (r *Reporter) capture(record slog.Record, attrs []slog.Attr) {
	event := sentry.NewEvent()
	event.Level = sentry.LevelError
	event.Logger = r.component
	event.Tags = map[string]string{"component": r.component}
	value := record.Message
	extra := map[string]any{}
	add := func(attr slog.Attr) {
		key, v := attr.Key, attr.Value.Resolve()
		switch name := lastName(key); {
		case name == "stack":
			// A panic's stack as text: the report has it as frames.
		case errorKeys[name]:
			value = attrText(v)
		case name == "request_id":
			// Finds the same request's lines in the log.
			event.Tags["request_id"] = v.String()
		case personKeys[name]:
		default:
			extra[key] = attrValue(v)
		}
	}
	for _, attr := range attrs {
		add(attr)
	}
	record.Attrs(func(attr slog.Attr) bool { add(attr); return true })
	if len(extra) > 0 {
		event.Contexts = map[string]sentry.Context{detailsContext: extra}
	}
	event.Exception = []sentry.Exception{{Type: record.Message, Value: value, Stacktrace: ownStack()}}
	r.client.CaptureEvent(event, nil, nil)
}

// lastName is an attribute's own name without the groups it is in
// ("turn.user_id" is "user_id"), so a grouped attribute is read as itself.
func lastName(key string) string {
	if dot := strings.LastIndexByte(key, '.'); dot >= 0 {
		return key[dot+1:]
	}
	return key
}

func attrText(v slog.Value) string {
	if v.Kind() == slog.KindAny {
		if err, ok := v.Any().(error); ok {
			return err.Error()
		}
	}
	return v.String()
}

func attrValue(v slog.Value) any {
	switch v.Kind() {
	case slog.KindString:
		return v.String()
	case slog.KindInt64:
		return v.Int64()
	case slog.KindUint64:
		return v.Uint64()
	case slog.KindFloat64:
		return v.Float64()
	case slog.KindBool:
		return v.Bool()
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindTime:
		return v.Time().UTC().Format(time.RFC3339)
	}
	return attrText(v)
}

// ownPackage is this package, whose frames would start every report's stack.
const ownPackage = "git.danvics.com/danvics/soloclef/soloclef_errorreports/servererrors"

// ownStack is where the line was logged (inside a recovered panic, the
// panic's own frames are below it). The frames of the log call itself are
// dropped: every report would otherwise start in slog.
func ownStack() *sentry.Stacktrace {
	stack := sentry.NewStacktrace()
	if stack == nil {
		return nil
	}
	kept := stack.Frames[:0]
	for _, frame := range stack.Frames {
		if frame.Module == "log/slog" || (frame.Module == ownPackage && (strings.HasPrefix(frame.Function, "(*logHandler).") ||
			strings.HasPrefix(frame.Function, "(*Reporter).") || frame.Function == "ownStack")) {
			continue
		}
		kept = append(kept, frame)
	}
	stack.Frames = kept
	return stack
}

// scrub is the last word on what leaves: whatever the SDK or a log line put
// in, no person, no request and no secret goes out.
func scrub(event *sentry.Event) *sentry.Event {
	event.User = sentry.User{}
	event.Request = nil
	event.Message = redact.Text(event.Message)
	for i := range event.Exception {
		event.Exception[i].Value = redact.Text(event.Exception[i].Value)
		event.Exception[i].Type = redact.Text(event.Exception[i].Type)
	}
	for key, value := range event.Contexts[detailsContext] {
		if personKeys[lastName(key)] {
			delete(event.Contexts[detailsContext], key)
			continue
		}
		if text, ok := value.(string); ok {
			event.Contexts[detailsContext][key] = redact.Text(text)
		}
	}
	for _, crumb := range event.Breadcrumbs {
		crumb.Message = redact.Text(crumb.Message)
		crumb.Data = nil
	}
	return event
}
