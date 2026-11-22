// Package keymode is how a deployment says whose key an outside service
// (Exa, Tavily, Browserbase) is used with: the server's own, one key for
// everyone on it, or each account's own, connected in Settings, Connectors.
//
// It is one explicit setting per service, read at start-up in every tier
// that uses the service, and it decides alone: a server-mode service never
// reads an account's key, and a user-mode service never uses a key of the
// server's, so nobody's search silently runs on somebody else's account.
// A service that can be switched off altogether (Browserbase) takes Off as
// a third value; for the others an account simply not connecting is "off".
package keymode

import (
	"fmt"
	"strings"
)

// Mode is whose key a service is used with.
type Mode string

const (
	// Server: the deployment's key, from a mounted secret file, for every
	// account. Accounts cannot see, change or replace it.
	Server Mode = "server"
	// User: each account's own key, connected in its settings.
	User Mode = "user"
	// Off: the service is not offered at all (only where allowed).
	Off Mode = "off"
)

// Parse reads a mode setting exactly: no default, no other spelling. name
// is the setting's name, for the error; allowOff says whether Off is one of
// the service's values.
func Parse(name, value string, allowOff bool) (Mode, error) {
	switch mode := Mode(strings.TrimSpace(value)); mode {
	case Server, User:
		return mode, nil
	case Off:
		if allowOff {
			return mode, nil
		}
	}
	if allowOff {
		return "", fmt.Errorf("%s must be server, user or off", name)
	}
	return "", fmt.Errorf("%s must be server or user", name)
}
