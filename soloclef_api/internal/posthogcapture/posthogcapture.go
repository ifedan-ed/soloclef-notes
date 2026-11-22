// Package posthogcapture posts product events to PostHog's batch endpoint.
//
// There are two kinds of event: the gated-request event one middleware
// records (internal/gatedanalytics) and a write's own event, captured after
// its commit (internal/routeanalytics). So the transport and the events are
// apart: this package is the queue and the envelope, and a package per event
// names what it sends.
//
// Events are queued and posted in batches by one background worker, so a
// request never waits on
// PostHog and never fails because of it, and a full queue drops the event
// rather than blocking the route that reported it.
package posthogcapture

import "git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"

// LibraryName is what the API calls itself in PostHog's $lib and in the
// User-Agent it posts with: the name of the sender, not of a PostHog client
// library it does not use.
const LibraryName = "soloclef-api"

// backendSource is the first property of every event the API sends: it tells
// a backend event from one the web app sent.
const backendSource = "backend"

// Captured is one event, ready to post: the name a query reads, the person it
// is attributed to, and its properties in the order they are built.
type Captured struct {
	Name string
	// Account is the account's id as text, which is the distinct id the web app identifies
	// the same person with, so the two merge.
	Account    string
	Properties *wirejson.Object
}

// NewProperties opens an event's properties with the one property that goes
// before the caller's own.
func NewProperties() *wirejson.Object {
	properties := wirejson.NewObject()
	properties.Set("source", backendSource)
	return properties
}

// StampSender closes an event's properties with the three the client library
// adds for itself. $geoip_disable is not decoration: without it PostHog
// resolves the *server's* address and overwrites each person's real location,
// which is why every event the API sends carries it.
func StampSender(properties *wirejson.Object) *wirejson.Object {
	properties.Set("$lib", LibraryName)
	properties.Set("$geoip_disable", true)
	properties.Set("$is_server", true)
	return properties
}
