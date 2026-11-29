package automationdrafts

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// versionIn is the draft_version a result or a refusal tells the model.
var versionIn = regexp.MustCompile(`draft_version="([0-9a-f]+)"`)

// editOnCard changes a waiting draft as the card's edit would (the API's
// PUT keeps it on the row): change is given the request as a generic value.
func editOnCard(t *testing.T, d *drafts, id string, change func(request map[string]any)) {
	t.Helper()
	var request map[string]any
	if err := json.Unmarshal(d.waiting[id], &request); err != nil {
		t.Fatal(err)
	}
	change(request)
	edited, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	d.waiting[id] = edited
}

func step(request map[string]any) map[string]any {
	return request["definition"].(map[string]any)["plan"].([]any)[0].(map[string]any)["params"].(map[string]any)
}

// The person edits a draft on its card, then asks the chat to change it.
// The model's revision of the version it made is refused and it is shown
// the edited draft; its revision of that version keeps every edit it did
// not change, and everything the tool's form does not speak for.
func TestARevisionStartsFromThePersonsEditsAndKeepsThem(t *testing.T) {
	d := &drafts{notebooks: []Choice{{ID: 7, Title: "Asthma"}, {ID: 8, Title: "Twins"}}, folders: []Choice{{ID: 3, Title: "Papers"}}}
	c := &checker{}
	made := tools(d, c).Tool("ada")
	result, err := run(t, made, asthma)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimPrefix(strings.SplitN(result, "\n", 2)[0], resultPrefix)
	drafted := versionIn.FindStringSubmatch(result)
	if drafted == nil || drafted[1] != versionOf(d.waiting[id]) {
		t.Fatalf("the result did not give the draft's version: %q", result)
	}

	// On the card: a new name, Thursdays at nine, results to Twins, and
	// "ask first" tools no longer run unattended.
	editOnCard(t, d, id, func(request map[string]any) {
		request["name"] = "Asthma, Thursdays"
		request["triggers"].([]any)[0].(map[string]any)["params"] = map[string]any{"cron": "0 9 * * 4", "timezone": "Africa/Lagos"}
		params := step(request)
		params["save_to_notebook_id"] = 8
		params["auto_approve_all"] = false
	})

	// The model revises from what it remembers: refused, nothing stored,
	// and it is shown the draft as the person left it.
	stale := `{"replaces_draft_id":"` + id + `","draft_version":"` + drafted[1] + `","name":"Asthma papers","task":"Summarise new papers on childhood asthma."}`
	_, err = run(t, made, stale)
	if err == nil || len(d.saved) != 1 {
		t.Fatalf("a revision of the version before the edit was stored: %v", err)
	}
	block := regexp.MustCompile(`<current_draft>(.*)</current_draft>`).FindStringSubmatch(err.Error())
	if block == nil {
		t.Fatalf("the current draft was not shown: %v", err)
	}
	var shown map[string]any
	if err := json.Unmarshal([]byte(block[1]), &shown); err != nil {
		t.Fatal(err)
	}
	schedule, _ := shown["schedule"].(map[string]any)
	if shown["name"] != "Asthma, Thursdays" || schedule["cron"] != "0 9 * * 4" || shown["save_results_to_notebook"] != "Twins" ||
		shown["task"] != "Summarise new papers on asthma." || shown["reach"] != "web" || shown["email_me"] != true {
		t.Fatalf("shown = %v", shown)
	}
	current := versionIn.FindStringSubmatch(err.Error())
	if current == nil || current[1] != versionOf(d.waiting[id]) {
		t.Fatalf("the refusal did not give the current version: %v", err)
	}
	// Leaving the version out is refused the same way.
	if _, err := run(t, made, `{"replaces_draft_id":"`+id+`","task":"x"}`); err == nil || !strings.Contains(err.Error(), "<current_draft>") {
		t.Fatalf("a revision without a version: %v", err)
	}

	// Made from the version it was shown, giving the task alone: the
	// person's name, schedule, notebook and setting stay.
	revised, err := run(t, made, `{"replaces_draft_id":"`+id+`","draft_version":"`+current[1]+`","task":"Summarise new papers on childhood asthma."}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.saved) != 2 || d.replaced[1] != id {
		t.Fatalf("the revision did not replace the draft: %v", d.replaced)
	}
	var request map[string]any
	_ = json.Unmarshal(d.saved[1], &request)
	params := step(request)
	trigger := request["triggers"].([]any)[0].(map[string]any)
	if request["name"] != "Asthma, Thursdays" || params["query"] != "Summarise new papers on childhood asthma." ||
		params["save_to_notebook_id"] != float64(8) || params["auto_approve_all"] != false || params["retrieval_scope"] != "web" ||
		trigger["params"].(map[string]any)["cron"] != "0 9 * * 4" || trigger["enabled"] != true {
		t.Fatalf("the revision dropped the person's edits: %s", d.saved[1])
	}
	// The create route's check saw exactly what was kept.
	if string(c.asked[len(c.asked)-1]) != string(d.saved[1]) {
		t.Fatal("the request checked is not the one kept")
	}
	next := versionIn.FindStringSubmatch(revised)
	if next == nil || next[1] != versionOf(d.saved[1]) {
		t.Fatalf("the revision's result did not give its version: %q", revised)
	}

	// Another revision: a folder instead of the schedule, results no longer
	// kept (null clears), the rest as it was.
	newer := strings.TrimPrefix(strings.SplitN(revised, "\n", 2)[0], resultPrefix)
	if _, err := run(t, made, `{"replaces_draft_id":"`+newer+`","draft_version":"`+next[1]+`","when_document_arrives_in_folder":"papers","save_results_to_notebook":null}`); err != nil {
		t.Fatal(err)
	}
	request = nil
	_ = json.Unmarshal(d.saved[2], &request)
	params = step(request)
	trigger = request["triggers"].([]any)[0].(map[string]any)
	if _, kept := params["save_to_notebook_id"]; kept || trigger["type"] != "event" || request["name"] != "Asthma, Thursdays" ||
		params["query"] != "Summarise new papers on childhood asthma." || params["auto_approve_all"] != false {
		t.Fatalf("the second revision = %s", d.saved[2])
	}
}

func TestARevisionsOwnProblems(t *testing.T) {
	d := &drafts{notebooks: []Choice{{ID: 7, Title: "Asthma"}}, folders: []Choice{{ID: 3, Title: "Papers"}}}
	made := tools(d, &checker{}).Tool("ada")
	result, err := run(t, made, asthma)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimPrefix(strings.SplitN(result, "\n", 2)[0], resultPrefix)
	version := versionIn.FindStringSubmatch(result)[1]
	revise := func(more string) string {
		return `{"replaces_draft_id":"` + id + `","draft_version":"` + version + `"` + more + `}`
	}
	for name, c := range map[string]struct{ args, says string }{
		"an empty name":    {revise(`,"name":" "`), "name cannot be empty"},
		"two triggers":     {revise(`,"schedule":{"cron":"0 8 * * *","timezone":"UTC"},"when_document_arrives_in_folder":"Papers"`), "not both"},
		"an unknown key":   {revise(`,"emails":true`), `unknown field "emails"`},
		"a bad reach":      {revise(`,"reach":"internet"`), "reach must be"},
		"no such notebook": {revise(`,"answer_only_from_notebook":"Sepsis"`), `no notebook is called "Sepsis"`},
	} {
		if _, err := run(t, made, c.args); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
	if len(d.saved) != 1 {
		t.Fatalf("refused revisions stored drafts: %d", len(d.saved))
	}
}
