package jmapconnect

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/humawriter"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/principal"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/jmapaccounts"
)

// Mailboxes is what the routes do with an account's JMAP mailboxes
// (*jmapaccounts.Mail in a deployment, a stand-in in the tests).
type Mailboxes interface {
	Accounts(ctx context.Context, ownerID string) ([]jmapaccounts.Account, error)
	Test(ctx context.Context, ownerID, accountID string) (jmapaccounts.Probe, error)
	ConnectAppPassword(ctx context.Context, ownerID, label, serverURL, username, password string) (jmapaccounts.Account, error)
	Disconnect(ctx context.Context, ownerID, accountID string) error
}

// Routes serves the four routes. Every field is required.
type Routes struct {
	Mailboxes Mailboxes
	Errors    errorenvelope.Writer
	Logger    *slog.Logger
}

// Check reports what is missing. Called once at start-up.
func (r Routes) Check() error {
	if r.Mailboxes == nil || r.Logger == nil {
		return errors.New("jmapconnect: Mailboxes and Logger are both required")
	}
	return nil
}

// Register adds the four operations.
func (r Routes) Register(api huma.API) {
	type account struct {
		AccountID string `path:"account_id" doc:"The mailbox's id"`
	}
	stream := func(serve func(huma.Context)) *huma.StreamResponse { return &huma.StreamResponse{Body: serve} }
	operation := func(id, method, path, summary, description string, status int) huma.Operation {
		return huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Description: description,
			DefaultStatus: status, Tags: []string{"connectors"}}
	}
	huma.Register(api, operation("list-jmap-accounts", http.MethodGet, AccountsPath, "The caller's JMAP mailboxes",
		"Oldest first, each with its last test. Never a password.", 0),
		func(context.Context, *struct{}) (*huma.StreamResponse, error) { return stream(r.list), nil })
	huma.Register(api, operation("add-jmap-account", http.MethodPost, AccountsPath, "Connect a JMAP mailbox with an app password",
		"Signs in first; stores the app password sealed only if it works. The same mailbox again is replaced in place. A session only.", http.StatusCreated),
		func(context.Context, *struct{}) (*huma.StreamResponse, error) { return stream(r.addAppPassword), nil })
	huma.Register(api, operation("delete-jmap-account", http.MethodDelete, AccountPath, "Remove a JMAP mailbox",
		"Removes the mailbox and its drafts. The app password itself is deleted on the mail server.", http.StatusNoContent),
		func(context.Context, *account) (*huma.StreamResponse, error) { return stream(r.remove), nil })
	huma.Register(api, operation("test-jmap-account", http.MethodPost, AccountTestPath, "Test a JMAP mailbox",
		"Signs in, counts the folders, says whether the sign-in may send, and records the result. A session only.", 0),
		func(context.Context, *account) (*huma.StreamResponse, error) { return stream(r.test), nil })
}

// call is one request's common parts.
type call struct {
	ctx       huma.Context
	response  http.ResponseWriter
	requestID string
	caller    principal.Principal
}

// begin answers a request with no caller (a wiring fault) and, where
// person is true, one that is not a person in a session: connecting a
// mailbox stores a credential and makes this process connect somewhere,
// which an API key may not ask for.
func (r Routes) begin(ctx huma.Context, person bool) (call, bool) {
	c := call{ctx: ctx, response: humawriter.New(ctx), requestID: requestcontext.ID(ctx.Context())}
	caller, authenticated := principal.FromContext(ctx.Context())
	if !authenticated {
		r.failed(c, "the route ran without an authenticated caller", nil)
		return c, false
	}
	c.caller = caller
	if person && !caller.IsSession() {
		r.Errors.Write(c.response, http.StatusForbidden, sessionRequired, c.requestID)
		return c, false
	}
	return c, true
}

// failed is the sanitised 500: the reason goes to the log.
func (r Routes) failed(c call, reason string, cause error) {
	attributes := []slog.Attr{slog.String("request_id", c.requestID), slog.String("reason", reason)}
	if cause != nil {
		attributes = append(attributes, slog.String("error", cause.Error()))
	}
	r.Logger.LogAttrs(c.ctx.Context(), slog.LevelError, "a JMAP mailbox route failed", attributes...)
	r.Errors.Write(c.response, http.StatusInternalServerError, errorenvelope.GenericServerMessage, c.requestID)
}

func (r Routes) send(c call, status int, body any) {
	rendered, err := json.Marshal(body)
	if err != nil {
		r.failed(c, "could not render the response", err)
		return
	}
	wirejson.Send(c.response, status, rendered)
}
