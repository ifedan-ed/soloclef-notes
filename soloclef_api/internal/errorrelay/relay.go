// Package errorrelay takes the website's and the phone app's error reports
// and forwards them to the collector (GlitchTip, or any Sentry-compatible
// one): POST /api/v1/errors/web and /api/v1/errors/app, and GET
// /api/v1/errors, which tells the two clients whether to send any.
//
// The clients never hold a collector key. Their code is public, so a key in
// it would be public too, and the collector neither enforces a key's rate
// limit nor checks where a report comes from; anyone could fill it. So the
// clients send here, and this package does what the collector does not:
//
//   - where from: the website's reports carry an Origin naming the
//     deployment's own website, the app's carry X-Soloclef-Client: app (a
//     browser on another site cannot send that header without CORS letting
//     it). Neither is proof (anyone can set a header); the budgets are.
//   - how much: at most 200 KB a report, counted before it is read; 20
//     reports per client address (an IPv6 /64 is one) in 10 minutes, and 300
//     an hour from everyone, per client kind. Over either, the report is
//     dropped with a 429 and a Retry-After the clients obey.
//   - what: only error events go on, each without the person, the request's
//     headers but the User-Agent, cookies, queries or tokens (envelope.go,
//     and soloclef_errorreports/redact over every string). The collector sees
//     this server's address, never the sender's.
//
// Nothing here touches the database, and the forward happens after the
// answer, once, with no retry.
package errorrelay

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_errorreports/dsn"
)

// The limits. Constants, not settings: they are a flood guard on a door
// anyone can knock on, sized so a real crash loop is still seen.
// docs/settings-reference.md, "Error reports", says them too.
const (
	// MaxReportBytes: an error event with its stack is a few KB; a deep
	// stack stays well under this.
	MaxReportBytes = 200 << 10
	// Per client address: a page or an app stuck failing sends a handful
	// of distinct errors a minute, and the clients send each error once, so
	// 20 in 10 minutes says all there is to say.
	perClientLimit  = 20
	perClientWindow = 10 * time.Minute
	// Per kind, everyone together: what the collector is asked to take in
	// an hour however many addresses send.
	overallLimit  = 300
	overallWindow = time.Hour
	// forwardTimeout: the collector answers in milliseconds; one that does
	// not within this loses the report.
	forwardTimeout = 5 * time.Second
)

// Kind is which client a relay takes reports from.
type Kind string

const (
	Web Kind = "web"
	App Kind = "app"
)

// AppHeader and AppHeaderValue are what the app sends with every report.
const (
	AppHeader      = "X-Soloclef-Client"
	AppHeaderValue = "app"
)

// Counter counts hits in a window and answers the count including this one
// (ratelimit.Storage, the request limiter's own counter, shared by every
// replica through Valkey).
type Counter interface {
	Hit(ctx context.Context, key string, window time.Duration, cost int64) (int64, error)
}

// Options set up one relay.
type Options struct {
	Kind Kind
	// DSN is the collector project the reports go to.
	DSN string
	// WebOrigin is the website's own origin (scheme://host[:port]): the
	// only Origin a Web relay takes reports from. Unused by an App relay.
	WebOrigin   string
	Environment string
	Budget      Counter
	Logger      *slog.Logger
}

// Relay is one of the two endpoints. A nil *Relay is off: it answers 404.
type Relay struct {
	kind                   Kind
	dsn, webOrigin         string
	environment            string
	envelopeURL, publicKey string
	budget                 Counter
	client                 *http.Client
	logger                 *slog.Logger
	inflight               sync.WaitGroup
}

// New builds a relay, or says why it cannot be built.
func New(options Options) (*Relay, error) {
	project, err := dsn.Parse(options.DSN)
	if err != nil {
		return nil, fmt.Errorf("errorrelay: the %s DSN is %w", options.Kind, err)
	}
	if options.Budget == nil || options.Logger == nil || options.Environment == "" {
		return nil, fmt.Errorf("errorrelay: the %s relay needs a budget counter, a logger and an environment", options.Kind)
	}
	if options.Kind == Web {
		parsed, err := url.Parse(options.WebOrigin)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.Path != "" {
			return nil, fmt.Errorf("errorrelay: the website's origin must be scheme://host, not %q", options.WebOrigin)
		}
	}
	return &Relay{
		kind: options.Kind, dsn: options.DSN, webOrigin: options.WebOrigin, environment: options.Environment,
		envelopeURL: project.EnvelopeURL, publicKey: project.PublicKey,
		budget: options.Budget, logger: options.Logger,
		client: &http.Client{Timeout: forwardTimeout},
	}, nil
}

