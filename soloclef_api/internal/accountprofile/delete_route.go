package accountprofile

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/celeryqueue"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/database"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/humawriter"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
	"git.danvics.com/danvics/soloclef/soloclef_celery/produce"
)

// DeleteRoute serves DELETE /users/me (delete_current_user_account).
//
// It has the mark-commit-enqueue-and-revert shape the document delete has:
// the account is deactivated and every
// sign-in ended, that is committed, and *then* the erasure is enqueued —
// because the task reads the row it is about. If the enqueue fails, `is_active`
// goes back and the answer is 503, since an account locked out of a deletion
// that never runs is worse than one that is still signed in. That is not a
// `database.Effects` case: an effect runs after a commit and cannot fail the
// request, and this one has to.
//
// The row deletion itself is the task's. This route erases nothing.
type DeleteRoute struct {
	Pool *pgxpool.Pool
	// Queue is the broker the erasure is published on.
	Queue celeryqueue.Enqueuer
	// Cookies is `clear_session`, which writes the two Set-Cookie headers that
	// end the browser's own session beside the server's
	// (session_cookies.go).
	Cookies CookiePolicy
	Errors  errorenvelope.Writer
	Logger  *slog.Logger
	// Now is the clock the revocation stamp and the cookies' expiry come from.
	// Overridable for tests.
	Now func() time.Time
}

func (r DeleteRoute) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "delete-own-account",
		Method:      http.MethodDelete,
		Path:        DeletePath,
		Summary:     "Lock the caller's own account out and queue its erasure",
		Tags:        []string{"users"},
	}, func(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: r.serve}, nil
	})
}

func (r DeleteRoute) serve(ctx huma.Context) {
	response := humawriter.New(ctx)
	requestID := requestcontext.ID(ctx.Context())

	// Session-only: a leaked personal access token must not be able to
	// destroy the account it was issued from.
	caller, ok := requireSession(ctx, r.Errors, r.Logger, response, requestID, deleteUnserved)
	if !ok {
		return
	}
	now := r.Now
	if now == nil {
		now = time.Now
	}
	at := now().UTC()

	if _, err := database.Write(ctx.Context(), r.Pool,
		func(ctx context.Context, tx pgx.Tx, _ *database.Effects) (struct{}, error) {
			return struct{}{}, LockOut(ctx, tx, caller.UserID, at)
		}); err != nil {
		r.fail(ctx, response, requestID, "could not deactivate the caller's account", err)
		return
	}

	// After the commit: the task reads the account row it is about. The
	// argument is the id as a string, which is what the erase task reads.
	if _, err := r.Queue.Enqueue(ctx.Context(), ErasureOf(caller.UserID,
		celeryqueue.LogContextFor(requestID, caller.UserID))); err != nil {
		r.Logger.LogAttrs(ctx.Context(), slog.LevelError,
			"could not queue an account's erasure",
			slog.String("request_id", requestID),
			slog.String("error", err.Error()))
		// The compensation. Only `is_active` goes back: the refresh tokens
		// stay revoked and the push registrations stay gone, so the account
		// is signed in nowhere and can sign in again.
		if _, revertErr := database.Write(ctx.Context(), r.Pool,
			func(ctx context.Context, tx pgx.Tx, _ *database.Effects) (struct{}, error) {
				return struct{}{}, Reactivate(ctx, tx, caller.UserID)
			}); revertErr != nil {
			r.fail(ctx, response, requestID,
				"could not reactivate an account whose erasure was not queued", revertErr)
			return
		}
		r.Errors.Write(response, http.StatusServiceUnavailable, queueFailed, requestID)
		return
	}

	// The cookies are cleared after the enqueue, so a request that answers
	// 503 carries no Set-Cookie at all: the account is active again then,
	// and its browser stays signed in.
	r.Cookies.Clear(response, ctx.Header("X-Forwarded-Proto"), at)
	wirejson.SendNoContent(response)
}

// ErasureOf is the erase_account task message: one positional string
// argument, the publishing request's log context, and nothing else, so
// every other option is the protocol's default.
func ErasureOf(userID string, context produce.LogContext) produce.Message {
	message := produce.Delay(EraseTask, userID)
	message.Context = context
	return message
}

func (r DeleteRoute) fail(ctx huma.Context, response http.ResponseWriter,
	requestID, reason string, cause error) {
	writeFailure(ctx, r.Errors, r.Logger, response, requestID, reason, cause, deleteUnserved)
}
