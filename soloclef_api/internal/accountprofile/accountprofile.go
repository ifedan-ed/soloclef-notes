// Package accountprofile serves the caller's own account: the profile and the
// settings that are the account's.
//
//	GET    /users/me                  the profile
//	PATCH  /users/me                  its display name and picture
//	DELETE /users/me                  deactivate, then erase
//	GET    /api/v1/users/me/settings  chat instructions, citations, API access
//	PATCH  /api/v1/users/me/settings  change any of the three (settings_route.go)
//
// The caller's own id is the whole predicate on every one of them, so these
// routes cannot answer about anybody else. Five things about the first three
// are worth reading before the routes.
//
// **The read is the one route of the three a gated credential may use.** An
// API key reaches it, and is shown the account's address and its
// `is_superuser` flag. That is the account's own data, read with a
// credential the account minted — but it is the reason the other two need
// an interactive session, and it is worth knowing that a leaked key reads
// the owner's address.
//
// **Nothing here renders another account's anything.** The field that would
// be a leak is the address, and it is the caller's own: the profile is built
// from one row, found by the caller's own id.
//
// **The stored address is not re-validated on the way out.** It is checked
// where it is written; re-parsing it on every read could only turn a row
// written outside the API into a 500 for its own owner.
//
// **The update writes two nullable text columns and nothing else.** The
// address and the password are not fields of the update at all (they have
// routes of their own, with their own checks), and the body is the API's
// strictest: a field it does not declare is refused, which is how a client
// that sends `email` or `password` learns it was not changed
// (internal/requestbody.RefuseExtras).
//
// **The delete is two transactions and a compensation, like the document
// delete.** It deactivates the account, signs every device out,
// commits, and *then* enqueues the erasure — putting `is_active` back and
// answering 503 if the enqueue fails, because an account locked out of a
// deletion that never runs is worse than one that is still signed in. That is
// not a `database.Effects` case: an effect runs after a commit and cannot fail
// the request, and this one has to.
package accountprofile

import (
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestbody"
)

// The three paths, which are **not** under /api/v1: every client calls them
// at the application root. So `/api/v1/users/me/memory` and `/users/me` are
// two different prefixes for the same account, and the proxy's matchers
// say /users in their own block, because the `/api/v1/*` directive does not
// cover these (docker/proxy-go).
const (
	ReadPath   = "/users/me"
	UpdatePath = "/users/me"
	DeletePath = "/users/me"
)

// The two columns the update may write, which are also the two
// RefuseExtras allows.
var updatableFields = []string{"display_name", "avatar_url"}

// The refusals, word for word.
const (
	// sessionRequired is the refusal of a route that needs an interactive
	// session, shared with the key list and the account's own memory. The
	// read is **not** behind it.
	sessionRequired = "This action requires an interactive session"
	// queueFailed is the delete's 503, for an erasure that could not be
	// queued.
	queueFailed = "Could not start account deletion. Please try again."
)

// EraseTask is the job the delete enqueues, run by the Go worker
// (soloclef_worker/internal/accounterasure). It is not a heavy task and
// does not ignore its result, so it goes on the default queue with the
// protocol's defaults for everything else (soloclef_celery/routing).
const EraseTask = "erase_account"

// The line each route writes to the log before its sanitised 500.
const (
	readUnserved   = "the account profile could not be served"
	updateUnserved = "the account profile could not be updated"
	deleteUnserved = "the account could not be deactivated"
)

// Profile is a `"user"` row as the profile answer renders it.
type Profile struct {
	ID    string
	Email string
	// Active, Superuser and Verified are the account's three flags.
	Active      bool
	Superuser   bool
	Verified    bool
	DisplayName *string
	AvatarURL   *string
}

// Changes is a validated update: whether each field was mentioned, and
// what it carried.
//
// Both are requestbody.MaybeText rather than pointers, because the two are
// different writes: an omitted field is not written at all while a field
// mentioned as null writes NULL, which both columns accept.
type Changes struct {
	DisplayName requestbody.MaybeText
	AvatarURL   requestbody.MaybeText
}

// Mentions reports whether the body asked for any column to be written. A body
// that mentions nothing emits no UPDATE.
func (c Changes) Mentions() bool {
	return c.DisplayName.Present || c.AvatarURL.Present
}

// Deactivation is what the delete writes before it enqueues: the instant every
// refresh token is stamped with.
type Deactivation struct {
	At time.Time
}