// OriginOf is an address's origin, scheme://host[:port]: what a browser
// sends as Origin from a page under it.
func OriginOf(address string) (string, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("errorrelay: %q has no origin", address)
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

// Enabled says whether this relay forwards anything.
func (r *Relay) Enabled() bool { return r != nil }

// Wait blocks until the forwards under way have finished, each bounded by
// forwardTimeout: for shutdown and for tests.
func (r *Relay) Wait() {
	if r != nil {
		r.inflight.Wait()
	}
}

// incoming is one report as the route hands it over.
type incoming struct {
	origin, appHeader string
	// contentLength is the request's Content-Length, -1 when it gave none.
	contentLength int64
	client        string
	body          io.Reader
}

// outcome is the relay's answer: a status and, for a refusal, its message
// and how long the sender should wait.
type outcome struct {
	status     int
	message    string
	retryAfter time.Duration
}

var accepted = outcome{status: http.StatusOK}

// take runs one report through the checks, cheapest first; the body is read
// only once the sender has passed the budgets.
func (r *Relay) take(ctx context.Context, in incoming) outcome {
	switch r.kind {
	case Web:
		// A browser always sends Origin on a POST.
		if in.origin != r.webOrigin {
			return outcome{status: http.StatusForbidden, message: "Reports are taken from this site's own pages only."}
		}
	case App:
		if in.appHeader != AppHeaderValue {
			return outcome{status: http.StatusForbidden, message: "Reports are taken from the app only (" + AppHeader + ": " + AppHeaderValue + ")."}
		}
	}
	if in.contentLength > MaxReportBytes {
		return tooLarge
	}
	if refused, ok := r.spend(ctx, in.client); !ok {
		return refused
	}
	// One byte past the cap is read so "too large" can be told from "exactly
	// the cap" when the sender gave no length; nothing past that is held.
	body, err := io.ReadAll(io.LimitReader(in.body, MaxReportBytes+1))
	if err != nil {
		return outcome{status: http.StatusBadRequest, message: "The report could not be read."}
	}
	if len(body) > MaxReportBytes {
		return tooLarge
	}
	envelope, events, err := rewrite(body, r.dsn, r.environment)
	if err != nil {
		return outcome{status: http.StatusBadRequest, message: "The report is not a Sentry envelope."}
	}
	if events > 0 {
		r.inflight.Add(1)
		go r.forward(envelope)
	}
	return accepted
}

var tooLarge = outcome{status: http.StatusRequestEntityTooLarge, message: fmt.Sprintf("The report is too large: at most %d bytes.", MaxReportBytes)}

// spend takes one report from the sender's budget and then from everyone's.
// A sender over its own does not spend everyone's, so one looping page
// cannot silence every other report.
func (r *Relay) spend(ctx context.Context, client string) (outcome, bool) {
	if client == "" {
		client = "unnamed"
	}
	for _, budget := range []struct {
		key    string
		limit  int64
		window time.Duration
	}{
		{"error-reports:" + string(r.kind) + ":client:" + client, perClientLimit, perClientWindow},
		{"error-reports:" + string(r.kind) + ":all", overallLimit, overallWindow},
	} {
		count, err := r.budget.Hit(ctx, budget.key, budget.window, 1)
		if err != nil {
			// Without its count the relay cannot keep the collector safe,
			// so it refuses.
			r.logger.WarnContext(ctx, "error reports: the budget could not be counted", slog.String("kind", string(r.kind)), slog.String("error", err.Error()))
			return outcome{status: http.StatusServiceUnavailable, message: "Error reports can't be taken just now."}, false
		}
		if count > budget.limit {
			return outcome{status: http.StatusTooManyRequests, message: "Too many error reports; this one was dropped.", retryAfter: budget.window}, false
		}
	}
	return outcome{}, true
}

// forward sends one envelope to the collector, once, on its own context: the
// sender has had its answer. A failure is a WARN, not an ERROR, so a
// collector that is down never reports itself, and the line holds no part of
// the envelope, which is the sender's data.
func (r *Relay) forward(envelope []byte) {
	defer r.inflight.Done()
	ctx, cancel := context.WithTimeout(context.Background(), forwardTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.envelopeURL, bytes.NewReader(envelope))
	if err != nil {
		r.logger.Warn("error reports: the forward failed", slog.String("kind", string(r.kind)), slog.String("error", err.Error()))
		return
	}
	request.Header.Set("Content-Type", "application/x-sentry-envelope")
	// The key travels in this header, never in the URL.
	request.Header.Set("X-Sentry-Auth", "Sentry sentry_version=7, sentry_client=soloclef-relay/1, sentry_key="+r.publicKey)
	response, err := r.client.Do(request)
	if err != nil {
		r.logger.Warn("error reports: the forward failed", slog.String("kind", string(r.kind)), slog.String("error", withoutURL(err).Error()))
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
	_ = response.Body.Close()
	if response.StatusCode >= 300 {
		r.logger.Warn("error reports: the collector refused a report", slog.String("kind", string(r.kind)), slog.Int("status", response.StatusCode))
	}
}

// withoutURL keeps a transport error's operation and cause but not the
// collector's address.
func withoutURL(err error) error {
	if urlError, ok := err.(*url.Error); ok {
		return fmt.Errorf("%s: %w", urlError.Op, urlError.Err)
	}
	return err
}

// retryAfterSeconds is the Retry-After header's value.
func retryAfterSeconds(wait time.Duration) string {
	return strconv.Itoa(int(wait.Seconds()))
}
