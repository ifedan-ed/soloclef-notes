package appupdates

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/database"
)

// Store is the updates' tables (migration 00038), through the queries
// sqlc generates from queries.sql.
type Store struct {
	pool *pgxpool.Pool
	// asked remembers which lines this process recorded as asked about, and
	// when, so the manifest route writes to Postgres at most once per line
	// every askedEvery instead of attempting an upsert on every app start
	// (an upsert that changes nothing still locks the row). Emptied when it
	// reaches askedRemembered lines: the headers are the caller's to choose,
	// so the memory they can take is bounded.
	askedMu sync.Mutex
	asked   map[string]time.Time
	now     func() time.Time
}

// askedRemembered bounds Store.asked. Real lines are a handful (a channel
// per platform per build line); forgetting them all costs one upsert each.
const askedRemembered = 1024

// askedEvery is how often a line's last_seen is brought up to date. The
// same interval is in RecordRuntimeAsked, for the other replicas.
const askedEvery = 10 * time.Minute

// NewStore builds the store on an open pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, asked: map[string]time.Time{}, now: time.Now}
}

// Row is one app_updates row: an update or a directive, as signed.
type Row struct {
	ID        string
	Channel   string
	Platform  string
	Runtime   string
	Kind      string
	Body      []byte
	Signature string
	Message   string
	Commit    string
	CreatedAt time.Time
}

// StoredFile is a file to keep with its compressed copies (publish.go
// makes them).
type StoredFile struct {
	Hash        string
	ContentType string
	Body        []byte
	Gzip        []byte
	Brotli      []byte
}

