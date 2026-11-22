package requestnumber

import (
	"errors"
	"net/url"
	"reflect"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
)

func TestParseAcceptsAPlainInteger(t *testing.T) {
	for text, want := range map[string]int64{
		"0":                    0,
		"7":                    7,
		"+7":                   7,
		"-7":                   -7,
		"007":                  7,
		"9223372036854775807":  9223372036854775807,
		"-9223372036854775808": -9223372036854775808,
		// Past int32, so the query must be the thing that fails, not the parse.
		"3000000000": 3000000000,
	} {
		got, failure, err := Parse(text, "path", "folder_id")
		if err != nil || failure != nil {
			t.Errorf("%q: got %v, %v", text, failure, err)
			continue
		}
		if got != want {
			t.Errorf("%q: got %d, want %d", text, got, want)
		}
	}
}

func TestParseReportsAValueThatIsNotAWholeNumberAsAFailure(t *testing.T) {
	// "1.0", " 7" and "7 " are read, not refused (TestParseReadsTheForgivingForms).
	for _, text := range []string{"", "abc", "1e3", "0x10", "٧"} {
		_, failure, err := Parse(text, "query", "hours")
		if err != nil {
			t.Errorf("%q: got an error, want a failure: %v", text, err)
			continue
		}
		want := &errorenvelope.Failure{
			Location: []string{"query", "hours"},
			Message:  errorenvelope.IntegerExpected,
		}
		if !reflect.DeepEqual(failure, want) {
			t.Errorf("%q: got %+v, want %+v", text, failure, want)
		}
	}
}

func TestParseReportsANumberPastInt64AsOutOfRange(t *testing.T) {
	// A whole number too wide for any column is the route's 500, not a 422:
	// the request was well formed.
	for _, text := range []string{"99999999999999999999", "-99999999999999999999"} {
		if _, _, err := Parse(text, "path", "folder_id"); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("%q: got %v, want ErrOutOfRange", text, err)
		}
	}
}

// The forgiving forms WholeNumber reads, and the ones it refuses. They are
// the reason internal/requestnumber is not a regular expression.
func TestParseReadsTheForgivingForms(t *testing.T) {
	accepted := map[string]int64{
		"1":                  1,
		"+1":                 1,
		"-1":                 -1,
		" 1 ":                1,
		"\t1\n":              1,
		"\r1":                1,
		"\v1":                1,
		"\f1":                1,
		" 1":                 1,
		" 1":                 1,
		"　1":                 1,
		"1 ":                 1,
		"1_0":                10,
		"1_0_0":              100,
		"1_0_0_0":            1000,
		"00_1":               1,
		"0_0":                0,
		"0001":               1,
		"+0":                 0,
		"-0":                 0,
		"1.0":                1,
		"1.00":               1,
		"1.000000":           1,
		"1.0000000000000000": 1,
		"0.0":                0,
		"+1.0":               1,
		"-1.0":               -1,
		"1_000.0":            1000,
		"10_0.00":            100,
	}
	for text, want := range accepted {
		value, failure, err := Parse(text, "query", "hours")
		if failure != nil || err != nil {
			t.Errorf("Parse(%q) refused it; want %d", text, want)
			continue
		}
		if value != want {
			t.Errorf("Parse(%q) = %d, want %d", text, value, want)
		}
	}

	refused := []string{
		"", " ", "_1", "1_", "1__0", "1.5", "1e3", "1.0e3", "1e-3", "0x10",
		"0b1", "0o7", "+_1", "- 1", "1 000", "1,0", "1+1", "--1", "++1",
		"1.0_0", ".0", "1.", "1.0000000000000001", "inf", "nan", "None",
		"true", "٢", "１", "١٢", "1\x001", "1.0.0",
	}
	for _, text := range refused {
		_, failure, err := Parse(text, "query", "hours")
		if failure == nil || err != nil {
			t.Errorf("Parse(%q) did not refuse it; want a 422 failure", text)
		}
	}
}

// A whole number too wide for an int64 is not a 422: it is the query or the
// arithmetic that cannot hold it, and a sanitised 500.
func TestParseReportsAnIntegerTooWideAsOutOfRangeRatherThanInvalid(t *testing.T) {
	for _, text := range []string{"9999999999999999999999999", "-9999999999999999999999999", "9_999_999_999_999_999_999_999"} {
		_, failure, err := Parse(text, "path", "folder_id")
		if failure != nil {
			t.Errorf("Parse(%q) answered 422; want ErrOutOfRange (a 500)", text)
		}
		if !errors.Is(err, ErrOutOfRange) {
			t.Errorf("Parse(%q) error = %v, want ErrOutOfRange", text, err)
		}
	}
}

// A repeated query parameter is read as its last occurrence, where
// url.Values.Get returns its first, which is a difference of *which row* a
// route answers about.
func TestARepeatedParameterIsReadAsItsLastOccurrence(t *testing.T) {
	query, err := url.ParseQuery("hours=1&hours=48&other=x")
	if err != nil {
		t.Fatalf("ParseQuery: %v", err)
	}
	if value, present := QueryValue(query, "hours"); !present || value != "48" {
		t.Errorf("read %q (present=%v), want the last occurrence 48", value, present)
	}
	if value, present := QueryValue(query, "nothing"); present || value != "" {
		t.Errorf("read %q (present=%v) for a parameter nobody sent", value, present)
	}
	// Present and empty is not absent, which is what separates a required
	// parameter's "Field required" from its integer refusal.
	empty, _ := url.ParseQuery("hours=")
	if _, present := QueryValue(empty, "hours"); !present {
		t.Error("an empty value was read as an absent parameter")
	}
}
