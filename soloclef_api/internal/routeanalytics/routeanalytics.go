// Package routeanalytics captures a route's own product event.
//
// This is the second kind of PostHog event the API sends and the one a
// route decides on. The gated-request event is a middleware's
// (internal/gatedanalytics): it fires for every request a gated caller makes,
// whatever the route did. A write's event is the route's own, with
// properties only it knows, captured once its commit has returned.
//
// What Record adds to a route's own properties is the person and two
// properties about the principal, and that is all this package is: the two
// stamps, in their order, in front of whatever the route names. Where the event
// is *fired* is not here but in the write's own transaction seam
// (internal/database, Effects), because an event that is captured for a
// transaction that then rolls back is a lie.
package routeanalytics

import (
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/posthogcapture"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/principal"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// Sink takes a captured event away from the request.
type Sink interface {
	Capture(posthogcapture.Captured)
}

// Capture renders and queues a route's event. A zero Capture records nothing,
// which is this deployment having no project key: a route must not have to
// know whether telemetry is on.
type Capture struct {
	Sink Sink
}

// Record captures one event for the caller. own writes the route's own
// properties, which land after the principal's two and before the sender's.
func (c Capture) Record(caller principal.Principal, name string, own func(*wirejson.Object)) {
	c.record(caller, name, own)
}

func (c Capture) record(
	caller principal.Principal,
	name string,
	own func(*wirejson.Object),
) {
	if c.Sink == nil {
		return
	}

	properties := posthogcapture.NewProperties()
	properties.Set("auth_method", string(caller.Method))
	properties.Set("client", clientLabel(caller))
	if own != nil {
		own(properties)
	}
	c.Sink.Capture(posthogcapture.Captured{
		Name:       name,
		Account:    caller.UserID,
		Properties: posthogcapture.StampSender(properties),
	})
}

// clientLabel is the event's `client`, which is not the gated-request
// middleware's label: that one overrides `client` with "mcp" or "pat_script"
// from a header, and this one reads only the principal: a session is "web".
func clientLabel(caller principal.Principal) string {
	switch caller.Method {
	case principal.MethodPersonalAccessToken:
		return "pat"
	default:
		return "web"
	}
}
