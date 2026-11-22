package wirejson

import (
	"fmt"
	"time"
)

// DateTimeZ renders a moment in UTC with a "Z": seconds always, and
// the fraction padded to six digits whenever there is one.
//
// It is the datetime spelling most answers use; DateTimeOffset's "+00:00" is the
// other, kept on the routes that have always answered it. Clients read both;
// a route keeps the one it has, so a change of spelling is a decision about
// that route and not a side effect.
func DateTimeZ(t time.Time) string {
	utc := t.UTC()
	text := utc.Format("2006-01-02T15:04:05")
	if microseconds := utc.Nanosecond() / 1000; microseconds != 0 {
		text += fmt.Sprintf(".%06d", microseconds)
	}
	return text + "Z"
}
