package markdownmemory

import (
	"encoding/json"
	"os"
	"testing"
)

// capture is one case of the document table: what was stored, what was
// sent, and the document the save must answer with — or the message it
// must refuse with.
//
// testdata/documents.json holds them. Nothing in it is an account's own
// text: every document was written for this test.
type capture struct {
	Name     string `json:"name"`
	Stored   string `json:"stored"`
	Sent     string `json:"sent"`
	Answered string `json:"answered"`
	Refusal  string `json:"refusal"`
}

func TestSaveAnswersTheDocumentTable(t *testing.T) {
	raw, err := os.ReadFile("testdata/documents.json")
	if err != nil {
		t.Fatalf("read the capture: %v", err)
	}
	var captures []capture
	if err := json.Unmarshal(raw, &captures); err != nil {
		t.Fatalf("decode the capture: %v", err)
	}
	if len(captures) == 0 {
		t.Fatal("the capture is empty")
	}

	for _, want := range captures {
		got := Save(want.Sent, want.Stored)
		if got.Refusal != want.Refusal {
			t.Errorf("%s: refusal %q, want %q",
				want.Name, got.Refusal, want.Refusal)
			continue
		}
		if got.Answer != want.Answered {
			t.Errorf("%s: answered %q, want %q",
				want.Name, got.Answer, want.Answered)
		}
		if got.Write && got.Store != want.Answered {
			t.Errorf("%s: stored %q but answered %q; the two must be one document",
				want.Name, got.Store, got.Answer)
		}
	}
}

// The four documents long enough to be refused for their length are generated
// rather than kept in the table: writing 100 kB of "x" into testdata to
// prove one comparison is a worse fixture than the arithmetic.
func TestSaveRefusesALongDocumentWithItsLength(t *testing.T) {
	const prefix = "## H\n"
	cases := []struct {
		name    string
		sent    string
		refusal string
	}{
		{
			name: "exactly the hard limit is accepted",
			sent: prefix + repeat("x", HardLimit-len(prefix)),
		},
		{
			name:    "one character over",
			sent:    prefix + repeat("x", HardLimit-len(prefix)+1),
			refusal: "Memory exceeds 25,000 character limit (25,001 chars). Consolidate by merging related items, removing outdated entries, and shortening descriptions.",
		},
		{
			name: "over the limit in astral characters, which are one character each",
			sent: prefix + repeat("\U0001f600", HardLimit),
			refusal: "Memory exceeds 25,000 character limit (25,005 chars). Consolidate by merging related items, " +
				"removing outdated entries, and shortening descriptions.",
		},
	}
	for _, tc := range cases {
		got := Save(tc.sent, "")
		if got.Refusal != tc.refusal {
			t.Errorf("%s: refusal %q, want %q", tc.name, got.Refusal, tc.refusal)
		}
		if tc.refusal == "" && !got.Write {
			t.Errorf("%s: nothing was written", tc.name)
		}
	}
}

func repeat(text string, count int) string {
	built := make([]byte, 0, len(text)*count)
	for range count {
		built = append(built, text...)
	}
	return string(built)
}
