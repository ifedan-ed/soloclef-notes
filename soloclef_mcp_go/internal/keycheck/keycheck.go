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
// The question is GET {api}/pats/current, the key describing itself, which
// every key may read whatever its scope. The API's gate answers it the way
// it answers every route: 200 for a working key, with what the key may do
// (its scope, internal/keyscope), 401 for a key it does not know (mistyped,
// revoked, expired), 403 for a live key whose account has API access
// switched off (soloclef_api/internal/principal). Any other answer, or no
// answer, or a 200 whose scope cannot be read, is the API being unable to
// say: the request is refused as unavailable, never let through, and never
// remembered.
package keycheck

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/keyscope"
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
const probePath = "/pats/current"

// mostScopeBytes bounds the answer read: a key's scope is a few hundred
// bytes, and a larger answer is not one.
const mostScopeBytes = 64 << 10

// Answer is the API's verdict on a key and, for a Valid one, what it may do.
type Answer struct {
	Verdict Verdict
	Scope   keyscope.Scope
}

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
	answer Answer
	until  time.Time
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
func (c *Checker) Check(ctx context.Context, key string) (Answer, error) {
	// Keyed by a digest, so the cache never holds a usable key.
	digest := sha256.Sum256([]byte(key))
	now := c.now()
	c.mu.Lock()
	held, found := c.remembered[digest]
	c.mu.Unlock()
	if found && now.Before(held.until) {
		return held.answer, nil
	}

	answer, err := c.ask(ctx, key)
	if err != nil {
		return Answer{}, err
	}
	lifetime := RefusedFor
	if answer.Verdict == Valid {
		lifetime = ValidFor
	}
	c.mu.Lock()
	if len(c.remembered) >= mostRemembered {
		c.remembered = map[[sha256.Size]byte]remembered{}
	}
	c.remembered[digest] = remembered{answer: answer, until: now.Add(lifetime)}
	c.mu.Unlock()
	return answer, nil
}

// ask puts the question to the API.
func (c *Checker) ask(ctx context.Context, key string) (Answer, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase+probePath, nil)
	if err != nil {
		return Answer{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+key)
	// The same client name the tool calls send (restclient), so the API's
	// analytics count this lookup as MCP traffic.
	request.Header.Set("X-Soloclef-Client", "mcp")
	response, err := c.http.Do(request)
	if err != nil {
		return Answer{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, mostScopeBytes))
	if err != nil {
		return Answer{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	switch response.StatusCode {
	case http.StatusOK:
		scope, err := readScope(body)
		if err != nil {
			return Answer{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		return Answer{Verdict: Valid, Scope: scope}, nil
	case http.StatusUnauthorized:
		return Answer{Verdict: Invalid}, nil
	case http.StatusForbidden:
		return Answer{Verdict: AccessOff}, nil
	default:
		return Answer{}, fmt.Errorf("%w: the API answered %d", ErrUnavailable, response.StatusCode)
	}
}

// readScope reads {"access": ..., "tools": [...]} from the current route's
// answer. A missing or empty access is not a scope: it is refused rather
// than read as any level.
func readScope(body []byte) (keyscope.Scope, error) {
	var answer struct {
		Access string   `json:"access"`
		Tools  []string `json:"tools"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return keyscope.Scope{}, fmt.Errorf("the key's scope is not readable: %v", err)
	}
	if answer.Access == "" {
		return keyscope.Scope{}, errors.New("the key's scope names no access")
	}
	return keyscope.Scope{Access: answer.Access, Groups: answer.Tools}, nil
}
