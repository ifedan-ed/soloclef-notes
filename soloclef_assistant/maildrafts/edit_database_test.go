package maildrafts

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
)

// The owner's edit over a real Postgres: the edited message is what is
// stored, what the next go-ahead is for, what its unusual points are
// worked out on, and what is sent; an edit of content that changed
// meanwhile is refused and stores nothing.
func TestEditingADraftOverARealDatabase(t *testing.T) {
	f := openGuard(t)
	guard, sender, ctx := f.guard, f.sender, context.Background()

	original := draftFor(accountA)
	big := withFiles().Attachments
	big[1].Size = UnusualAttachmentBytes + 1
	original.Attachments = big
	created, err := guard.Create(ctx, ownerA, ProviderJMAP, original)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := guard.Confirm(ctx, ownerA, created.ID)
	if err != nil || shown.Confirmation == nil || shown.Draft.ContentHash != shown.Confirmation.ContentHash {
		t.Fatalf("confirm = %+v, %v", shown, err)
	}
	if !slices.Contains(codes(shown.Confirmation.Unusual), UnusualLargeAttachments) {
		t.Fatalf("the large file was not an unusual point: %+v", shown.Confirmation.Unusual)
	}

	// Ada sends it to Cleo, whom her mailbox never wrote to, without the
	// large file.
	f.history.mu.Lock()
	f.history.never["cleo@example.test"] = true
	f.history.mu.Unlock()
	edit := keeping(original.canonical())
	edit.BaseHash = shown.Draft.ContentHash
	edit.To = []Address{{Name: "Cleo", Email: "cleo@example.test"}}
	edit.Body = "Friday instead?"
	edit.KeepAttachments = []int{0}

	t.Run("another account cannot edit it", func(t *testing.T) {
		if _, err := guard.Edit(ctx, ownerB, created.ID, edit); !errors.Is(err, ErrNoDraft) {
			t.Fatalf("Ben edited Ada's draft: %v", err)
		}
	})

	edited, err := guard.Edit(ctx, ownerA, created.ID, edit)
	if err != nil {
		t.Fatal(err)
	}
	if edited.Draft.ID != created.ID || edited.Draft.Body != "Friday instead?" || len(edited.Draft.To) != 1 ||
		edited.Draft.To[0].Email != "cleo@example.test" || len(edited.Draft.Attachments) != 1 || edited.Confirmation == nil {
		t.Fatalf("the edited view = %+v", edited)
	}
	points := codes(edited.Confirmation.Unusual)
	if !slices.Equal(points, []string{UnusualNewRecipients}) {
		t.Fatalf("the unusual points were not worked out for the edited message: %v", points)
	}

	t.Run("a go-ahead for the old content is void", func(t *testing.T) {
		_, err := guard.Send(ctx, ownerA, created.ID, shown.Confirmation.Token, shown.Confirmation.ContentHash,
			[]string{UnusualLargeAttachments})
		if err == nil || len(sender.sent) != 0 {
			t.Fatalf("the old go-ahead sent the edited draft: %v", err)
		}
	})

	t.Run("an edit made from the old content is refused", func(t *testing.T) {
		stale := edit
		stale.BaseHash = shown.Draft.ContentHash
		stale.Body = "Saturday?"
		if _, err := guard.Edit(ctx, ownerA, created.ID, stale); !errors.Is(err, ErrEditConflict) {
			t.Fatalf("a stale edit: %v", err)
		}
		stored, err := guard.Confirm(ctx, ownerA, created.ID)
		if err != nil || stored.Draft.Body != "Friday instead?" {
			t.Fatalf("a stale edit was laid over the draft: %+v, %v", stored.Draft, err)
		}
	})

	t.Run("two editors at once: one is saved, the other told", func(t *testing.T) {
		current, err := guard.Confirm(ctx, ownerA, created.ID)
		if err != nil {
			t.Fatal(err)
		}
		results := make([]error, 2)
		var wait sync.WaitGroup
		for index, body := range []string{"Friday at one?", "Friday at two?"} {
			wait.Add(1)
			go func() {
				defer wait.Done()
				change := edit
				change.BaseHash = current.Draft.ContentHash
				change.Body = body
				_, results[index] = guard.Edit(ctx, ownerA, created.ID, change)
			}()
		}
		wait.Wait()
		saved := 0
		for _, err := range results {
			switch {
			case err == nil:
				saved++
			case !errors.Is(err, ErrEditConflict):
				t.Errorf("the second editor: %v", err)
			}
		}
		if saved != 1 {
			t.Fatalf("%d edits were saved", saved)
		}
	})

	t.Run("what is sent is the edited message", func(t *testing.T) {
		current, err := guard.Confirm(ctx, ownerA, created.ID)
		if err != nil {
			t.Fatal(err)
		}
		_, err = guard.Send(ctx, ownerA, created.ID, current.Confirmation.Token, current.Confirmation.ContentHash, []string{UnusualNewRecipients})
		if err != nil {
			t.Fatalf("the edited draft was not sent: %v", err)
		}
		if len(sender.sent) != 1 {
			t.Fatalf("%d messages reached the server", len(sender.sent))
		}
		sent := sender.sent[0].Message
		if sent.ContentHash() != current.Confirmation.ContentHash || sent.To[0].Email != "cleo@example.test" || len(sent.Attachments) != 1 ||
			sent.Attachments[0].Name != "one.pdf" || (sent.Body != "Friday at one?" && sent.Body != "Friday at two?") {
			t.Fatalf("what was sent is not the edited message: %+v", sent)
		}
		// A sent draft is a record: it cannot be edited.
		again := edit
		again.BaseHash = current.Draft.ContentHash
		if _, err := guard.Edit(ctx, ownerA, created.ID, again); !errors.Is(err, ErrDraftNotPending) {
			t.Fatalf("a sent draft was edited: %v", err)
		}
	})

	t.Run("a draft the chat replaced cannot be edited", func(t *testing.T) {
		first, err := guard.Create(ctx, ownerA, ProviderJMAP, draftFor(accountA))
		if err != nil {
			t.Fatal(err)
		}
		opened, err := guard.Confirm(ctx, ownerA, first.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := guard.Revise(ctx, ownerA, ProviderJMAP, draftFor(accountA), Revision{DraftID: first.ID, Version: opened.Draft.ContentHash}); err != nil {
			t.Fatal(err)
		}
		change := keeping(draftFor(accountA).canonical())
		change.BaseHash = opened.Draft.ContentHash
		change.Body = "Mine instead."
		if _, err := guard.Edit(ctx, ownerA, first.ID, change); !errors.Is(err, ErrDraftReplaced) {
			t.Fatalf("an edit of a replaced draft: %v", err)
		}
	})

	t.Run("an edit the guard will not hold stores nothing", func(t *testing.T) {
		fresh, err := guard.Create(ctx, ownerA, ProviderJMAP, draftFor(accountA))
		if err != nil {
			t.Fatal(err)
		}
		opened, err := guard.Confirm(ctx, ownerA, fresh.ID)
		if err != nil {
			t.Fatal(err)
		}
		change := keeping(draftFor(accountA).canonical())
		change.BaseHash = opened.Draft.ContentHash
		change.To = nil
		var refusal *Refusal
		if _, err := guard.Edit(ctx, ownerA, fresh.ID, change); !errors.As(err, &refusal) || refusal.Code != InvalidEditCode {
			t.Fatalf("an edit with no recipient: %v", err)
		}
		// The go-ahead issued before the refused edit still sends the
		// draft as it was shown.
		if _, err := guard.Send(ctx, ownerA, fresh.ID, opened.Confirmation.Token, opened.Confirmation.ContentHash, nil); err != nil {
			t.Fatalf("a refused edit touched the draft: %v", err)
		}
	})

	t.Run("a revision of the version before the person's edit is refused", func(t *testing.T) {
		made, err := guard.Create(ctx, ownerA, ProviderJMAP, draftFor(accountA))
		if err != nil {
			t.Fatal(err)
		}
		before, err := guard.Current(ctx, ownerA, made.ID)
		if err != nil {
			t.Fatal(err)
		}
		change := keeping(draftFor(accountA).canonical())
		change.BaseHash = before.Version()
		change.To = []Address{{Email: "cleo@example.test"}}
		change.Subject = "Lunch on Friday"
		if _, err := guard.Edit(ctx, ownerA, made.ID, change); err != nil {
			t.Fatal(err)
		}
		// The chat revises the draft as it made it: refused, nothing stored,
		// and the person's edit is still the draft.
		revised := draftFor(accountA)
		revised.Body = "Make it one o'clock."
		if _, err := guard.Revise(ctx, ownerA, ProviderJMAP, revised, Revision{DraftID: made.ID, Version: before.Version()}); !errors.Is(err, ErrRevisionStale) {
			t.Fatalf("a revision of the old version: %v", err)
		}
		if _, err := guard.Revise(ctx, ownerA, ProviderJMAP, revised, Revision{DraftID: made.ID}); !errors.Is(err, ErrRevisionStale) {
			t.Fatalf("a revision naming no version: %v", err)
		}
		now, err := guard.Current(ctx, ownerA, made.ID)
		if err != nil || now.Message.To[0].Email != "cleo@example.test" || now.Message.Subject != "Lunch on Friday" {
			t.Fatalf("the edit did not survive: %+v, %v", now.Message, err)
		}
		// Made from the version as it stands, it supersedes it.
		revised = now.Message
		revised.Body = "Make it one o'clock."
		next, err := guard.Revise(ctx, ownerA, ProviderJMAP, revised, Revision{DraftID: made.ID, Version: now.Version()})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := guard.Current(ctx, ownerA, made.ID); !errors.Is(err, ErrNoDraft) {
			t.Fatalf("the replaced draft is still current: %v", err)
		}
		latest, err := guard.Current(ctx, ownerA, next.ID)
		if err != nil || latest.Message.To[0].Email != "cleo@example.test" || latest.Message.Body != "Make it one o'clock." {
			t.Fatalf("the revision = %+v, %v", latest.Message, err)
		}
	})
}
