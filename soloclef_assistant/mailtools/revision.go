package mailtools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/maildrafts"
)

// # Revisions keep the user's edits
//
// The user can edit a draft on its card (recipients, subject, text, files)
// and the model is not told. A revision the model wrote from its own
// earlier arguments would put back what the user changed. Two rules stop
// that:
//
//   - A revision names the draft_version it was made from. The result of
//     every draft tells the model its version; when the stored draft no
//     longer has it (the user edited it), nothing is stored and the model
//     is shown the draft as it now stands, with its current version, to
//     make its change to (outdatedRevision). The guard checks the version
//     again in the statement that supersedes the draft (maildrafts.Revise),
//     so an edit landing in between is caught too.
//   - A revision is a change, not a rewrite: every field the model leaves
//     out is the current draft's (revisedMessage). Asked to change the
//     wording, the model sends the body alone, and the recipients and
//     subject the user set stay as they are.

// outdatedRevision is the answer to a revision of a version that is not the
// draft's current one: the draft as it now stands, for the model to revise.
// It is JSON, whose encoding escapes angle brackets, so the text of the
// draft (the user's, but possibly quoting an email) cannot close the block
// it is shown in.
func outdatedRevision(current maildrafts.Draft) error {
	message := current.Message
	addresses := func(list []maildrafts.Address) []string {
		out := make([]string, 0, len(list))
		for _, address := range list {
			if address.Name == "" {
				out = append(out, address.Email)
			} else {
				out = append(out, address.Name+" <"+address.Email+">")
			}
		}
		return out
	}
	files := make([]string, 0, len(message.Attachments))
	for _, attachment := range message.Attachments {
		files = append(files, attachment.Name)
	}
	shown, err := json.Marshal(map[string]any{
		"draft_id": current.ID, "draft_version": current.Version(),
		"to": addresses(message.To), "cc": addresses(message.Cc), "bcc": addresses(message.Bcc),
		"subject": message.Subject, "body": message.Body, "attachments": files,
	})
	if err != nil {
		return errors.New("the draft changed since you last saw it; it cannot be shown just now, so ask the user what to change")
	}
	return errors.New("Nothing was changed: the draft is not as you last saw it (the user may have edited it on its card), or draft_version was missing. " +
		"This is the draft as it now stands, the user's own edits included:\n<current_draft>" + string(shown) + "</current_draft>\n" +
		"Make the change the user asked for to THIS version: call " + DraftTool + " again with replaces_draft_id=\"" + current.ID +
		"\", draft_version=\"" + current.Version() + "\" and only the fields that change. Fields you leave out keep these values.")
}

// revisedMessage is the message a call asks for: for a new draft, its
// arguments; for a revision, the current draft with only the fields the
// call gives replaced. The sender is read from the mailbox each time, so a
// draft is never sent as an identity the mailbox no longer has.
func (t *Tools) revisedMessage(ctx context.Context, userID string, box mailbox, current *maildrafts.Draft, args draftArguments) (maildrafts.Message, error) {
	message := maildrafts.Message{AccountID: box.account.ID}
	if current != nil {
		message = current.Message
		message.AccountID = box.account.ID
	}
	var err error
	for _, header := range []struct {
		name  string
		given *[]string
		into  *[]maildrafts.Address
	}{{"to", args.To, &message.To}, {"cc", args.Cc, &message.Cc}, {"bcc", args.Bcc, &message.Bcc}} {
		if header.given == nil {
			continue
		}
		if *header.into, err = parseAddresses(header.name, *header.given); err != nil {
			return maildrafts.Message{}, err
		}
	}
	if args.Subject != nil {
		message.Subject = strings.TrimSpace(*args.Subject)
	}
	if args.Body != nil {
		message.Body = *args.Body
	}
	identity, err := t.JMAP.Sender(ctx, userID, box.account.ID)
	if err != nil {
		return maildrafts.Message{}, t.failure(ctx, err)
	}
	message.IdentityID = identity.ID
	message.From = maildrafts.Address{Name: identity.Name, Email: identity.Email}
	if args.ReplyTo != "" {
		// A reply named again (or newly) takes that message's headers. The
		// message answered is read for its headers only; none of its text
		// goes back to the model from here.
		original, err := t.JMAP.Read(ctx, userID, box.account.ID, args.ReplyTo)
		if err != nil {
			return maildrafts.Message{}, t.failure(ctx, err)
		}
		message.InReplyTo, message.References, message.ThreadParticipants = nil, nil, nil
		if args.Subject == nil {
			message.Subject = ""
		}
		applyReply(&message, original)
	}
	if args.Files != nil {
		if message.Attachments, err = t.attach(ctx, userID, box, *args.Files); err != nil {
			return maildrafts.Message{}, err
		}
	}
	return message, nil
}
