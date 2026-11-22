package restclient

import (
	"fmt"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/orderedjson"
)

// failureHints turn a status into one actionable sentence for the model.
var failureHints = map[int]string{
	401: "Authentication failed — the Soloclef Notes API key is invalid or expired.",
	402: "The account is out of credits for this operation.",
	403: "Access denied — the token lacks permission, or API access is switched " +
		"off for this account (switch it on in Soloclef Notes, Settings, API access).",
	404: "The requested resource was not found.",
	429: "Rate limited by the backend — retry after a short pause.",
}

// explainFailure turns an error response into the one sentence the model is
// shown: a hint for the statuses a caller can act on, with the backend's own
// words when it gave any.
func explainFailure(status int, body []byte) string {
	detail := extractDetail(body)
	hint, hinted := failureHints[status]
	if detail != "" && hinted {
		return fmt.Sprintf("%s (server said: %s)", hint, detail)
	}
	if detail != "" {
		return fmt.Sprintf("Soloclef Notes returned %d: %s", status, detail)
	}
	if hinted {
		return hint
	}
	return fmt.Sprintf("Soloclef Notes returned HTTP %d.", status)
}

// extractDetail reads the backend's own words out of an error body: the
// "detail" member, a "message" inside it when it is itself an object, and
// otherwise the body printed with orderedjson.Display.
//
// A body that is not JSON, an empty one included, is used as trimmed text. An
// empty body therefore yields no detail at all, where decoding it as JSON null
// would put the word "None" in the message.
func extractDetail(body []byte) string {
	if len(strings.TrimSpace(string(body))) == 0 {
		return ""
	}
	parsed, err := orderedjson.DecodeAny(body)
	if err != nil {
		return strings.TrimSpace(string(body))
	}
	if parsed.Kind != orderedjson.Object {
		return orderedjson.Display(parsed)
	}
	detail, present := parsed.Lookup("detail")
	if !present {
		detail = parsed
	}
	if detail.Kind == orderedjson.Object {
		if message, ok := detail.Lookup("message"); ok && orderedjson.Display(message) != "" {
			return orderedjson.Display(message)
		}
		return orderedjson.Display(detail)
	}
	return orderedjson.Display(detail)
}
