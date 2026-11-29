package main

import (
	"encoding/json"
	"fmt"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/testpostgres"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/jmapaccounts"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/maildrafts"
)

func init() { registerArea(mailArea) }

// The ids of the mail area's rows. Mailboxes and drafts are keyed by uuid,
// so the area's range is written into the last digits: 7000-7999.
const (
	mailAccount     = "70000000-0000-4000-8000-000000007001"
	mailDraftToSend = "70000000-0000-4000-8000-000000007101"
	mailDraftToDrop = "70000000-0000-4000-8000-000000007102"
	mailDraftToEdit = "70000000-0000-4000-8000-000000007103"
)

// JMAP mailboxes and the assistant's mail drafts, as the build uses them:
// Settings, Mail's JMAP list, test, connect and remove
// (features/settings/api.ts), and the draft card and the Drafts waiting
// page (features/mailDrafts/mailDraftsApi.ts): the list, a go-ahead, the
// send, an edit and a discard. The mail server is not run here, so what must reach
// it fails as the build is told it could not be reached.
var mailArea = contractArea{
	Name:  "mail",
	Order: 57,
	Seed:  mailSeed(),
	Cases: []contractCase{
		{Operation: "GET /api/v1/connectors/jmap/accounts", Path: "/api/v1/connectors/jmap/accounts", Status: 200},
		{Operation: "POST /api/v1/connectors/jmap/accounts/{account_id}/test", Path: "/api/v1/connectors/jmap/accounts/" + mailAccount + "/test", Status: 200},

		// The Drafts waiting page, then one draft's card: Confirm asks for a
		// go-ahead bound to the content shown, Send presents both, with the
		// one unusual point the card lists ticked (whether Ben is a new
		// recipient cannot be checked without the mail server).
		{Operation: "GET /api/v1/mail/drafts", Path: "/api/v1/mail/drafts", Status: 200},
		{Operation: "POST /api/v1/mail/drafts/{draft_id}/confirmation", Path: "/api/v1/mail/drafts/" + mailDraftToSend + "/confirmation", Status: 200,
			Capture: map[string]string{"mail_go_ahead": "confirmation.token", "mail_hash": "confirmation.content_hash", "mail_unusual": "confirmation.unusual.0.code"}},
		{Operation: "POST /api/v1/mail/drafts/{draft_id}/send", Path: "/api/v1/mail/drafts/" + mailDraftToSend + "/send", Status: 502,
			Unavailable: "the JMAP mail server",
			Why:         "the mail server is not run here; the card shows the could-not-send sentence and the draft can be tried again",
			Body:        `{"confirmation":"{{mail_go_ahead}}","content_hash":"{{mail_hash}}","acknowledged":["{{mail_unusual}}"]}`},
		{Operation: "POST /api/v1/mail/drafts/{draft_id}/discard", Path: "/api/v1/mail/drafts/" + mailDraftToDrop + "/discard", Status: 200},

		// The editor (MailDraftEditSheet.tsx, useMailDraft.ts save): opened
		// on the draft's content_hash, saved with every field and the files
		// kept, and answered with the edited draft and a new go-ahead.
		{Operation: "POST /api/v1/mail/drafts/{draft_id}/confirmation", Path: "/api/v1/mail/drafts/" + mailDraftToEdit + "/confirmation", Status: 200,
			Capture: map[string]string{"mail_edit_opened": "draft.content_hash"}},
		{Operation: "POST /api/v1/mail/drafts/{draft_id}/edit", Path: "/api/v1/mail/drafts/" + mailDraftToEdit + "/edit", Status: 200,
			Capture: map[string]string{"mail_edit_saved": "draft.content_hash"},
			Body: `{"content_hash":"{{mail_edit_opened}}","to":[{"name":"Ben","email":"ben@example.test"},{"name":"","email":"cleo@example.test"}],` +
				`"cc":[],"bcc":[],"subject":"Notes from Monday, with Cleo","body":"The notes are in the notebook.","keep_attachments":[]}`},
		// The refusals the sheet handles (draftWords.ts editRefusal): saved
		// over the content it was opened on after that changed (another
		// device saved first): the card shows the newer draft and the
		// sheet keeps the person's text.
		{Operation: "POST /api/v1/mail/drafts/{draft_id}/edit", Path: "/api/v1/mail/drafts/" + mailDraftToEdit + "/edit", Status: 409,
			Why: "draft_edit_conflict: the draft changed after the sheet opened; the app keeps the person's text, shows the newer draft and says so",
			Body: `{"content_hash":"{{mail_edit_opened}}","to":[{"name":"","email":"ben@example.test"}],"cc":[],"bcc":[],` +
				`"subject":"Written over","body":"Mine.","keep_attachments":[]}`},
		// A field the guard will not hold: the sheet stays open with the server's sentence.
		{Operation: "POST /api/v1/mail/drafts/{draft_id}/edit", Path: "/api/v1/mail/drafts/" + mailDraftToEdit + "/edit", Status: 422,
			Why:  "draft_invalid: no recipient in To; the app shows the server's sentence and keeps the text",
			Body: `{"content_hash":"{{mail_edit_saved}}","to":[],"cc":[],"bcc":[],"subject":"No one","body":"Mine.","keep_attachments":[]}`},
		// A draft no longer waiting (discarded above): the sheet closes and the card says what it is.
		{Operation: "POST /api/v1/mail/drafts/{draft_id}/edit", Path: "/api/v1/mail/drafts/" + mailDraftToDrop + "/edit", Status: 410,
			Why: "draft_not_pending: the draft was discarded; the app closes the editor and the card shows it discarded",
			Body: `{"content_hash":"{{mail_edit_saved}}","to":[{"name":"","email":"ben@example.test"}],"cc":[],"bcc":[],` +
				`"subject":"Too late","body":"Mine.","keep_attachments":[]}`},

		// Connecting another mailbox signs in first, and the mail server is
		// not run here: the sign-in's refusal is a 400.
		{Operation: "POST /api/v1/connectors/jmap/accounts", Path: "/api/v1/connectors/jmap/accounts", Status: 400,
			Why:  "the mail server is not run here; the form shows the server's could-not-connect sentence and keeps what was typed",
			Body: `{"label":"Home","server_url":"https://127.0.0.1:9","username":"ada@example.test","app_password":"not-a-real-app-password"}`},
		// Removed last: its drafts go with it.
		{Operation: "DELETE /api/v1/connectors/jmap/accounts/{account_id}", Path: "/api/v1/connectors/jmap/accounts/" + mailAccount, Status: 204},
	},
}

