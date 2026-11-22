package chat

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/humawriter"
)

// PreviewPath is what a call waiting for approval will change, for its
// card: GET with ?call_id=.
const PreviewPath = "/api/v1/threads/{thread_id}/pending-interrupts/preview"

// Previewer works out what a waiting call will change, from what the
// service it changes holds now; mine is false for a tool that has no
// preview. err is the reason the change cannot be made, in words for the
// person (it is the tool's own refusal, which the model would read too).
//
// It is how the Nextcloud tools that change a contact, an event or a note
// show the change on their card, field by field, before it is approved
// (nextcloudtools.Tools.Preview): the arguments alone say what the model
// asked for, not what it will replace.
type Previewer func(ctx context.Context, userID, tool string, args json.RawMessage) (preview any, mine bool, err error)

// previewAnswer is the route's answer: the change, or why it cannot be
// made.
type previewAnswer struct {
	Preview any    `json:"preview,omitempty"`
	Refusal string `json:"refusal,omitempty"`
}

// preview answers what a waiting call will change. The call is read from
// the paused turn the server keeps, never from the request: what is
// previewed is the call that runs when it is approved, with the very
// arguments it will run with.
func (r Routes) preview(ctx huma.Context) {
	s := r.Service
	response := humawriter.New(ctx)
	answer := newAnswerer(ctx, response, r.Errors, s.Logger, "a waiting action's preview could not be made")
	thread, ok := r.threadFor(answer)
	if !ok {
		return
	}
	callID := ctx.Query("call_id")
	absent := func() {
		answer.coded(http.StatusNotFound, codeNotAwaiting, notAwaiting, nil)
	}
	if callID == "" || s.Previews == nil {
		absent()
		return
	}
	turn, kept, err := (savedTurns{s.Store}).load(ctx.Context(), thread.ID)
	if err != nil {
		answer.fail("could not read the paused turn's choices", err)
		return
	}
	if !kept {
		absent()
		return
	}
	turn.UserID = thread.UserID
	built, err := s.Assembler.Build(ctx.Context(), turn)
	if err != nil {
		answer.refuse(err, "could not build the turn's agent")
		return
	}
	defer built.Close()
	waiting, err := built.Agent.Pending(ctx.Context(), agentThread(thread.ID))
	if err != nil {
		answer.fail("could not read what is waiting", err)
		return
	}
	for _, w := range waiting {
		if w.CallID != callID || w.Question != nil {
			continue
		}
		change, mine, err := s.Previews(ctx.Context(), thread.UserID, w.Tool, json.RawMessage(w.Args))
		switch {
		case !mine:
			absent()
		case ctx.Context().Err() != nil:
			answer.fail("the preview was cancelled", ctx.Context().Err())
		case err != nil:
			// The change cannot be made as asked (the event was deleted
			// meanwhile, the calendar is read-only): the card says why, and
			// the person rejects it.
			writeJSON(response, http.StatusOK, previewAnswer{Refusal: err.Error()})
		default:
			writeJSON(response, http.StatusOK, previewAnswer{Preview: change})
		}
		return
	}
	absent()
}
