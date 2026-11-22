// Package gatedanalytics counts an API key's traffic in PostHog.
//
// A pat_api_request event is captured for every request whose caller is
// gated (an API key), with the route template, the method, the status and
// which client sent it.
//
// The properties a PostHog query reads are fixed, because the existing
// dashboards and queries read them across every event recorded so far: the
// event name, the person it is attributed to, and source, auth_method,
// client, route, method and status_code. The properties that describe the
// *sender* name the API itself (see Properties).
package gatedanalytics

// EventName is the event's name in PostHog.
const EventName = "pat_api_request"

// Event is one gated request.
type Event struct {
	// Account is the person the event is attributed to, which PostHog merges
	// onto the same person the web app identifies.
	Account string
	// Route is the route template rather than the path, so the property stays
	// low-cardinality — "/api/v1/notebooks/{notebook_id}/notes".
	Route  string
	Method string
	Status int
	// AuthMethod is the principal's method: "pat".
	AuthMethod string
	// Client is "mcp" when the MCP server sent it, else "pat_script".
	Client string
}
