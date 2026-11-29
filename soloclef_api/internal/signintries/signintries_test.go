package signintries

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/valkey-io/valkey-go"
)

// clock is a settable test clock.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newCounter(store Store) (Counter, *clock) {
	c := &clock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	return Counter{Store: store, Now: c.now}, c
}

func TestRuleWaits(t *testing.T) {
	cases := []struct {
		rule Rule
		n    int64
		want time.Duration
	}{
		{UnknownPassword, 1, 0}, {UnknownPassword, 2, 0},
		{UnknownPassword, 3, time.Minute}, {UnknownPassword, 4, 5 * time.Minute},
		{UnknownPassword, 5, Life},
		{KnownPassword, 4, 0}, {KnownPassword, 5, time.Minute}, {KnownPassword, 6, 5 * time.Minute},
		{KnownPassword, 7, 15 * time.Minute}, {KnownPassword, 8, time.Hour},
		{KnownPassword, 9, 4 * time.Hour}, {KnownPassword, 10, Life},
	}
	for _, c := range cases {
		if got := c.rule.Wait(c.n); got != c.want {
			t.Errorf("max %d, try %d: wait %v, want %v", c.rule.Max, c.n, got, c.want)
		}
	}
}

func TestMessage(t *testing.T) {
	cases := map[time.Duration]string{
		30 * time.Second: "1 minute",
		time.Minute:      "1 minute",
		61 * time.Second: "2 minutes",
		5 * time.Minute:  "5 minutes",
		4 * time.Hour:    "4 hours",
		Life:             "24 hours",
	}
	for d, want := range cases {
		if got := WaitText(d); got != want {
			t.Errorf("WaitText(%v) = %q, want %q", d, got, want)
		}
	}
	if got := Message(time.Minute); got != "Too many tries. Wait 1 minute, or use “Forgot password?”." {
		t.Errorf("Message = %q", got)
	}
}

// wrongOnce is one wrong try: the refusal Begin gave, or the wait Wrong
// earned (nil for none).
func wrongOnce(t *testing.T, c Counter, b Bucket) error {
	t.Helper()
	try, err := c.Begin(context.Background(), b)
	if err != nil {
		return err
	}
	return try.Wrong(context.Background())
}

func waitOf(err error) time.Duration {
	var w *WaitError
	if errors.As(err, &w) {
		return w.For
	}
	return 0
}

// The unknown password bucket walks the table: two free, a minute, five
// minutes, then the day; during a wait every try is refused without being
// counted; after the day the count is gone (a wait, not a lock).
func TestUnknownPasswordEscalates(t *testing.T) {
	store := &MemoryStore{}
	c, clk := newCounter(store)
	b := Bucket{Key: "password:u1", Rule: UnknownPassword}

	for i := 1; i <= 2; i++ {
		if err := wrongOnce(t, c, b); err != nil {
			t.Fatalf("wrong try %d: %v, want no wait", i, err)
		}
	}
	if d := waitOf(wrongOnce(t, c, b)); d != time.Minute {
		t.Fatalf("3rd wrong: wait %v, want 1m", d)
	}
	if d := waitOf(wrongOnce(t, c, b)); d <= 0 || d > time.Minute {
		t.Fatalf("a try during the wait: %v, want the wait's rest", d)
	}
	if got := store.Count(b.Key); got != 3 {
		t.Fatalf("count %d after a refused try, want 3 (a refusal is not counted)", got)
	}
	clk.add(time.Minute)
	if d := waitOf(wrongOnce(t, c, b)); d != 5*time.Minute {
		t.Fatalf("4th wrong: wait %v, want 5m", d)
	}
	clk.add(5 * time.Minute)
	if d := waitOf(wrongOnce(t, c, b)); d != Life {
		t.Fatalf("5th wrong: wait %v, want the day", d)
	}
	clk.add(Life - time.Second)
	if d := waitOf(wrongOnce(t, c, b)); d <= 0 {
		t.Fatal("a try a second before the day is up was let through")
	}
	clk.add(time.Second)
	if err := wrongOnce(t, c, b); err != nil {
		t.Fatalf("after the day: %v, want a fresh count", err)
	}
}

// A right answer clears only its own bucket, Void takes a try back, and a
// store that is down refuses rather than letting the try through.
func TestRightVoidAndDown(t *testing.T) {
	store := &MemoryStore{}
	c, _ := newCounter(store)
	unknown := Bucket{Key: "password:u1", Rule: UnknownPassword}
	known := Bucket{Key: "password:u1:d:dev", Rule: KnownPassword}
	for i := 0; i < 2; i++ {
		_ = wrongOnce(t, c, unknown)
		_ = wrongOnce(t, c, known)
	}
	try, err := c.Begin(context.Background(), known)
	if err != nil {
		t.Fatal(err)
	}
	try.Right(context.Background())
	if store.Count(known.Key) != 0 || store.Count(unknown.Key) != 2 {
		t.Fatalf("after the owner's right answer: known %d unknown %d, want 0 and 2",
			store.Count(known.Key), store.Count(unknown.Key))
	}
	try, err = c.Begin(context.Background(), unknown)
	if err != nil {
		t.Fatal(err)
	}
	try.Void(context.Background())
	if store.Count(unknown.Key) != 2 {
		t.Fatalf("after a void: %d, want 2", store.Count(unknown.Key))
	}
	store.Down = true
	if _, err := c.Begin(context.Background(), unknown); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("store down: %v, want ErrUnavailable", err)
	}
}

