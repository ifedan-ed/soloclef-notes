package signintries

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/valkey-io/valkey-go"
)

// The keys: signin:tries:<bucket> holds the count, living Life from the
// last counted try; signin:tries-wait:<bucket> holds the time the next try
// is allowed, in Unix milliseconds, living until then.
func countKey(bucket string) string { return "signin:tries:" + bucket }
func waitKey(bucket string) string  { return "signin:tries-wait:" + bucket }

// beginScript is Begin in one round trip: a wait still running answers the
// milliseconds left; otherwise the try takes its number, and a number past
// the cap is taken straight back (only tries sent together get that far,
// since the cap's own wrong try sets the day's wait). Being one script, no
// other try runs between the check and the count.
//
//	KEYS[1] count  KEYS[2] wait
//	ARGV[1] now (Unix ms)  ARGV[2] max  ARGV[3] life (seconds)
//	answers {n, ms left}; n = 0 when refused
var beginScript = valkey.NewLuaScript(`
local untilMs = tonumber(redis.call("get", KEYS[2]) or "0")
local now = tonumber(ARGV[1])
if untilMs > now then
  return {0, untilMs - now}
end
local n = redis.call("incr", KEYS[1])
if n > tonumber(ARGV[2]) then
  redis.call("decr", KEYS[1])
  return {0, tonumber(ARGV[3]) * 1000}
end
redis.call("expire", KEYS[1], ARGV[3])
return {n, 0}
`)

// takeBackScript decrements only a count that still exists and is above
// zero. A plain DECR on a count that expired meanwhile would make it -1 and
// hand the next guesser a free try.
var takeBackScript = valkey.NewLuaScript(`
local n = tonumber(redis.call("get", KEYS[1]) or "0")
if n > 0 then
  redis.call("decr", KEYS[1])
end
return 0
`)

// ValkeyStore keeps the counts in the Valkey every API replica shares, so an
// account's count is one count however many replicas answer its tries.
//
// It connects on first use, as the rate limiter's counter does: a Valkey
// that is down when the API starts must not stop it serving, and the
// sign-in then answers "unavailable" (never uncounted) until Valkey is back.
type ValkeyStore struct {
	option valkey.ClientOption

	mutex  sync.Mutex
	client valkey.Client
}

// NewValkeyStore reads the address. Every replica must name the same server
// and database, or an account's count would be one per replica.
func NewValkeyStore(url string) (*ValkeyStore, error) {
	option, err := valkey.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("sign-in tries valkey: %w", err)
	}
	// Every read here must see the latest write of another replica.
	option.DisableCache = true
	return &ValkeyStore{option: option}, nil
}

func (s *ValkeyStore) connection() (valkey.Client, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.client != nil {
		return s.client, nil
	}
	client, err := valkey.NewClient(s.option)
	if err != nil {
		return nil, fmt.Errorf("sign-in tries valkey: %w", err)
	}
	s.client = client
	return client, nil
}

// Close releases the connections.
func (s *ValkeyStore) Close() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.client != nil {
		s.client.Close()
		s.client = nil
	}
}

// Begin is Store.Begin.
func (s *ValkeyStore) Begin(ctx context.Context, bucket string, limit int64, life time.Duration, now time.Time) (int64, time.Duration, error) {
	client, err := s.connection()
	if err != nil {
		return 0, 0, err
	}
	answer, err := beginScript.Exec(ctx, client,
		[]string{countKey(bucket), waitKey(bucket)},
		[]string{strconv.FormatInt(now.UnixMilli(), 10), strconv.FormatInt(limit, 10),
			strconv.FormatInt(int64(life/time.Second), 10)}).AsIntSlice()
	if err != nil {
		return 0, 0, fmt.Errorf("counting a sign-in try: %w", err)
	}
	if len(answer) != 2 {
		return 0, 0, fmt.Errorf("counting a sign-in try: %d values answered", len(answer))
	}
	if answer[0] == 0 {
		return 0, max(time.Duration(answer[1])*time.Millisecond, time.Millisecond), nil
	}
	return answer[0], 0, nil
}

// SetWait is Store.SetWait.
func (s *ValkeyStore) SetWait(ctx context.Context, bucket string, until, now time.Time) error {
	d := until.Sub(now)
	if d <= 0 {
		return nil
	}
	client, err := s.connection()
	if err != nil {
		return err
	}
	return client.Do(ctx, client.B().Set().Key(waitKey(bucket)).
		Value(strconv.FormatInt(until.UnixMilli(), 10)).PxMilliseconds(d.Milliseconds()).Build()).Error()
}

// Clear is Store.Clear: both keys in one command.
func (s *ValkeyStore) Clear(ctx context.Context, bucket string) error {
	client, err := s.connection()
	if err != nil {
		return err
	}
	return client.Do(ctx, client.B().Del().Key(countKey(bucket), waitKey(bucket)).Build()).Error()
}

// TakeBack is Store.TakeBack.
func (s *ValkeyStore) TakeBack(ctx context.Context, bucket string) error {
	client, err := s.connection()
	if err != nil {
		return err
	}
	return takeBackScript.Exec(ctx, client, []string{countKey(bucket)}, nil).Error()
}
