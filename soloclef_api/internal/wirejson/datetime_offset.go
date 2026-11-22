package wirejson

import (
	"fmt"
	"time"
)

// DateTimeOffset renders a moment in UTC with the offset spelled "+00:00":
// seconds always, and the fraction (in microseconds) only when there is one.
//
// It is one of the two datetime spellings the API answers with; most answers
// use DateTimeZ's "Z". Both are RFC 3339.
func DateTimeOffset(t time.Time) string {
	utc := t.UTC()
	text := utc.Format("2006-01-02T15:04:05")
	if microseconds := utc.Nanosecond() / 1000; microseconds != 0 {
		text += fmt.Sprintf(".%06d", microseconds)
	}
	return text + "+00:00"
}
