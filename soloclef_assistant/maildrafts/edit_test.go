package maildrafts

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// withFiles is the sample message carrying two files, for the cases that
// take one off.
func withFiles() Message {
	message := sample()
	file := func(name string) Attachment {
		return Attachment{Name: name, Type: "application/pdf", Size: 10, SHA256: strings.Repeat("a", 64), Origin: "Document: " + name,
			Source: AttachmentSource{Kind: SourceDocument, FileID: 7}}
	}
	message.Attachments = []Attachment{file("one.pdf"), file("two.pdf")}
	return message.canonical()
}

// keeping is an edit that leaves message as it is.
func keeping(message Message) Edit {
	keep := make([]int, len(message.Attachments))
	for index := range keep {
		keep[index] = index
	}
	return Edit{BaseHash: message.ContentHash(), To: message.To, Cc: message.Cc, Bcc: message.Bcc,
		Subject: message.Subject, Body: message.Body, KeepAttachments: keep}
}

func TestAnEditChangesOnlyTheEditableFields(t *testing.T) {
	original := withFiles()
	original.InReplyTo = []string{"<m1@example.test>"}
	original.ThreadParticipants = []string{"ben@example.test"}

	unchanged, err := original.edited(keeping(original))
	if err != nil || unchanged.ContentHash() != original.ContentHash() {
		t.Fatalf("an edit that changes nothing changed the content: %v", err)
	}

	edit := keeping(original)
	edit.To = []Address{{Name: " Cleo ", Email: " cleo@example.test "}}
	edit.Cc = []Address{{Email: "ben@example.test"}}
	edit.Subject = "  Lunch on Friday  "
	edit.Body = "Friday instead?"
	edit.KeepAttachments = []int{1}
	got, err := original.edited(edit)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.To) != 1 || got.To[0] != (Address{Name: "Cleo", Email: "cleo@example.test"}) || len(got.Cc) != 1 ||
		got.Subject != "Lunch on Friday" || got.Body != "Friday instead?" {
		t.Fatalf("the edit was not applied: %+v", got)
	}
	if len(got.Attachments) != 1 || got.Attachments[0].Name != "two.pdf" {
		t.Fatalf("kept files = %+v", got.Attachments)
	}
	// What the person cannot edit stays as the draft was made.
	if got.From != original.From || got.IdentityID != original.IdentityID || got.AccountID != original.AccountID ||
		got.InReplyTo[0] != "<m1@example.test>" || got.ThreadParticipants[0] != "ben@example.test" {
		t.Fatalf("an uneditable field changed: %+v", got)
	}
	// A recipient added outside the conversation is still flagged.
	if outside := got.OutsideThread(); len(outside) != 1 || outside[0] != "cleo@example.test" {
		t.Fatalf("outside the thread = %v", outside)
	}
}

func TestAnEditTheGuardWillNotHoldIsRefusedInWords(t *testing.T) {
	cases := map[string]struct {
		change func(*Edit)
		says   string
	}{
		"no recipient":         {func(e *Edit) { e.To = nil }, "no recipient in To"},
		"no subject":           {func(e *Edit) { e.Subject = "  " }, "no subject"},
		"no text":              {func(e *Edit) { e.Body = "\n" }, "no text"},
		"a two-line subject":   {func(e *Edit) { e.Subject = "Hi\r\nBcc: x@example.test" }, "one line"},
		"not an address":       {func(e *Edit) { e.To = []Address{{Email: "ben at example"}} }, "not an email address"},
		"a name in the field":  {func(e *Edit) { e.Cc = []Address{{Email: "Ben <ben2@example.test>"}} }, "not an email address"},
		"two in one field":     {func(e *Edit) { e.Cc = []Address{{Email: "a@example.test, b@example.test"}} }, "not an email address"},
		"a header in the name": {func(e *Edit) { e.To = []Address{{Name: "Ben\nBcc: x", Email: "ben@example.test"}} }, "name"},
		"twice":                {func(e *Edit) { e.Bcc = []Address{{Email: "BEN@example.test"}} }, "named twice"},
		"a file it never had":  {func(e *Edit) { e.KeepAttachments = []int{2} }, "files to keep"},
		"a file twice":         {func(e *Edit) { e.KeepAttachments = []int{0, 0} }, "files to keep"},
		"a negative position":  {func(e *Edit) { e.KeepAttachments = []int{-1} }, "files to keep"},
		"too many": {func(e *Edit) {
			e.Bcc = make([]Address, mostRecipients)
			for index := range e.Bcc {
				e.Bcc[index] = Address{Email: fmt.Sprintf("r%d@example.test", index)}
			}
		}, "at most"},
	}
	for name, c := range cases {
		edit := keeping(withFiles())
		c.change(&edit)
		_, err := withFiles().edited(edit)
		var refusal *Refusal
		if !errors.As(err, &refusal) || refusal.Code != InvalidEditCode || !strings.Contains(refusal.Message, c.says) ||
			strings.Contains(refusal.Message, "maildrafts:") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOnlyAWaitingUnchangedDraftCanBeEdited(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	message := sample()
	waiting := Draft{Message: message, Status: StatusPending, ExpiresAt: now.Add(time.Hour)}
	if err := editable(waiting, message.ContentHash(), now); err != nil {
		t.Fatalf("a waiting draft could not be edited: %v", err)
	}
	failed := waiting
	failed.Status = StatusFailed
	if err := editable(failed, message.ContentHash(), now); err != nil {
		t.Fatalf("a draft whose send failed could not be edited: %v", err)
	}
	cases := map[string]struct {
		draft Draft
		base  string
		want  error
	}{
		"changed meanwhile": {waiting, "sha256:another", ErrEditConflict},
		"replaced":          {Draft{Message: message, Status: StatusSuperseded, ExpiresAt: now.Add(time.Hour)}, message.ContentHash(), ErrDraftReplaced},
		"sent":              {Draft{Message: message, Status: StatusSent, ExpiresAt: now.Add(time.Hour)}, message.ContentHash(), ErrDraftNotPending},
		"being sent":        {Draft{Message: message, Status: StatusSending, ExpiresAt: now.Add(time.Hour)}, message.ContentHash(), ErrDraftNotPending},
		"discarded":         {Draft{Message: message, Status: StatusDiscarded, ExpiresAt: now.Add(time.Hour)}, message.ContentHash(), ErrDraftNotPending},
		"run out":           {Draft{Message: message, Status: StatusPending, ExpiresAt: now}, message.ContentHash(), ErrDraftNotPending},
	}
	for name, c := range cases {
		if err := editable(c.draft, c.base, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}
