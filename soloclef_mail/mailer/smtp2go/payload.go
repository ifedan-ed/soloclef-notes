// Package smtp2go sends through smtp2go's HTTP API
// (MAIL_TRANSPORT=smtp2go_api): one HTTPS request per message over a
// kept-alive client, with no SMTP conversation, STARTTLS or login per send.
//
// What the provider does and this does not: smtp2go builds the MIME itself
// from these fields, so the subject and the sender's display name go up as
// plain UTF-8 JSON and the RFC 2047 encoding of them is smtp2go's job:
// pre-encoding a header here would reach the recipient as the literal text
// "=?utf-8?q?...?=" when the provider encoded it again.
package smtp2go

import (
	"encoding/base64"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_mail/jsontext"
	"git.danvics.com/danvics/soloclef/soloclef_mail/mailer"
)

// Path is the one endpoint this transport calls, under BaseURL.
const Path = "/email/send"

// BaseURL is smtp2go's v3 API.
const BaseURL = "https://api.smtp2go.com/v3"

// requestBody is the request's JSON: compact separators, raw UTF-8, and the
// fields in one fixed order, so a request is the same bytes every time and
// matches the recorded fixtures.
//
// The optional fields are written only when they are set: an html_body of ""
// is no html_body at all, and sending the key with an empty value is a
// different request.
func requestBody(m mailer.Message, sender string) string {
	var b strings.Builder
	b.WriteString(`{"sender":`)
	jsontext.WriteUTF8(&b, sender)
	b.WriteString(`,"to":[`)
	jsontext.WriteUTF8(&b, m.To)
	b.WriteString(`],"subject":`)
	jsontext.WriteUTF8(&b, m.Subject)
	b.WriteString(`,"text_body":`)
	jsontext.WriteUTF8(&b, m.TextBody)
	if m.HTMLBody != "" {
		b.WriteString(`,"html_body":`)
		jsontext.WriteUTF8(&b, m.HTMLBody)
	}
	if m.ReplyTo != "" {
		// Reply-To is a custom header rather than a field: the API has no
		// reply_to of its own.
		b.WriteString(`,"custom_headers":[{"header":"Reply-To","value":`)
		jsontext.WriteUTF8(&b, m.ReplyTo)
		b.WriteString(`}]`)
	}
	if len(m.Attachments) > 0 {
		b.WriteString(`,"attachments":[`)
		for i, a := range m.Attachments {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(`{"filename":`)
			jsontext.WriteUTF8(&b, a.Filename)
			b.WriteString(`,"fileblob":`)
			jsontext.WriteUTF8(&b, base64.StdEncoding.EncodeToString(a.Content))
			b.WriteString(`,"mimetype":`)
			jsontext.WriteUTF8(&b, a.ContentType)
			b.WriteByte('}')
		}
		b.WriteByte(']')
	}
	b.WriteByte('}')
	return b.String()
}
