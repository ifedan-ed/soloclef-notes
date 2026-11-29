package mailconfirm

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/maildrafts"
)

const anEdit = `{"content_hash":"sha256:abc","to":[{"name":"Cleo","email":"cleo@example.test"}],"cc":[],"bcc":[],` +
	`"subject":"Lunch","body":"Friday?","keep_attachments":[1]}`

func TestAnEditReachesTheGuardWhole(t *testing.T) {
	g := &guard{}
	got := serve(t, g, person, http.MethodPost, at(EditPath), anEdit)
	var view maildrafts.View
	if got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &view) != nil || view.Confirmation == nil ||
		got.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("edit = %d %s %v", got.Code, got.Body, got.Header())
	}
	want := `edit|` + ada + `|` + draft + `|{"BaseHash":"sha256:abc","To":[{"name":"Cleo","email":"cleo@example.test"}],"Cc":[],"Bcc":[],` +
		`"Subject":"Lunch","Body":"Friday?","KeepAttachments":[1]}`
	if len(g.asked) != 1 || g.asked[0] != want {
		t.Fatalf("asked %v", g.asked)
	}
}

func TestAnEditThatIsNotACardsIsRefusedBeforeTheGuard(t *testing.T) {
	for name, body := range map[string]string{
		"no content hash":     strings.Replace(anEdit, `"sha256:abc"`, `""`, 1),
		"no files to keep":    strings.Replace(anEdit, `,"keep_attachments":[1]`, ``, 1),
		"files to keep: null": strings.Replace(anEdit, `[1]}`, `null}`, 1),
		"a flood of files":    strings.Replace(anEdit, `[1]}`, `[`+strings.Repeat(`0,`, 80)+`0]}`, 1),
		"not JSON":            `to: cleo`,
	} {
		g := &guard{}
		if got := serve(t, g, person, http.MethodPost, at(EditPath), body); got.Code != http.StatusUnprocessableEntity || len(g.asked) != 0 {
			t.Errorf("%s: %d, asked %v", name, got.Code, g.asked)
		}
	}
}

func TestTheEditsRefusalsInHTTP(t *testing.T) {
	for err, want := range map[error]int{
		maildrafts.ErrNoDraft:         http.StatusNotFound,
		maildrafts.ErrEditConflict:    http.StatusConflict,
		maildrafts.ErrDraftReplaced:   http.StatusGone,
		maildrafts.ErrDraftNotPending: http.StatusGone,
		&maildrafts.Refusal{Code: maildrafts.InvalidEditCode, Message: "The draft cannot be saved: it has no subject."}: http.StatusUnprocessableEntity,
	} {
		got := serve(t, &guard{err: err}, person, http.MethodPost, at(EditPath), anEdit)
		var envelope struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(got.Body.Bytes(), &envelope)
		if got.Code != want || envelope.Error.Code == "" {
			t.Errorf("%v: %d %s", err, got.Code, got.Body)
		}
	}
}
