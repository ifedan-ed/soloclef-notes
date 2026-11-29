// Package signintries counts wrong passwords per account, before the password
// is hashed, in the manner of Microsoft's Smart Lockout and NIST SP 800-63B
// (rate limiting of failed authentication attempts): every wrong try earns a
// longer wait, the longest is a day, and nothing is ever locked for good.
//
// # Why per account, and not only per client
//
// The API already holds the password routes to ten a minute from one client
// network (cmd/api, ratelimit: an IPv4 address or an IPv6 /64). That stops
// one machine; it does not stop a guesser who spreads over many networks,
// who could otherwise try ten passwords a minute on one account from each.
// So each account's wrong passwords are counted here too, one count whoever
// sends them. The network limit stays as the flood ceiling.
//
// # Why two kinds of count (the known device)
//
// A count shared by everyone is a lever: a stranger who knows an address
// could spend the account's tries and lock its owner out for a day. So the
// count is kept in buckets:
//
//   - the unknown bucket, one per account: every try from a device that
//     cannot prove a completed sign-in to this account;
//   - a known bucket per (account, known device): tries from a browser or
//     phone that holds the signed known-device token this account was given
//     at a completed sign-in (internal/knowndevice). Its numbers are more
//     lenient, and nothing a stranger does can fill it.
//
// A stranger fills only the unknown bucket; the owner on their own laptop
// or phone keeps signing in.
//
//	bucket   free   then                                          closed for a day at
//	unknown  2      1 min after the 3rd, 5 min after the 4th      5th wrong
//	known    4      1 min after the 5th, 5 min after the 6th,     10th wrong
//	                15 min after the 7th, 1 h after the 8th,
//	                4 h after the 9th
//
// The day runs from the last wrong try and then the count is gone: a wait,
// never a lock. These are the numbers every danvics app uses, so the docs of
// each agree.
//
// # How a try is counted
//
// Begin is called before the password is hashed: it refuses while a wait is
// running, else takes the try's number (INCR), all in one Valkey round trip.
// Because each try takes its own number before anything is checked, tries
// sent all at once are held to the cap as well: the cap+1-th concurrent try
// is refused without hashing. That also guards the server's CPU, since each
// Argon2id check costs 64 MiB and tens of milliseconds.
//
// Then exactly one of: Wrong (a wrong password: sets the wait it earned and
// answers it), Right (clears that bucket only: the owner's success on a
// known device does not clear the stranger's unknown count), or Void (the
// check never judged the password -- the database or hasher failed, the
// request was cancelled -- so the try is taken back).
//
// Valkey unreachable: Begin returns ErrUnavailable and the caller refuses the
// sign-in. A sign-in is never let through uncounted.
package signintries

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Life is how long a count lives after its last try, and so the wait once
// the cap is reached.
const Life = 24 * time.Hour

// Rule is one bucket's numbers: the wait after each wrong try short of the
// cap (Waits[n-1] after the n-th; 0 for none) and the cap itself, the wrong
// try that closes the bucket for Life.
type Rule struct {
	Waits []time.Duration
	Max   int64
}

// The two password rules (the table in the package comment).
var (
	UnknownPassword = Rule{Waits: []time.Duration{0, 0, time.Minute, 5 * time.Minute}, Max: 5}
	KnownPassword   = Rule{Waits: []time.Duration{0, 0, 0, 0, time.Minute, 5 * time.Minute,
		15 * time.Minute, time.Hour, 4 * time.Hour}, Max: 10}
)

// Wait is the wait after the n-th wrong try: the whole Life at the cap.
func (r Rule) Wait(n int64) time.Duration {
	if n >= r.Max {
		return Life
	}
	if n < 1 || int(n) > len(r.Waits) {
		return 0
	}
	return r.Waits[n-1]
}

// Bucket names one count: whose, and under which rule. Key is the Valkey
// key's own part ("password:<account>" or "password:<account>:d:<device>");
// it never holds an address or anything else that names a person.
type Bucket struct {
	Key  string
	Rule Rule
}

