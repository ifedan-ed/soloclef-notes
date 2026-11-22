package produce

import "git.danvics.com/danvics/soloclef/soloclef_celery/celery"

// LogContext is the publishing request's own log context, which this app
// carries into every task it enqueues in the soloclef_log_context header, so a
// task published during a request can be traced back to it.
//
// Which fields are set is the caller's choice: the API sets the request id
// always and the user id once the credential is resolved.
type LogContext struct {
	RequestID   string
	UserID      string
	WorkspaceID string
	ThreadID    string
	JobID       string
}

// fields is the header's object: the fields in this fixed order, not sorted,
// with the empty ones left out. All of them empty is no header at all.
func (c LogContext) fields() []celery.LogField {
	ordered := []celery.LogField{
		{Key: "request_id", Value: c.RequestID},
		{Key: "user_id", Value: c.UserID},
		{Key: "workspace_id", Value: c.WorkspaceID},
		{Key: "thread_id", Value: c.ThreadID},
		{Key: "job_id", Value: c.JobID},
	}
	set := make([]celery.LogField, 0, len(ordered))
	for _, field := range ordered {
		if field.Value != "" {
			set = append(set, field)
		}
	}
	return set
}
