package documentdeletion

import (
	"errors"
	"testing"
)

// The status column is jsonb and nothing constrains its shape, so reading the
// state out of it has to decide each shape. Each case below is a row that
// exists in a database somewhere.
func TestStateOfReadsTheStatusColumn(t *testing.T) {
	cases := map[string]struct {
		status string
		want   string
	}{
		"the state a document is in":        {`{"state": "ready"}`, "ready"},
		"a state with other keys beside it": {`{"state": "processing", "progress": 3}`, "processing"},
		"an object with no state":           {`{"progress": 3}`, ""},
		"an empty object":                   {`{}`, ""},
		"an empty array, which is falsy":    {`[]`, ""},
		"a zero, which is falsy":            {`0`, ""},
		"an empty string, which is falsy":   {`""`, ""},
		"false":                             {`false`, ""},
		"null":                              {`null`, ""},
		"a state that is not a string":      {`{"state": 3}`, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			state, err := StateOf([]byte(c.status))
			if err != nil {
				t.Fatalf("StateOf(%s): %v", c.status, err)
			}
			if state != c.want {
				t.Errorf("StateOf(%s) = %q, want %q", c.status, state, c.want)
			}
		})
	}
}

// A non-empty status that is not an object cannot be read, and the route
// answers 500 rather than guess "ready" and delete a document that may be
// mid-indexing.
func TestANonEmptyStatusThatIsNotAnObjectIsAFailure(t *testing.T) {
	for _, status := range []string{`5`, `"ready"`, `true`, `["ready"]`} {
		if _, err := StateOf([]byte(status)); !errors.Is(err, ErrStatusIsNotAnObject) {
			t.Errorf("StateOf(%s) = %v, want a refusal", status, err)
		}
	}
}
