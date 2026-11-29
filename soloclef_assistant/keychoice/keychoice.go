// Package keychoice is the one rule for which key an account's calls to an
// outside service (Exa and Tavily for web search, Browserbase for pages
// drawn by JavaScript) are made with.
//
// The three services are built in. A deployment may give each a key of its
// own (a mounted secret file); any account may add its own key as well,
// kept sealed beside its choice of which of the two its calls use. The
// choice is stored with the account's own key, because it is only a
// choice when there are two keys: an account without a key of its own
// uses the server's, when there is one, and nothing otherwise.
//
// The rule never switches by itself. A call is made with the chosen key
// and nothing else: if the account's own key is refused, or cannot be
// opened, the call fails and says so, and is never tried again on the
// server's key; a call on the server's key is never tried on the
// account's. A choice of the server's key that the deployment no longer
// has is "not set up", not a quiet move to the account's own key.
//
// Every tier that resolves a key (the chat's tools and the research box in
// the API, the worker's automations, the API's list of connections) goes
// through Decide, so they cannot disagree about whose key is in use.
package keychoice

import "fmt"

// Uses is which key an account's calls to a service are made with.
type Uses string

const (
	// Server is the deployment's own key, which the account never sees.
	Server Uses = "server"
	// Own is the account's own key, added in its Connectors settings.
	Own Uses = "own"
)

// Parse reads a stored or requested choice exactly: no default, no other
// spelling.
func Parse(value string) (Uses, error) {
	switch uses := Uses(value); uses {
	case Server, Own:
		return uses, nil
	}
	return "", fmt.Errorf("keychoice: %q is not server or own", value)
}

// Decide is which key an account uses. serverKey says the deployment has a
// key for the service; stored is the account's choice when it has a key of
// its own, and nil when it has none. ok is false when there is no key to
// use: the service is not set up for the account.
func Decide(serverKey bool, stored *Uses) (uses Uses, ok bool) {
	switch {
	case stored == nil && serverKey:
		return Server, true
	case stored == nil:
		return "", false
	case *stored == Own:
		return Own, true
	case *stored == Server && serverKey:
		return Server, true
	}
	// The server's key was chosen and the deployment has none any more
	// (or the stored value is not one of the two, which the table's check
	// refuses): nothing is used rather than the other key.
	return "", false
}
