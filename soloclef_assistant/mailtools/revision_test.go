package mailtools

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/maildrafts"
)

// versionIn is the draft_version a result or a refusal tells the model.
var versionIn = regexp.MustCompile(`draft_version="([^"]+)"`)

// The user edits a draft on its card, then asks the chat to change it. The
// model's revision of the version it made is refused and it is shown the
// edited draft; its revision of that version keeps every edit it did not
// change.
func TestARevisionStartsFromTheUsersEditsAndKeepsThem(t *testing.T) {
	tools, _, drafts := withJMAP(true)
	made, err := run(t, tools, ada, DraftTool, `{"account_id":"`+jmapBoxID+`","to":["Carol <carol@example.net>"],`+
		`"subject":"Invoice","body":"Paid, thanks."}`)
	if err != nil {
		t.Fatal(err)
	}
	draftID := strings.TrimPrefix(strings.SplitN(made, "\n", 2)[0], draftResultPrefix)
	modelVersion := versionIn.FindStringSubmatch(made)
	if modelVersion == nil || modelVersion[1] != drafts.made[0].ContentHash() {
		t.Fatalf("the result did not give the draft's version: %q", made)
	}

	// The user's edit on the card: another recipient, a copy, a subject.
	edited := drafts.stored[draftID]
	edited.To = []maildrafts.Address{{Name: "Carol Ng", Email: "carol.ng@example.net"}}
	edited.Cc = []maildrafts.Address{{Email: "accounts@example.net"}}
	edited.Subject = "Invoice 42 paid"
	drafts.stored[draftID] = edited

	// The model revises what it remembers, the whole message as it wrote it.
	stale := `{"account_id":"` + jmapBoxID + `","replaces_draft_id":"` + draftID + `","draft_version":"` + modelVersion[1] + `",` +
		`"to":["Carol <carol@example.net>"],"subject":"Invoice","body":"Paid in full, thanks."}`
	_, err = run(t, tools, ada, DraftTool, stale)
	if err == nil || len(drafts.made) != 1 {
		t.Fatalf("a revision of the version before the edit was stored: %v", err)
	}
	// It is shown the draft as the user left it, with its version.
	refusal := err.Error()
	block := regexp.MustCompile(`<current_draft>(.*)</current_draft>`).FindStringSubmatch(refusal)
	if block == nil {
		t.Fatalf("the current draft was not shown: %q", refusal)
	}
	var shown struct {
		To      []string `json:"to"`
		Cc      []string `json:"cc"`
		Subject string   `json:"subject"`
		Body    string   `json:"body"`
		Version string   `json:"draft_version"`
	}
	if err := json.Unmarshal([]byte(block[1]), &shown); err != nil {
		t.Fatal(err)
	}
	if strings.Join(shown.To, ",") != "Carol Ng <carol.ng@example.net>" || strings.Join(shown.Cc, ",") != "accounts@example.net" ||
		shown.Subject != "Invoice 42 paid" || shown.Body != "Paid, thanks." || shown.Version != edited.ContentHash() {
		t.Fatalf("shown = %+v", shown)
	}
	// Leaving out the version is refused the same way.
	if _, err := run(t, tools, ada, DraftTool, `{"account_id":"`+jmapBoxID+`","replaces_draft_id":"`+draftID+`","body":"x"}`); err == nil ||
		!strings.Contains(err.Error(), "<current_draft>") {
		t.Fatalf("a revision without a version: %v", err)
	}

	// Revising the version it was shown, giving only the body, keeps the
	// user's recipients and subject.
	revised, err := run(t, tools, ada, DraftTool, `{"account_id":"`+jmapBoxID+`","replaces_draft_id":"`+draftID+`",`+
		`"draft_version":"`+shown.Version+`","body":"Paid in full, thanks."}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts.made) != 2 || drafts.replaced[1] != draftID {
		t.Fatalf("the revision was not stored over the draft: %v", drafts.replaced)
	}
	result := drafts.made[1]
	if len(result.To) != 1 || result.To[0] != edited.To[0] || len(result.Cc) != 1 || result.Cc[0] != edited.Cc[0] ||
		result.Subject != "Invoice 42 paid" || result.Body != "Paid in full, thanks." {
		t.Fatalf("the revision dropped the user's edits: %+v", result)
	}
	if next := versionIn.FindStringSubmatch(revised); next == nil || next[1] != result.ContentHash() {
		t.Fatalf("the revision's result did not give its version: %q", revised)
	}
}

func TestANewDraftNeedsRecipientsAndText(t *testing.T) {
	tools, _, drafts := withJMAP(true)
	for name, args := range map[string]string{
		"no to":   `{"account_id":"` + jmapBoxID + `","subject":"s","body":"b"}`,
		"no body": `{"account_id":"` + jmapBoxID + `","to":["a@example.net"],"subject":"s"}`,
	} {
		if _, err := run(t, tools, ada, DraftTool, args); err == nil {
			t.Errorf("%s was drafted", name)
		}
	}
	if len(drafts.made) != 0 {
		t.Fatalf("drafts were stored: %+v", drafts.made)
	}
}
