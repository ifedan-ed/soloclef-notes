package automationdrafts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestbody"
)

// # The card's edits are kept on the draft
//
// The person changes a draft's fields on its card, and the card saves each
// change here (PUT DraftPath) as they make it. Until it did, an edit lived
// only on the card until Create, and the chat, asked "make it weekly",
// revised the draft from what it had drafted: the person's edits were
// gone with the old card, without a word.
//
// Now the draft row is what the person sees. A save names the version it
// was made over (the view's version, the SHA-256 of the stored request), so
// a save over a draft the chat replaced, or another tab changed, meanwhile
// is refused (ErrEditConflict's status), never laid over it. The chat's
// tool names the version of the draft it revises the same way
// (soloclef_assistant/automationdrafts, revise.go), and so starts from the
// person's version.

// Checker is the create route's own check of a create request
// (internal/automations.Checker): an edit is kept only if Create would take
// it, as a drafted request is.
type Checker interface {
	Check(ctx context.Context, userID string, request []byte) ([]string, error)
}

// The codes of an edit's refusals, as the card tells them apart.
const (
	codeEditConflict = "draft_edit_conflict"
	codeNotWaiting   = "draft_not_pending"
	codeInvalid      = "draft_invalid"
)

// What a person is told about an edit that was not kept.
const (
	editConflict = "This draft changed after you opened it (the chat may have replaced it, or it was changed in another tab), so your change was not saved."
)

// errChanged is a save over a version that is no longer the draft's.
var errChanged = errors.New("automationdrafts: the draft changed")

// editBody is a card's save: the version it was showing, and the whole
// request as it should now be.
type editBody struct {
	Version string          `json:"version"`
	Request json.RawMessage `json:"request"`
}

// edit keeps the person's edit on the draft and answers with the draft as
// it now is (its new version included).
func (r Routes) edit(c call) {
	var body editBody
	if json.Unmarshal(requestbody.Buffered(c.ctx.Context()), &body) != nil || body.Version == "" || len(body.Version) > 128 || len(body.Request) == 0 {
		c.routes.Errors.Write(c.response, http.StatusUnprocessableEntity, `The body must be {"version": ..., "request": {...}}`, c.requestID)
		return
	}
	ctx := c.ctx.Context()
	problems, err := r.Checker.Check(ctx, c.userID, body.Request)
	if err != nil {
		c.fail("could not check the edited draft", err)
		return
	}
	if len(problems) > 0 {
		c.routes.Errors.WriteCoded(c.response, http.StatusUnprocessableEntity, codeInvalid, strings.Join(problems, "; "), c.requestID)
		return
	}
	err = pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		q := New(tx)
		held, err := q.LockDraftForEdit(ctx, LockDraftForEditParams{ID: c.draftID, UserID: c.userID})
		if err != nil {
			return err
		}
		if held.Status != "pending" {
			return errNotWaitingEdit
		}
		if held.Version != body.Version {
			return errChanged
		}
		_, err = q.SaveDraftEdit(ctx, SaveDraftEditParams{Request: body.Request, ID: c.draftID, UserID: c.userID})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		c.refuse(http.StatusNotFound, draftAbsent)
	case errors.Is(err, errNotWaitingEdit):
		c.routes.Errors.WriteCoded(c.response, http.StatusGone, codeNotWaiting, draftNotWaiting, c.requestID)
	case errors.Is(err, errChanged):
		c.routes.Errors.WriteCoded(c.response, http.StatusConflict, codeEditConflict, editConflict, c.requestID)
	case err != nil:
		c.fail("could not save the edited draft", err)
	default:
		r.answer(c, http.StatusOK)
	}
}

// errNotWaitingEdit is an edit of a draft that was created, discarded or
// replaced.
var errNotWaitingEdit = errors.New("automationdrafts: the draft is not waiting")
