package gatedanalytics

import (
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/posthogcapture"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// Properties renders the event's properties: the route event's two
// (internal/routeanalytics), then the middleware's four, then the sender's
// own (internal/posthogcapture).
func Properties(event Event) *wirejson.Object {
	properties := posthogcapture.NewProperties()
	properties.Set("auth_method", event.AuthMethod)
	properties.Set("client", event.Client)
	properties.Set("route", event.Route)
	properties.Set("method", event.Method)
	properties.Set("status_code", event.Status)
	return posthogcapture.StampSender(properties)
}
