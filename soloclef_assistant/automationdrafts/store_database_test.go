package automationdrafts

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The opt-in test below puts the store to a real Postgres at the schema
// soloclef_schema's `migrate up` makes: whose a draft is, and replacing one
// only while it waits, are properties of the statements. It is skipped
// unless the variable names a throwaway database; it empties it.
//
//	SOLOCLEF_API_TEST_AUTOMATIONDRAFTS_DATABASE=postgres://… go test ./automationdrafts/ -run RealDatabase -count=1 -v
const databaseVariable = "SOLOCLEF_API_TEST_AUTOMATIONDRAFTS_DATABASE"

const (
	ada = "aaaaaaaa-0000-4000-8000-000000000001"
	ben = "bbbbbbbb-0000-4000-8000-000000000002"
)

func TestDraftsOverARealDatabase(t *testing.T) {
	address := os.Getenv(databaseVariable)
	if address == "" {
		t.Skipf("%s is not set; this test needs a throwaway Postgres", databaseVariable)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `
TRUNCATE "user" CASCADE;
INSERT INTO "user" (id, email) VALUES ('`+ada+`', 'ada@example.test'), ('`+ben+`', 'ben@example.test');
INSERT INTO notebooks (id, user_id, title, updated_at) VALUES
  (1, '`+ada+`', 'Older', now() - interval '1 day'), (2, '`+ada+`', 'Newer', now()), (3, '`+ben+`', 'Ben''s', now());
INSERT INTO folders (id, user_id, name, "position") VALUES (5, '`+ada+`', 'Papers', 'a0'), (6, '`+ben+`', 'Ben''s papers', 'a0');
`); err != nil {
		t.Fatal(err)
	}
	store := Store{Pool: pool}
	status := func(id string) (state string, replacedBy *string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT status, replaced_by FROM automation_drafts WHERE id = $1`, id).Scan(&state, &replacedBy); err != nil {
			t.Fatal(err)
		}
		return state, replacedBy
	}

	made, err := store.Save(ctx, ada, []byte(`{"name":"First"}`), Revision{})
	if err != nil {
		t.Fatal(err)
	}
	first := made.ID
	if state, _ := status(first); state != "pending" {
		t.Fatalf("a new draft is %s", state)
	}
	request, version, err := store.Current(ctx, ada, first)
	if err != nil || version != made.Version || len(version) != 64 || string(request) != `{"name": "First"}` {
		t.Fatalf("current = %s %q, %v (made %q)", request, version, err, made.Version)
	}
	// The person edits it on the card (the API's route writes the row):
	// a revision of the version before the edit is refused and stores nothing.
	if _, err := pool.Exec(ctx, `UPDATE automation_drafts SET request = '{"name":"First, edited"}' WHERE id = $1`, first); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(ctx, ada, []byte(`{"name":"Stale"}`), Revision{DraftID: first, Version: made.Version}); !errors.Is(err, ErrRevisionStale) {
		t.Fatalf("a revision of the version before the edit: %v", err)
	}
	if state, _ := status(first); state != "pending" {
		t.Fatalf("a stale revision changed the draft: %s", state)
	}
	_, edited, err := store.Current(ctx, ada, first)
	if err != nil || edited == made.Version {
		t.Fatalf("the edit did not change the version: %q, %v", edited, err)
	}
	// A newer draft made from the current version replaces it, in one transaction.
	next, err := store.Save(ctx, ada, []byte(`{"name":"Second"}`), Revision{DraftID: first, Version: edited})
	if err != nil {
		t.Fatal(err)
	}
	second := next.ID
	if state, by := status(first); state != "superseded" || by == nil || *by != second {
		t.Fatalf("the replaced draft: %s, %v", state, by)
	}
	if _, _, err := store.Current(ctx, ada, first); !errors.Is(err, ErrNotWaiting) {
		t.Fatalf("a replaced draft is current: %v", err)
	}
	// Replacing one that no longer waits, or another account's, saves
	// nothing at all.
	var before int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM automation_drafts`).Scan(&before)
	// (A refused stale revision above stored nothing either: two drafts.)
	if before != 2 {
		t.Fatalf("%d drafts, want 2", before)
	}
	for name, c := range map[string]struct{ owner, replaces string }{
		"a replaced draft":   {ada, first},
		"another's draft":    {ben, second},
		"a draft never made": {ada, "99999999-9999-4999-8999-999999999999"},
	} {
		if _, err := store.Save(ctx, c.owner, []byte(`{"name":"Third"}`), Revision{DraftID: c.replaces, Version: next.Version}); !errors.Is(err, ErrNotWaiting) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var after int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM automation_drafts`).Scan(&after)
	if after != before {
		t.Errorf("refused replacements left %d rows", after-before)
	}
	if state, _ := status(second); state != "pending" {
		t.Errorf("Ben's attempt changed Ada's draft: %s", state)
	}

	// The choices are the caller's alone, notebooks newest first.
	notebooks, err := store.Notebooks(ctx, ada)
	if err != nil || len(notebooks) != 2 || notebooks[0].Title != "Newer" || notebooks[1].Title != "Older" {
		t.Errorf("notebooks = %v, %v", notebooks, err)
	}
	folders, err := store.Folders(ctx, ada)
	if err != nil || len(folders) != 1 || folders[0] != (Choice{ID: 5, Title: "Papers"}) {
		t.Errorf("folders = %v, %v", folders, err)
	}
}
