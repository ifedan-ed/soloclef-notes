package celeryqueue

import (
	"git.danvics.com/danvics/soloclef/soloclef_celery/produce"
)

// LogContextFor is the log context a task published during a request
// carries, so the worker's log lines for the task can be found from the
// request's: the request id, and the user id once the credential is
// resolved. Either may be empty for work that is not tied to one request.
func LogContextFor(requestID, userID string) produce.LogContext {
	return produce.LogContext{RequestID: requestID, UserID: userID}
}