// ErrUnavailable is Valkey not answering: refuse, never let through.
var ErrUnavailable = errors.New("the sign-in counter is unavailable")

// WaitError is a refusal: the try must wait For before the next one.
type WaitError struct{ For time.Duration }

func (e *WaitError) Error() string { return Message(e.For) }

// Message is the refusal's sentence. It is the same for every account,
// existing or not, so it never tells one address from another.
func Message(d time.Duration) string {
	return "Too many tries. Wait " + WaitText(d) + ", or use “Forgot password?”."
}

// WaitText is a wait said plainly: minutes, rounded up, under two hours;
// hours, rounded up, beyond.
func WaitText(d time.Duration) string {
	m := int64((d + time.Minute - 1) / time.Minute)
	if m < 1 {
		m = 1
	}
	switch {
	case m == 1:
		return "1 minute"
	case m < 120:
		return fmt.Sprintf("%d minutes", m)
	}
	return fmt.Sprintf("%d hours", (m+59)/60)
}

// Store is where the counts live. The Valkey store is the real one; the
// interface exists so the counting rules are tested apart from the
// network, and so internal/signin depends on behaviour, not on a client.
type Store interface {
	// Begin refuses with the time left while key's wait runs; else counts
	// one try and answers its number, refusing (and taking it back) past
	// max. The count's life is renewed to life at every counted try.
	Begin(ctx context.Context, key string, max int64, life time.Duration, now time.Time) (n int64, waitLeft time.Duration, err error)
	// SetWait records that key may not be tried again before until.
	SetWait(ctx context.Context, key string, until time.Time, now time.Time) error
	// Clear forgets key's count and wait.
	Clear(ctx context.Context, key string) error
	// TakeBack undoes one counted try, never taking the count below zero
	// or bringing back a count that has already expired.
	TakeBack(ctx context.Context, key string) error
}

// Counter is the per-account count over a Store.
type Counter struct {
	Store Store
	// Now is nil for the system clock; only a test names another.
	Now func() time.Time
}

func (c Counter) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Try is one counted try in progress. Exactly one of Wrong, Right or Void
// ends it.
type Try struct {
	c      Counter
	bucket Bucket
	n      int64
}

// Begin counts one try in bucket before the password is checked. It
// answers a *WaitError while the bucket must wait (or is at its cap), and
// ErrUnavailable when the store cannot be reached.
func (c Counter) Begin(ctx context.Context, bucket Bucket) (*Try, error) {
	n, left, err := c.Store.Begin(ctx, bucket.Key, bucket.Rule.Max, Life, c.now())
	if err != nil {
		return nil, ErrUnavailable
	}
	if left > 0 {
		return nil, &WaitError{For: left}
	}
	return &Try{c: c, bucket: bucket, n: n}, nil
}

// Wrong records a wrong password. It answers nil while the try earns no
// wait (the caller then gives its ordinary "wrong password" refusal), or
// the *WaitError the try earned, so the person learns of the wait now rather
// than at their next try.
func (t *Try) Wrong(ctx context.Context) error {
	d := t.bucket.Rule.Wait(t.n)
	if d <= 0 {
		return nil
	}
	now := t.c.now()
	if err := t.c.Store.SetWait(ctx, t.bucket.Key, now.Add(d), now); err != nil {
		// The count still holds the cap (Begin refuses past it); only the
		// shorter waits are lost while the store is away.
		return nil
	}
	return &WaitError{For: d}
}

// Right clears this try's bucket: count and wait. Only this bucket -- a
// stranger's unknown count is not cleared by the owner signing in on a
// known device.
func (t *Try) Right(ctx context.Context) { _ = t.c.Store.Clear(ctx, t.bucket.Key) }

// Void takes the try back: the password was never judged.
func (t *Try) Void(ctx context.Context) { _ = t.c.Store.TakeBack(ctx, t.bucket.Key) }

// Clear forgets a bucket outright: a password reset, proved by the mailed
// link, clears the account's unknown bucket.
func (c Counter) Clear(ctx context.Context, bucket Bucket) error {
	return c.Store.Clear(ctx, bucket.Key)
}
