package signintries

import (
	"context"
	"sync"
	"time"
)

// MemoryStore keeps the counts in this process. It is for tests only: a
// deployment always counts in Valkey (ValkeyStore), since a per-process count
// would let each replica give a guesser a fresh budget. It keeps the Valkey
// store's semantics, expiry included, under one lock so that its tests of
// concurrent tries mean what they say.
type MemoryStore struct {
	mu     sync.Mutex
	counts map[string]memoryCount
	waits  map[string]time.Time
	// Down makes every call fail, as an unreachable Valkey would.
	Down bool
}

type memoryCount struct {
	n       int64
	expires time.Time
}

var errDown = ErrUnavailable

func (m *MemoryStore) init() {
	if m.counts == nil {
		m.counts = map[string]memoryCount{}
		m.waits = map[string]time.Time{}
	}
}

// Begin is Store.Begin.
func (m *MemoryStore) Begin(_ context.Context, key string, max int64, life time.Duration, now time.Time) (int64, time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return 0, 0, errDown
	}
	m.init()
	if until, ok := m.waits[key]; ok && until.After(now) {
		return 0, until.Sub(now), nil
	}
	c := m.counts[key]
	if !c.expires.After(now) {
		c = memoryCount{}
	}
	if c.n+1 > max {
		return 0, life, nil
	}
	m.counts[key] = memoryCount{n: c.n + 1, expires: now.Add(life)}
	return c.n + 1, 0, nil
}

// SetWait is Store.SetWait.
func (m *MemoryStore) SetWait(_ context.Context, key string, until, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return errDown
	}
	m.init()
	m.waits[key] = until
	return nil
}

// Clear is Store.Clear.
func (m *MemoryStore) Clear(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return errDown
	}
	m.init()
	delete(m.counts, key)
	delete(m.waits, key)
	return nil
}

// TakeBack is Store.TakeBack. Expiry is judged lazily at Begin, so a count
// taken back after its life is simply gone there.
func (m *MemoryStore) TakeBack(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return errDown
	}
	m.init()
	if c, ok := m.counts[key]; ok && c.n > 0 {
		c.n--
		m.counts[key] = c
	}
	return nil
}

// Count is a bucket's count now, for tests.
func (m *MemoryStore) Count(key string) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.counts[key].n
}

// Reset forgets every count, for a test that tries several cases in turn.
func (m *MemoryStore) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counts, m.waits = nil, nil
}
