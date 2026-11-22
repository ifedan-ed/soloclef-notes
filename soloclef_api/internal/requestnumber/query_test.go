package requestnumber

import (
	"net/url"
	"testing"
)

// `?id=1&id=2` is read as 2: the last value of a repeated parameter is the
// one a single-valued parameter takes, where url.Values.Get would return the
// first.
func TestARepeatedParameterIsReadAsItsLastValue(t *testing.T) {
	for _, test := range []struct {
		query string
		value string
		named bool
	}{
		{"", "", false},
		{"other=1", "", false},
		{"hours=1", "1", true},
		{"hours=", "", true},
		{"hours=1&hours=2", "2", true},
		{"hours=1&hours=2&hours=3", "3", true},
		{"hours=1&hours=", "", true},
		{"hours=&hours=1", "1", true},
	} {
		parsed, err := url.ParseQuery(test.query)
		if err != nil {
			t.Fatal(err)
		}
		value, named := QueryValue(parsed, "hours")
		if named != test.named || value != test.value {
			t.Errorf("%q: got (%q, %v), want (%q, %v)",
				test.query, value, named, test.value, test.named)
		}
	}
}
