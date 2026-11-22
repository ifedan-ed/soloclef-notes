package searchconnectors

import (
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// truthy is whether a stored value counts as set: null, false, zero in either
// number form, and the empty string, list and object do not. A stored config
// is read with this rule wherever a key may be missing or empty -- a
// mailbox's `_encrypted`, `auth` and `needs_reconnect` -- so an empty value
// is never taken for a real one. testdata/value_tables.json holds the cases.
func truthy(value any) bool {
	switch held := value.(type) {
	case nil:
		return false
	case bool:
		return held
	case string:
		return held != ""
	case wirejson.RawInt:
		return strings.Trim(strings.TrimPrefix(string(held), "-"), "0") != ""
	case float64:
		return held != 0
	case []any:
		return len(held) > 0
	case *wirejson.Object:
		return held.Len() > 0
	}
	// readColumn produces nothing else. A value of another type is a mistake
	// in this package; reading it as true sends it on to a type test that
	// refuses it rather than quietly treating it as absent.
	return true
}
