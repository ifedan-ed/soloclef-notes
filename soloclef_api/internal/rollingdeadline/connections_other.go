//go:build !linux

package rollingdeadline

import "errors"

// limitUnsent refuses: the server is built for and run on Linux, and
// whether another system copies the option from a listener to the sockets
// it accepts has not been checked.
func limitUnsent(uintptr, int) error { return errNoUnsentLimit }

// errNoUnsentLimit is limitUnsent's answer on a system without the option.
var errNoUnsentLimit = errors.New("this system has no TCP_NOTSENT_LOWAT")
