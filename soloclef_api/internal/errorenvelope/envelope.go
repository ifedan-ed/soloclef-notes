// Package errorenvelope writes the error body every Soloclef API error has.
//
// The shape is a contract with the web app and the mobile app, installed
// builds included: every refusal is {"error": {...}, "detail": message},
// echoing the request id, and every route refuses in that shape.
package errorenvelope

import (
	"net/http"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// Writer holds what the envelope needs that is deployment-specific.
type Writer struct {
	// ReportURL is where a person reports a problem: the contact page of
	// this deployment's own address.
	ReportURL string
	// Now is overridable for tests only.
	Now func() time.Time
}

// Write sends the refusal, with the route's own message as `detail`.
func (w Writer) Write(response http.ResponseWriter, status int, message, requestID string) {
	w.WriteCoded(response, status, CodeForStatus(status), message, requestID)
}

// WriteCoded sends a refusal whose `code` is the route's own word and not
// the status's. It is for the few refusals a client tells apart by code
// because the status alone does not say which they are: two different 502s
// of one flow, say. Everything else about the body is Write's.
func (w Writer) WriteCoded(response http.ResponseWriter, status int, code, message, requestID string) {
	now := w.Now
	if now == nil {
		now = time.Now
	}

	details := wirejson.NewObject()
	details.Set("code", code)
	details.Set("message", message)
	details.Set("status", status)
	details.Set("request_id", requestID)
	details.Set("timestamp", wirejson.DateTimeOffset(now()))
	details.Set("report_url", w.ReportURL)

	body := wirejson.NewObject()
	body.Set("error", details)
	body.Set("detail", message)

	encoded, err := wirejson.Marshal(body)
	if err != nil {
		http.Error(response, "internal error", http.StatusInternalServerError)
		return
	}

	response.Header().Set("X-Request-ID", requestID)
	wirejson.Send(response, status, encoded)
}

// CodeForStatus is the envelope's error code for an HTTP status.
func CodeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "BAD_REQUEST"
	case http.StatusUnauthorized:
		return "UNAUTHORIZED"
	case http.StatusForbidden:
		return "FORBIDDEN"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case http.StatusConflict:
		return "CONFLICT"
	case http.StatusUnprocessableEntity:
		return "VALIDATION_ERROR"
	case http.StatusTooManyRequests:
		return "RATE_LIMIT_EXCEEDED"
	}
	if status >= 500 {
		return "INTERNAL_ERROR"
	}
	return "CLIENT_ERROR"
}

// GenericServerMessage is app.exceptions.GENERIC_5XX_MESSAGE: a 500 never
// carries the real reason outward.
const GenericServerMessage = "An internal error occurred. Please try again or report this issue if it persists."
