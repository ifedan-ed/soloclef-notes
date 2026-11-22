// Package activitysummary serves GET /api/v1/logs/summary: the counts of the
// caller's own activity log over a recent window, which the dashboard polls
// while the account's documents are indexing.
package activitysummary

import (
	"errors"
	"time"
)

// ErrWindowOutOfRange is an absurd number of hours — more than 999,999,999
// days, or a cutoff before year 1 or after year 9999 — which the route
// answers with a 500.
var ErrWindowOutOfRange = errors.New("the time window is out of range")

// Since is the cutoff: now, truncated to the second, less the hours.
//
// The seconds are truncated, or the same request a second apart could
// include a different row. The naive UTC value it
// binds is compared against a timestamptz column with the server's timezone set
// to UTC, which is what a UTC instant means here.
//
// The hours are split into days and a remainder because a Go Duration only
// reaches about 292 years and a cutoff may be any date from year 1 — a
// window of a thousand years is nonsense, but it is answered, not wrapped.
func Since(now time.Time, hours int64) (time.Time, error) {
	days, rest := hours/24, hours%24
	if days > maxDays || days < -maxDays {
		return time.Time{}, ErrWindowOutOfRange
	}

	since := now.UTC().Truncate(time.Second).
		AddDate(0, 0, int(-days)).
		Add(-time.Duration(rest) * time.Hour)
	if year := since.Year(); year < 1 || year > 9999 {
		return time.Time{}, ErrWindowOutOfRange
	}
	return since, nil
}

// maxDays is the widest window, in days, that is computed at all.
const maxDays = 999999999
