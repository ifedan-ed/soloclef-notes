package mailconfirm

import (
	"encoding/json"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestbody"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/maildrafts"
)

// editBody is an edit as the card posts it: the content it was opened on,
// and the whole of each editable field as it should now be.
type editBody struct {
	// ContentHash is the draft's content_hash as the editor was opened on
	// it: an edit of a draft that changed meanwhile is refused.
	ContentHash string               `json:"content_hash"`
	To          []maildrafts.Address `json:"to"`
	Cc          []maildrafts.Address `json:"cc"`
	Bcc         []maildrafts.Address `json:"bcc"`
	Subject     string               `json:"subject"`
	Body        string               `json:"body"`
	// KeepAttachments is the positions of the files the message keeps. It
	// is required, not defaulted: a card that left it out must not take
	// every file off the message, nor keep one the person removed.
	KeepAttachments *[]int `json:"keep_attachments"`
}

// mostKeptFiles bounds the positions an edit may name. A draft carries a
// few files; the guard checks each position against the draft.
const mostKeptFiles = 64

// wellFormed reports a body that is a card's edit, before the guard judges
// its content.
func (b editBody) wellFormed() bool {
	return b.ContentHash != "" && len(b.ContentHash) <= 128 && b.KeepAttachments != nil && len(*b.KeepAttachments) <= mostKeptFiles
}

// editStatusOf is the HTTP status of each refusal only an edit gives.
var editStatusOf = map[string]int{
	maildrafts.ErrEditConflict.Code:  http.StatusConflict,
	maildrafts.ErrDraftReplaced.Code: http.StatusGone,
	maildrafts.InvalidEditCode:       http.StatusUnprocessableEntity,
}

func (r Routes) edit(ctx huma.Context) {
	c, ok := r.begin(ctx)
	if !ok {
		return
	}
	var body editBody
	if json.Unmarshal(requestbody.Buffered(ctx.Context()), &body) != nil || !body.wellFormed() {
		r.Errors.Write(c.response, http.StatusUnprocessableEntity,
			`The body must be {"content_hash": ..., "to": [...], "cc": [...], "bcc": [...], "subject": ..., "body": ..., "keep_attachments": [...]}`, c.requestID)
		return
	}
	view, err := r.Guard.Edit(ctx.Context(), c.caller.UserID, ctx.Param("draft_id"), maildrafts.Edit{
		BaseHash: body.ContentHash, To: body.To, Cc: body.Cc, Bcc: body.Bcc,
		Subject: body.Subject, Body: body.Body, KeepAttachments: *body.KeepAttachments,
	})
	if r.refused(c, err) {
		return
	}
	if err != nil {
		r.failed(c, "could not edit the draft", err)
		return
	}
	r.answer(c, view)
}
