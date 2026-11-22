// Package keycheck asks the API whether a caller's key works, before the
// MCP endpoint answers anything.
//
// Without it, initialize and tools/list answer any string at all (they reach
// no backend), so an agent with a mistyped or revoked key looks connected and
// fails only at its first tool call, where the person no longer looks. The
// API is still the one judge: this package asks it, with the key, and keeps
// the answer for a short while so a busy agent costs the API one lookup a
// minute, not one per request.
//
// The question is GET {api}/users/me/settings, the smallest read an API key
// may make. The API's gate answers it the way it answers every route: 200
// for a working key, 401 for a key it does not know (mistyped, revoked,
// expired), 403 for a live key whose account has API access switched off
// (soloclef_api/internal/principal). Any other answer, or no answer, is the
// API being unable to say: the request is refused as unavailable, never let
// through, and never remembered.
package keycheck

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Verdict is what the API said about a key.
type Verdict int

const (
	// Valid is a key the API accepts.
	Valid Verdict = iota
	// Invalid is a key the API does not know: mistyped, revoked or expired.
	Invalid
	// AccessOff is a live key of an account whose API access is off.
	AccessOff
)

// How long a verdict is kept. A working key is kept longer, because it is
// what every request of a connected agent presents; a refusal briefly, so a
// person who fixes the key or turns API access on is let in within seconds.
// The cost of the positive window is that a key revoked meanwhile still
// passes this check for up to a minute; its tool calls are refused by the
// API at once regardless, since each one carries the key.
const (
	ValidFor   = 60 * time.Second
	RefusedFor = 10 * time.Second
)

// mostRemembered bounds the cache. Past it the cache starts again empty:
// simpler than eviction order, and a full cache means many distinct keys,
// each of which costs one lookup to be remembered again.
const mostRemembered = 10_000

// probePath is the route asked, under the API base.
const probePath = "/users/me/settings"

// ErrUnavailable is the API not answering the question: unreachable, slow,
// or answering something other than the three verdicts.
var ErrUnavailable = errors.New("keycheck: the API could not check the key")

// Checker asks the API about keys and remembers the answers.
type Checker struct {
	apiBase string
	http    *http.Client
	now     func() time.Time

	mu         sync.Mutex
	remembered map[[sha256.Size]byte]remembered
}

type remembered struct {
	verdict Verdict
	until   time.Time
}

// New makes a checker for one API base ("https://host/api/v1"). timeout
// bounds one question; now is the clock (time.Now outside tests).
func New(apiBase string, timeout time.Duration, now func() time.Time) *Checker {
	return &Checker{
		apiBase:    apiBase,
		http:       &http.Client{Timeout: timeout},
		now:        now,
		remembered: map[[sha256.Size]byte]remembered{},
	}
}

// Check is the API's verdict on key, from memory when it is fresh. An error
// (ErrUnavailable) is no verdict at all.
func (c *Checker) Check(ctx context.Context, key string) (Verdict, error) {
	// Keyed by a digest, so the cache never holds a usable key.
	digest := sha256.Sum256([]byte(key))
	now := c.now()
	c.mu.Lock()
	held, found := c.remembered[digest]
	c.mu.Unlock()
	if found && now.Before(held.until) {
		return held.verdict, nil
	}

	verdict, err := c.ask(ctx, key)
	if err != nil {
		return 0, err
	}
	lifetime := RefusedFor
	if verdict == Valid {
		lifetime = ValidFor
	}
	c.mu.Lock()
	if len(c.remembered) >= mostRemembered {
		c.remembered = map[[sha256.Size]byte]remembered{}
	}
	c.remembered[digest] = remembered{verdict: verdict, until: now.Add(lifetime)}
	c.mu.Unlock()
	return verdict, nil
}

// ask puts the question to the API.
func (c *Checker) ask(ctx context.Context, key string) (Verdict, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase+probePath, nil)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+key)
	// The same client name the tool calls send (restclient), so the API's
	// analytics count this lookup as MCP traffic.
	request.Header.Set("X-Soloclef-Client", "mcp")
	response, err := c.http.Do(request)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	// Drain a little so the connection is reused; the body says nothing the
	// status does not.
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		return Valid, nil
	case http.StatusUnauthorized:
		return Invalid, nil
	case http.StatusForbidden:
		return AccessOff, nil
	default:
		return 0, fmt.Errorf("%w: the API answered %d", ErrUnavailable, response.StatusCode)
	}
}
