package maildrafts

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

// # Editing a draft
//
// The owner may change a waiting draft before sending it: its recipients,
// its subject and its text, and which of its files it still carries. The
// sender, the mailbox, the reply headers and the files themselves are not
// editable: a file can be taken off a draft, never put on one, so every
// file a draft carries is still one the assistant attached and the card
// listed, read through the same checked stream when it is sent.
//
// An edit replaces the stored message in place, under the same id, so the
// card in the chat and the line on the Drafts page keep pointing at it.
// It is the same guard afterwards: the content hash changes, so every
// go-ahead issued for the old content refuses (admit), and the edit also
// deletes the draft's unspent go-aheads outright. The card then asks for a
// new one (Confirm), which works out the unusual points again for the
// edited message: new recipients, many recipients, large files and the
// pace of sends are judged on what will actually go out.
//
// A draft lives only here until it is sent: no copy is written to the
// mailbox's Drafts folder before the person presses Send (the JMAP send
// creates and submits the message in one request), so there is no mailbox
// copy to keep in step. What can change underneath an editor is this row:
// the chat revising the draft, another tab editing, sending or discarding
// it, or the day running out. Every edit names the content it was made
// from (BaseHash), and an edit of content that is no longer the stored
// content is refused (ErrEditConflict), never laid over it.

// Edit is the owner's change to a draft: the whole of each editable field
// as it should now be.
type Edit struct {
	// BaseHash is the ContentHash of the draft the editor was opened on.
	BaseHash string
	To       []Address
	Cc       []Address
	Bcc      []Address
	Subject  string
	Body     string
	// KeepAttachments is the positions, in the draft the editor was opened
	// on, of the files the message still carries, in the order to send
	// them. Positions are safe to name the files by because BaseHash pins
	// exactly that list.
	KeepAttachments []int
}

// The refusals of an edit.
var (
	// ErrEditConflict is an edit of content that is no longer the stored
	// content: the draft changed after the editor was opened.
	ErrEditConflict = &Refusal{Code: "draft_edit_conflict", Message: "The draft changed while you were editing it, so your changes were not saved. Check it and edit again."}
	// ErrDraftReplaced is an edit of a draft the chat has since replaced
	// with a newer one.
	ErrDraftReplaced = &Refusal{Code: "draft_replaced", Message: "The chat replaced this draft with a newer one, so your changes were not saved."}
)

// InvalidEditCode is the code of an edit whose content the guard will not
// hold (no recipient, a bad address, an empty text); its message says
// which.
const InvalidEditCode = "draft_invalid"

// mostRecipients bounds an edited draft's recipients. It is far past
// UnusualRecipients, where the person is asked twice; it only keeps one
// request from carrying a mailing list's worth of addresses.
const mostRecipients = 500

// Edit replaces a waiting draft's content with the owner's edit and
// returns the card's view of the edited draft with a fresh go-ahead, its
// unusual points worked out for the edited message. Nothing is sent.
func (g *Guard) Edit(ctx context.Context, ownerID, draftID string, edit Edit) (View, error) {
	if err := g.Rows.Replace(ctx, ownerID, draftID, edit, g.Now()); err != nil {
		return View{}, err
	}
	return g.Confirm(ctx, ownerID, draftID)
}

// editable reports why draft cannot be edited at now, nil when it can.
func editable(draft Draft, baseHash string, now time.Time) error {
	if draft.Status == StatusSuperseded {
		return ErrDraftReplaced
	}
	if !draft.sendable(now) {
		return ErrDraftNotPending
	}
	if !equalHash(draft.Message.ContentHash(), baseHash) {
		return ErrEditConflict
	}
	return nil
}

// edited is message with edit applied, checked as a draft the model made
// is checked (validate) and in words for the person. It is a function of
// its arguments so the tests can put every case to it; the store calls it
// with the draft row locked.
func (m Message) edited(edit Edit) (Message, error) {
	out := m
	var err error
	if out.To, err = editedAddresses("To", edit.To); err != nil {
		return Message{}, err
	}
	if out.Cc, err = editedAddresses("Cc", edit.Cc); err != nil {
		return Message{}, err
	}
	if out.Bcc, err = editedAddresses("Bcc", edit.Bcc); err != nil {
		return Message{}, err
	}
	if len(out.Recipients()) > mostRecipients {
		return Message{}, invalidEdit(fmt.Sprintf("A draft can have at most %d recipients.", mostRecipients))
	}
	out.Subject = strings.TrimSpace(edit.Subject)
	out.Body = edit.Body
	kept := make([]Attachment, 0, len(edit.KeepAttachments))
	seen := map[int]bool{}
	for _, index := range edit.KeepAttachments {
		if index < 0 || index >= len(m.Attachments) || seen[index] {
			return Message{}, invalidEdit("The files to keep are not ones this draft carries.")
		}
		seen[index] = true
		kept = append(kept, m.Attachments[index])
	}
	out.Attachments = kept
	out = out.canonical()
	if err := out.validate(); err != nil {
		return Message{}, invalidEdit(personWords(err))
	}
	return out, nil
}

// editedAddresses checks each address the person typed: an address alone,
// with no display name or comment folded into it, and a name a header can
// carry.
func editedAddresses(field string, addresses []Address) ([]Address, error) {
	out := make([]Address, 0, len(addresses))
	for _, address := range addresses {
		address.Name = strings.TrimSpace(address.Name)
		address.Email = strings.TrimSpace(address.Email)
		parsed, err := mail.ParseAddress(address.Email)
		if err != nil || parsed.Name != "" || !strings.EqualFold(parsed.Address, address.Email) {
			return nil, invalidEdit(fmt.Sprintf("%s: %q is not an email address.", field, address.Email))
		}
		if err := address.check(); err != nil {
			return nil, invalidEdit(fmt.Sprintf("%s: %s.", field, err))
		}
		out = append(out, address)
	}
	return out, nil
}

func invalidEdit(message string) *Refusal {
	return &Refusal{Code: InvalidEditCode, Message: message}
}

// personWords is a validation error as the person reads it: validate
// words its errors for the model ("maildrafts: the draft is not valid:
// it has no subject"), and the person needs only the reason.
func personWords(err error) string {
	text := err.Error()
	if errors.Is(err, errDraftInvalid) {
		text = strings.TrimPrefix(text, errDraftInvalid.Error()+": ")
	}
	if text == "" {
		return "The draft cannot be saved as it is."
	}
	return "The draft cannot be saved: " + text + "."
}
