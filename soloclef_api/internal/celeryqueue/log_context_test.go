package celeryqueue

import (
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_celery/produce"
)

// The request id and the user id are bound, and nothing else: a task
// published with an empty thread id would carry a field the envelope did
// not have.
func TestOnlyTheRequestAndTheCallerAreBound(t *testing.T) {
	got := LogContextFor("req_1", "user-1")
	want := produce.LogContext{RequestID: "req_1", UserID: "user-1"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
