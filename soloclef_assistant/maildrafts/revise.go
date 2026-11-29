package maildrafts

import "context"

// # Revising a draft
//
// The chat changes a draft it made by making a new one that supersedes it
// (the card of the old one then says it was replaced). The owner may have
// edited the draft on its card in between (edit.go), and the model does
// not see that: a revision written from what the model remembers would
// put back the recipients, subject and text the person changed, and the
// person's edits would be gone without a word.
//
// So a revision names the version it was made from: the content hash of
// the draft as the model was last shown it (the draft tool tells it the
// version of every draft it makes, and shows it the draft as it now stands
// when that version is out of date). Revise supersedes the draft only if it
// still holds that content, checked in the same statement that supersedes
// it; otherwise it refuses with ErrRevisionStale and stores nothing, and
// the tool shows the model the current draft to revise instead.

// Revision names the draft a new draft replaces and the version of it the
// new one was made from. The zero Revision is a new draft.
type Revision struct {
	DraftID string
	// Version is the ContentHash of the draft the revision was based on.
	Version string
}

// ErrRevisionStale is a revision of a version of the draft that is no
// longer the stored one: its owner edited it since.
var ErrRevisionStale = &Refusal{Code: "draft_revision_stale", Message: "The draft changed since this revision was based on it."}

// Revise stores message as a new draft that supersedes revision.DraftID, if
// that draft is still waiting and still holds the content of
// revision.Version; ErrRevisionStale when its owner changed it since,
// ErrNoDraft when it cannot be superseded. A revision is a new draft, so a
// card already on screen keeps showing the message it was made for, and
// any go-ahead issued for it no longer matches anything sendable.
func (g *Guard) Revise(ctx context.Context, ownerID, provider string, message Message, revision Revision) (Created, error) {
	if revision.DraftID == "" || revision.Version == "" {
		return Created{}, ErrRevisionStale
	}
	return g.store(ctx, ownerID, provider, message, revision)
}

// Current is one of the owner's drafts as it is stored now, while it is
// still waiting (ErrNoDraft otherwise): what a revision starts from.
func (g *Guard) Current(ctx context.Context, ownerID, draftID string) (Draft, error) {
	draft, err := g.Rows.Draft(ctx, ownerID, draftID)
	if err != nil {
		return Draft{}, err
	}
	if !draft.sendable(g.Now()) {
		return Draft{}, ErrNoDraft
	}
	return draft, nil
}

// Version is the draft's version as a revision names it.
func (d Draft) Version() string { return d.Message.ContentHash() }
