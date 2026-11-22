package wirejson

import (
	"net/http"
	"strconv"
)

// Send writes a rendered body: application/json, with a length rather than
// chunked framing, and nothing else.
func Send(response http.ResponseWriter, status int, body []byte) {
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Content-Length", strconv.Itoa(len(body)))
	response.WriteHeader(status)
	_, _ = response.Write(body)
}

// SendNoContent writes a 204: the JSON content type, no body, and —
// deliberately — no Content-Length, which net/http writes for this status.
func SendNoContent(response http.ResponseWriter) {
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(http.StatusNoContent)
}
