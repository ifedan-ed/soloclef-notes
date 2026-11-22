package chat

import (
	"context"
	"errors"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/chat/threads"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/answerpdf"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/deliverables"
)

// answerPrinter is threads.Print over the artifact specialist's sandboxes:
// an answer is typeset in its thread's own sandbox, where reports and decks
// are built, because that is where pandoc and LibreOffice are.
//
// It does not wait for a place when the account's sandboxes are all in use
// (a person pressing "Download as PDF" is told to try again, not kept on a
// spinner), and it leaves the sandbox running afterwards: it may be the one
// the thread's next answer builds a report in, and it expires at its idle
// time like any other.
func answerPrinter(workshop deliverables.Workshop) threads.Print {
	return func(ctx context.Context, userID string, threadID int64, doc answerpdf.Document) ([]byte, error) {
		bench, err := workshop.Bench(ctx, deliverables.Owner{UserID: userID, ThreadID: threadID}, deliverables.SandboxWait{})
		var refused *deliverables.WorkshopRefusal
		switch {
		case errors.As(err, &refused) && refused.Code == deliverables.FailureNoSandbox:
			return nil, threads.ErrPrintUnavailable
		case errors.As(err, &refused):
			return nil, threads.ErrPrintBusy
		case err != nil:
			return nil, err
		}
		return answerpdf.Render(ctx, bench, doc)
	}
}
