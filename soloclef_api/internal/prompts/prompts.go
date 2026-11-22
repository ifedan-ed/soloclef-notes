// Package prompts serves the prompt library a person keeps: the templates
// the chat composer offers on "/".
//
//	GET    /api/v1/prompts
//	POST   /api/v1/prompts
//	PUT    /api/v1/prompts/{prompt_id}
//	DELETE /api/v1/prompts/{prompt_id}
//
// There is no sharing. Soloclef is one person's notes, so on 2026-11-13 the
// community shelf, the copy from it and the publish flag were removed
// (soloclef_schema migration 00015): a prompt is its owner's and nobody
// else's, and a body that still names is_public changes nothing.
//
// The four are one unit: one table, one renderer, one gate, and nothing
// outside their own rows — no queued task, no notification, no push, no
// email, no PostHog capture and no model.
//
// Three things about the module are worth reading before the routes.
//
// **The gate is a session, checked first**, on all four. So an API key is
// refused in the session gate's words before anything else is looked at —
// including before a body that would not validate. The one thing that comes
// earlier is a body that will not *decode*, a 422 the body reader answers
// before any route runs (internal/requestbody).
//
// **The caller's own id is the predicate of every read and every write**, so
// the routes answer about nothing else: another account's prompt is the same
// "Prompt not found" as one that was never made.
//
// **Every 500 of this module carries no CORS headers** (failure.go). That is
// one rule for the whole module rather than a per-route decision, and
// failure.go is the single place it is applied.
package prompts

import (
	"regexp"
	"time"
)

// The four paths, as both apps call them.
const (
	ListPath   = "/api/v1/prompts"
	CreatePath = "/api/v1/prompts"
	UpdatePath = "/api/v1/prompts/{prompt_id}"
	DeletePath = "/api/v1/prompts/{prompt_id}"
)

// ModePattern is the constraint on a prompt's mode, written as a pattern
// because the refusal quotes it (internal/requestbody.TextMatching).
var ModePattern = regexp.MustCompile("^(transform|explore)$")

// The lengths a create and an update accept. `prompt` has a minimum and no
// maximum, which is the column's own `text`.
const (
	nameMinLength   = 1
	nameMaxLength   = 200
	promptMinLength = 1
)

// The refusals, word for word.
const (
	// sessionRequired is the session gate's refusal, shared with the other
	// routes behind it (the key list and the account's own memory).
	sessionRequired = "This action requires an interactive session"
	// promptAbsent is the 404 the update and the delete share.
	promptAbsent = "Prompt not found"
)

// deletedKey is the one key the delete answers with: `{"success":true}`.
const deletedKey = "success"

// The line each route writes to the log before its sanitised 500, so the real
// reason stays in the log and never goes outward
// (errorenvelope.GenericServerMessage).
const (
	listUnserved   = "the prompt list could not be served"
	createUnserved = "the prompt could not be written"
	updateUnserved = "the prompt could not be updated"
	deleteUnserved = "the prompt could not be deleted"
)

// initialVersion is a new prompt's `version`. The column has no default, so
// the insert writes it.
const initialVersion int64 = 1

// refusal is an answer a write decided on inside its transaction: the status
// and the words the route then sends.
type refusal struct {
	Status  int
	Message string
}

// Prompt is a prompts row as PromptRead renders it.
type Prompt struct {
	ID        int64
	Name      string
	Prompt    string
	Mode      string
	Version   int64
	CreatedAt time.Time
}