// concurrentTries sends n tries at once at one bucket and answers how many
// Begin let through to be checked.
func concurrentTries(t *testing.T, c Counter, b Bucket, n int) int64 {
	t.Helper()
	var through atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			try, err := c.Begin(context.Background(), b)
			if err != nil {
				return
			}
			through.Add(1)
			_ = try.Wrong(context.Background())
		}()
	}
	close(start)
	wg.Wait()
	return through.Load()
}

// Fifty tries sent at once are held to the cap. With no waits in the way
// exactly the cap is checked; with the real rule, between the three that
// precede the first wait and the cap, never more.
func TestConcurrentTriesHeldToTheCap(t *testing.T) {
	c, _ := newCounter(&MemoryStore{})
	flat := Bucket{Key: "password:flat", Rule: Rule{Max: 5}}
	if got := concurrentTries(t, c, flat, 50); got != 5 {
		t.Fatalf("%d of 50 concurrent tries checked, want exactly 5", got)
	}
	real := Bucket{Key: "password:u1", Rule: UnknownPassword}
	if got := concurrentTries(t, c, real, 50); got < 3 || got > UnknownPassword.Max {
		t.Fatalf("%d of 50 concurrent tries checked, want 3 to %d", got, UnknownPassword.Max)
	}
}

// The same against a real Valkey, which is what proves the scripts: set
// SOLOCLEF_API_TEST_TRIES_VALKEY to a throwaway Valkey (it is flushed).
func TestValkeyStore(t *testing.T) {
	address := os.Getenv("SOLOCLEF_API_TEST_TRIES_VALKEY")
	if address == "" {
		t.Skip("SOLOCLEF_API_TEST_TRIES_VALKEY is not set; this test needs a throwaway Valkey")
	}
	store, err := NewValkeyStore(address)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	client, err := store.connection()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := client.Do(ctx, client.B().Flushdb().Build()).Error(); err != nil {
		t.Fatal(err)
	}
	c, clk := newCounter(store)
	// The real clock for Valkey's own expiry; the test clock only for waits.
	clk.t = time.Now()
	b := Bucket{Key: "password:v1", Rule: Rule{Max: 5}}
	if got := concurrentTries(t, c, b, 50); got != 5 {
		t.Fatalf("%d of 50 concurrent tries checked, want exactly 5", got)
	}
	count, err := client.Do(ctx, client.B().Get().Key(countKey(b.Key)).Build()).AsInt64()
	if err != nil || count != 5 {
		t.Fatalf("count %d (%v), want the cap: never past it", count, err)
	}
	ttl, err := client.Do(ctx, client.B().Ttl().Key(countKey(b.Key)).Build()).AsInt64()
	if err != nil || ttl <= 0 || ttl > int64(Life/time.Second) {
		t.Fatalf("count's life %d (%v), want up to a day", ttl, err)
	}
	if d := waitOf(wrongOnce(t, c, b)); d < Life-time.Minute {
		t.Fatalf("past the cap: wait %v, want about the day", d)
	}
	// The waits themselves, through the scripts: the real rule's third
	// wrong try earns the minute, and the next is refused with its rest.
	w := Bucket{Key: "password:v3", Rule: UnknownPassword}
	for i := 0; i < 2; i++ {
		_ = wrongOnce(t, c, w)
	}
	if d := waitOf(wrongOnce(t, c, w)); d != time.Minute {
		t.Fatalf("3rd wrong: %v, want 1m", d)
	}
	if d := waitOf(wrongOnce(t, c, w)); d <= 0 || d > time.Minute {
		t.Fatalf("during the wait: %v", d)
	}

	// Take-back never brings a count below zero or back from expiry.
	other := Bucket{Key: "password:v2", Rule: UnknownPassword}
	if err := store.TakeBack(ctx, other.Key); err != nil {
		t.Fatal(err)
	}
	if err := client.Do(ctx, client.B().Get().Key(countKey(other.Key)).Build()).Error(); !valkey.IsValkeyNil(err) {
		t.Fatalf("a take-back made a count from nothing: %v", err)
	}
	try, err := c.Begin(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	try.Void(ctx)
	if n, _ := client.Do(ctx, client.B().Get().Key(countKey(other.Key)).Build()).AsInt64(); n != 0 {
		t.Fatalf("after a void: %d, want 0", n)
	}
	try, err = c.Begin(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	try.Right(ctx)
	if n, _ := client.Do(ctx, client.B().Exists().Key(countKey(other.Key), waitKey(other.Key)).Build()).AsInt64(); n != 0 {
		t.Fatalf("a right answer left %d keys", n)
	}
}