// mailSeed is one JMAP mailbox, its app password sealed under the contract
// deployment's secret as the server seals it, and three drafts waiting on it,
// each stored as the guard stores one: the canonical message and its hash.
func mailSeed() string {
	seal, err := jmapaccounts.NewSeal(contractSealKey)
	if err != nil {
		panic(err)
	}
	credentials, err := seal.Close(testpostgres.Alice, jmapaccounts.Secrets{Password: "not-a-real-app-password"})
	if err != nil {
		panic(err)
	}
	draft := func(subject string) (string, string) {
		message := maildrafts.Message{
			AccountID: mailAccount, IdentityID: "identity-7001",
			From: maildrafts.Address{Name: "Ada", Email: "ada@example.test"},
			To:   []maildrafts.Address{{Email: "ben@example.test"}}, Cc: []maildrafts.Address{}, Bcc: []maildrafts.Address{},
			Subject: subject, Body: "The notes from Monday are attached to the notebook.",
			InReplyTo: []string{}, References: []string{}, ThreadParticipants: []string{}, Attachments: []maildrafts.Attachment{},
		}
		raw, err := json.Marshal(message)
		if err != nil {
			panic(err)
		}
		return string(raw), message.ContentHash()
	}
	toSend, toSendHash := draft("Notes from Monday")
	toDrop, toDropHash := draft("Never mind")
	toEdit, toEditHash := draft("Notes from Monday, to edit")
	expires := time.Now().UTC().Add(12 * time.Hour).Format(time.RFC3339)
	return fmt.Sprintf(`
INSERT INTO jmap_mail_accounts (id, user_id, label, server_url, username, credentials, can_send) VALUES
 ('%[2]s', '%[1]s', 'Work', 'http://127.0.0.1:9', 'ada@example.test', '%[3]s', true);
INSERT INTO mail_drafts (id, user_id, provider, jmap_account_id, message, content_hash, expires_at) VALUES
 ('%[4]s', '%[1]s', 'jmap', '%[2]s', '%[5]s', '%[6]s', '%[9]s'),
 ('%[7]s', '%[1]s', 'jmap', '%[2]s', '%[8]s', '%[10]s', '%[9]s'),
 ('%[11]s', '%[1]s', 'jmap', '%[2]s', '%[12]s', '%[13]s', '%[9]s');`,
		testpostgres.Alice, mailAccount, credentials,
		mailDraftToSend, toSend, toSendHash, mailDraftToDrop, toDrop, expires, toDropHash,
		mailDraftToEdit, toEdit, toEditHash)
}
