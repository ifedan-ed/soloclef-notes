package automationdrafts

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// maxChoices bounds the notebooks and folders read to resolve a name. An
// account with more still has the newest notebooks and the first folders by
// name to choose from, and the model is told the list was cut.
const maxChoices = 300

// Choice is a notebook or a folder a draft may name, by id and title.
type Choice struct {
	ID    int64
	Title string
}

// ErrNotWaiting is a replaces_draft_id that names no draft of the caller's
// that is still waiting.
var ErrNotWaiting = errors.New("automationdrafts: the draft to replace is not waiting")

// ErrRevisionStale is a revision of a version of the draft that is no
// longer the stored one: the person edited it on its card since (revise.go).
var ErrRevisionStale = errors.New("automationdrafts: the draft changed since the revision was based on it")

// Revision names the draft a new one replaces and the version of it the new
// one was made from. The zero Revision is a new draft.
type Revision struct {
	DraftID string
	Version string
}

// Saved is a draft just kept: its id and its version.
type Saved struct {
	ID      string
	Version string
}

// Store keeps drafts in automation_drafts and reads what a draft may name.
type Store struct {
	Pool *pgxpool.Pool
}

// Save stores a checked request as a draft waiting on its card, and returns
// its id and version. With a revision, the older draft is set aside in the
// same transaction, so the older card says "replaced" exactly when the
// newer one exists, and only if it still holds the version the revision was
// made from: ErrRevisionStale when the person edited it since, ErrNotWaiting
// when it is not the caller's waiting draft. Either saves nothing.
func (s Store) Save(ctx context.Context, userID string, request []byte, revision Revision) (Saved, error) {
	var saved Saved
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := New(tx)
		row, err := q.InsertDraft(ctx, InsertDraftParams{UserID: userID, Request: request})
		if err != nil {
			return err
		}
		saved = Saved{ID: row.ID, Version: row.Version}
		if revision.DraftID == "" {
			return nil
		}
		changed, err := q.SupersedeDraft(ctx, SupersedeDraftParams{ReplacedBy: &row.ID, ID: revision.DraftID, UserID: userID, Version: revision.Version})
		if err != nil || changed == 1 {
			return err
		}
		waits, err := q.DraftWaits(ctx, DraftWaitsParams{ID: revision.DraftID, UserID: userID})
		if err != nil {
			return err
		}
		if waits {
			return ErrRevisionStale
		}
		return ErrNotWaiting
	})
	return saved, err
}

// Current is a draft of the caller's that still waits, as stored (the
// person's edits on its card included), and its version; ErrNotWaiting when
// there is none.
func (s Store) Current(ctx context.Context, userID, draftID string) ([]byte, string, error) {
	row, err := New(s.Pool).WaitingDraft(ctx, WaitingDraftParams{ID: draftID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotWaiting
	}
	return row.Request, row.Version, err
}

// Notebooks are the caller's notebooks, newest first.
func (s Store) Notebooks(ctx context.Context, userID string) ([]Choice, error) {
	rows, err := New(s.Pool).NotebookChoices(ctx, NotebookChoicesParams{UserID: userID, MaxRows: maxChoices})
	if err != nil {
		return nil, err
	}
	out := make([]Choice, len(rows))
	for i, row := range rows {
		out[i] = Choice{ID: row.ID, Title: row.Title}
	}
	return out, nil
}

// Folders are the caller's folders, by name.
func (s Store) Folders(ctx context.Context, userID string) ([]Choice, error) {
	rows, err := New(s.Pool).FolderChoices(ctx, FolderChoicesParams{UserID: userID, MaxRows: maxChoices})
	if err != nil {
		return nil, err
	}
	out := make([]Choice, len(rows))
	for i, row := range rows {
		out[i] = Choice{ID: row.ID, Title: row.Name}
	}
	return out, nil
}
