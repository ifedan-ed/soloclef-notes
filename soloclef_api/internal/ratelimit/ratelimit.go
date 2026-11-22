// Package ratelimit caps each client at 1024 requests a minute per path, on
// every route the API serves.
//
// Two things make the cap real rather than decorative:
//
//   - The client is identified the same way on every replica: CF-Connecting-IP,
//     then X-Real-IP, then the first entry of X-Forwarded-For, then the socket
//     peer (client_ip.go).
//   - The counter is shared. It lives in Valkey under one key per client and
//     path (key.go), so a client's 1024 is one budget across every replica
//     rather than 1024 on each.
//
// An IPv6 client is counted by its /64, not by its whole address
// (client_network.go), because one machine owns every address of its /64 and
// a per-address count would let it take a fresh budget for each request.
package ratelimit

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

// Limit is one rate limit, "1024 per 1 minute", kept in its parts because the
// key and the Retry-After header are built from them.
type Limit struct {
	Amount      int64
	Multiples   int64
	Granularity string
	Window      time.Duration
}

// DefaultLimit is applied to every route the API serves.
var DefaultLimit = Limit{Amount: 1024, Multiples: 1, Granularity: "minute", Window: time.Minute}

// Message is the 429's body text.
const Message = "Too many requests. Please slow down and try again."

// String is the limit as text, "1024 per 1 minute".
func (l Limit) String() string {
	return fmt.Sprintf("%d per %d %s", l.Amount, l.Multiples, l.Granularity)
}

// RetryAfter is the header value sent with the 429: the window in whole
// seconds ("60"), the delta-seconds form RFC 9110 gives Retry-After. A phrase
// such as "1 minute" is not a valid value, and a client that parses the
// leading number waits one second and is refused again.
//
// It is the whole window, not what is left of it: a window starts at a
// client's first request (the counter's key expires a window after it), and
// the counter does not answer when, so the whole window is the one wait that
// is never too short. A window under a second still asks for one second,
// since zero would mean "retry now".
func (l Limit) RetryAfter() string {
	seconds := int64(math.Ceil(l.Window.Seconds()))
	return strconv.FormatInt(max(seconds, 1), 10)
}