// Save stores a row and its files in one transaction, so a phone can never
// see a manifest whose files are not there yet.
func (s *Store) Save(ctx context.Context, row Row, files []StoredFile) error {
	_, err := database.Write(ctx, s.pool, func(ctx context.Context, tx pgx.Tx, _ *database.Effects) (struct{}, error) {
		q := New(tx)
		for _, f := range files {
			if err := q.SaveAsset(ctx, SaveAssetParams{Hash: f.Hash, ContentType: f.ContentType, Size: int64(len(f.Body)),
				Body: f.Body, BodyGzip: f.Gzip, BodyBr: f.Brotli}); err != nil {
				return struct{}{}, fmt.Errorf("storing %s: %w", f.Hash, err)
			}
		}
		if err := q.SaveUpdate(ctx, SaveUpdateParams{ID: row.ID, Channel: row.Channel, Platform: row.Platform,
			RuntimeVersion: row.Runtime, Kind: row.Kind, Body: row.Body, Signature: row.Signature,
			Message: row.Message, GitCommit: row.Commit, CreatedAt: row.CreatedAt}); err != nil {
			return struct{}{}, err
		}
		for _, f := range files {
			if err := q.SaveUpdateFile(ctx, SaveUpdateFileParams{UpdateID: row.ID, Hash: f.Hash}); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

// Latest is the newest row for a channel, platform and runtime: what a
// phone asking with them is told. ok is false when nothing was published.
func (s *Store) Latest(ctx context.Context, channel, platform, runtime string) (Row, bool, error) {
	r, err := New(s.pool).LatestUpdate(ctx, LatestUpdateParams{Channel: channel, Platform: platform, RuntimeVersion: runtime})
	if errors.Is(err, pgx.ErrNoRows) {
		return Row{}, false, nil
	}
	if err != nil {
		return Row{}, false, err
	}
	return Row{ID: r.ID, Channel: channel, Platform: platform, Runtime: runtime, Kind: r.Kind,
		Body: r.Body, Signature: r.Signature, CreatedAt: r.CreatedAt}, true, nil
}

// Encodings of a stored file.
const (
	EncIdentity = ""
	EncGzip     = "gzip"
	EncBrotli   = "br"
)

// Asset reads one file in the encoding asked for. ok is false for a hash
// nothing published.
func (s *Store) Asset(ctx context.Context, hash, enc string) (contentType string, body []byte, ok bool, err error) {
	switch enc {
	case EncIdentity, EncGzip, EncBrotli:
	default:
		return "", nil, false, fmt.Errorf("encoding %q", enc)
	}
	r, err := New(s.pool).AssetIn(ctx, AssetInParams{Encoding: enc, Hash: hash})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	return r.ContentType, r.Body, true, nil
}

// Asked records that an installed build asked about a runtime. It reaches
// Postgres at most once every askedEvery per line from this process, and
// the statement itself writes at most that often across every replica, so
// a busy app costs a map lookup, not a write, on most starts.
func (s *Store) Asked(ctx context.Context, channel, platform, runtime string) error {
	line := channel + "\x00" + platform + "\x00" + runtime
	now := s.now()
	s.askedMu.Lock()
	last, seen := s.asked[line]
	s.askedMu.Unlock()
	if seen && now.Sub(last) < askedEvery {
		return nil
	}
	if err := New(s.pool).RecordRuntimeAsked(ctx, RecordRuntimeAskedParams{Channel: channel, Platform: platform, RuntimeVersion: runtime}); err != nil {
		return err
	}
	s.askedMu.Lock()
	if len(s.asked) >= askedRemembered {
		clear(s.asked)
	}
	s.asked[line] = now
	s.askedMu.Unlock()
	return nil
}

// LastAsked is when an installed build last asked about this runtime; ok is
// false if none ever did.
func (s *Store) LastAsked(ctx context.Context, channel, platform, runtime string) (time.Time, bool, error) {
	t, err := New(s.pool).RuntimeLastAsked(ctx, RuntimeLastAskedParams{Channel: channel, Platform: platform, RuntimeVersion: runtime})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	return t, err == nil, err
}

// Line is one channel, platform and runtime: its newest row (if any) and
// when installed builds last asked (if they did). `soloclef-api
// app-updates list` prints these.
type Line struct {
	Channel, Platform, Runtime string
	Latest                     *Row
	Updates                    int64
	LastAsked                  *time.Time
}

// Lines lists every channel, platform and runtime that has an update or
// that installed builds asked about, most recent activity first.
func (s *Store) Lines(ctx context.Context) ([]Line, error) {
	q := New(s.pool)
	newest, err := q.NewestPerLine(ctx)
	if err != nil {
		return nil, err
	}
	asked, err := q.RuntimesAsked(ctx)
	if err != nil {
		return nil, err
	}
	type key struct{ channel, platform, runtime string }
	byKey := map[key]*Line{}
	line := func(k key) *Line {
		if l, ok := byKey[k]; ok {
			return l
		}
		l := &Line{Channel: k.channel, Platform: k.platform, Runtime: k.runtime}
		byKey[k] = l
		return l
	}
	for _, n := range newest {
		l := line(key{n.Channel, n.Platform, n.RuntimeVersion})
		l.Latest = &Row{ID: n.ID, Channel: n.Channel, Platform: n.Platform, Runtime: n.RuntimeVersion,
			Kind: n.Kind, Message: n.Message, Commit: n.GitCommit, CreatedAt: n.CreatedAt}
		l.Updates = n.Updates
	}
	for _, a := range asked {
		last := a.LastSeen
		line(key{a.Channel, a.Platform, a.RuntimeVersion}).LastAsked = &last
	}
	out := make([]Line, 0, len(byKey))
	for _, l := range byKey {
		out = append(out, *l)
	}
	activity := func(l Line) time.Time {
		var t time.Time
		if l.Latest != nil {
			t = l.Latest.CreatedAt
		}
		if l.LastAsked != nil && l.LastAsked.After(t) {
			t = *l.LastAsked
		}
		return t
	}
	sort.Slice(out, func(i, j int) bool {
		ti, tj := activity(out[i]), activity(out[j])
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		// A stable order for lines with the same moment.
		return out[i].Channel+out[i].Platform+out[i].Runtime < out[j].Channel+out[j].Platform+out[j].Runtime
	})
	return out, nil
}

// Prune keeps the newest keep rows of every channel, platform and runtime,
// deletes the rest, then deletes the files no remaining update uses. It
// returns how many rows and files went. A phone only ever fetches the
// newest manifest's files, so files of older updates are safe to drop (the
// spec's "never change or remove an asset" is about a URL changing under a
// manifest a phone may still be reading, which a kept update's files never
// do).
func (s *Store) Prune(ctx context.Context, keep int) (updates, files int64, err error) {
	if keep < 1 {
		return 0, 0, errors.New("keep at least 1 update per line")
	}
	type counts struct{ updates, files int64 }
	c, err := database.Write(ctx, s.pool, func(ctx context.Context, tx pgx.Tx, _ *database.Effects) (counts, error) {
		q := New(tx)
		u, err := q.DeleteOlderUpdates(ctx, int64(keep))
		if err != nil {
			return counts{}, err
		}
		f, err := q.DeleteUnusedAssets(ctx)
		return counts{u, f}, err
	})
	return c.updates, c.files, err
}

// Delete removes one row by id (its files go at the next prune). Deleting
// the newest update of a line makes the one before it current again;
// phones that already run the deleted one keep it until something newer
// comes (use rollback to take it away).
func (s *Store) Delete(ctx context.Context, id string) (bool, error) {
	if !uuidRe.MatchString(id) {
		return false, fmt.Errorf("%q is not an update id", id)
	}
	n, err := New(s.pool).DeleteUpdate(ctx, id)
	return n == 1, err
}
