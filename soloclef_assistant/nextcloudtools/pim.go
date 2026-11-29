package nextcloudtools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_agent/tool"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/nextcloud"
)

// The contacts, calendar and notes tools share what this file holds: how a
// call reaches the account's PIM transport, how an object is named to the
// model, how a refusal is worded, and the one shape every changing tool
// has (a plan that is shown before it is applied).

// What the model is told about the PIM side when it cannot be used.
var (
	errNoNotes      = errors.New("the Notes app is not installed or not switched on in the user's Nextcloud, so there are no notes to work with")
	errChanged      = errors.New("it was changed in Nextcloud after it was read, so nothing was changed; read it again and make the change on what it is now")
	errReadOnly     = errors.New("that calendar or address book is read-only for the user (a subscription, or shared with them to read); nothing was changed")
	errEventID      = errors.New("id must be an event's id exactly as list_nextcloud_events, search_nextcloud_events or read_nextcloud_event gave it, such as personal/1A2B.ics")
	errContactID    = errors.New("id must be a contact's id exactly as search_nextcloud_contacts or read_nextcloud_contact gave it, such as contacts/1A2B.vcf")
	errNotApproved  = errors.New("this change was not approved by the user, so it was not made")
	errUnreadable   = errors.New("Nextcloud holds it in a form that cannot be read here; the user can open it in Nextcloud")
	errUnwriteable  = errors.New("Nextcloud holds it in a form that cannot be changed here without losing part of it; the user can change it in Nextcloud")
	errNoSuchObject = errors.New("that is not in the user's Nextcloud, or their account cannot see it; search again for its id")
)

// pimFailure is failure for the PIM tools: the file tools' wording, and
// the refusals only a PIM write meets.
func (t *Tools) pimFailure(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, nextcloud.ErrChanged):
		return errChanged
	case errors.Is(err, nextcloud.ErrReadOnly):
		return errReadOnly
	case errors.Is(err, nextcloud.ErrNoNotesApp):
		return errNoNotes
	case errors.Is(err, nextcloud.ErrNotFound), errors.Is(err, nextcloud.ErrInvalidPath):
		return errNoSuchObject
	}
	return t.failure(ctx, err)
}

// pim opens the account's PIM transport for one call.
func (t *Tools) pim(ctx context.Context, userID string) (*nextcloud.PIM, error) {
	files, err := t.open(ctx, userID)
	if err != nil {
		return nil, err
	}
	return nextcloud.NewPIM(files.account, t.Transport, t.Timing), nil
}

// objectID is how a calendar object or a contact is named to the model:
// its collection and its file, "personal/1A2B.ics". Both are URL segments
// the server gave; the transport checks and escapes them again before
// they reach an address.
func objectID(collection, name string) string { return collection + "/" + name }

// parseObjectID reads an id back into its two names, refusing anything
// that is not exactly two plain names.
func parseObjectID(id string, wrong error) (collection, name string, err error) {
	collection, name, two := strings.Cut(strings.TrimSpace(id), "/")
	if !two || !nextcloud.ValidName(collection) || !nextcloud.ValidName(name) {
		return "", "", wrong
	}
	return collection, name, nil
}

// jsonLine is one item of a result as a JSON object on one line. JSON is
// what a model reads most reliably, and what the chat's card reads back
// exactly (Card): encoding/json escapes "<" and ">", so nothing an event's
// title says can close the block it is in.
func jsonLine(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		// Only plain strings, numbers and lists are put in: this cannot
		// happen, and an empty object is a safe thing to show if it did.
		return "{}"
	}
	return string(raw)
}

// FieldChange is one field of an item as a change leaves it: what it is
// now and what it will be. Before is "" for a field being set for the
// first time, After "" for one being cleared.
type FieldChange struct {
	Field  string `json:"field"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// Lines is a line-by-line comparison, for a long text (a note's or an
	// event's description): Before and After are then left out.
	Lines []DiffLine `json:"lines,omitempty"`
}

// Change is what an approved call will do, worded for the person who
// approves it: the preview the approval card shows (Tools.Preview), made
// by the very code that then makes the change, from what Nextcloud holds
// at the moment it is asked.
type Change struct {
	// Action is "create", "update" or "delete".
	Action string `json:"action"`
	// Kind is "event", "contact" or "note".
	Kind string `json:"kind"`
	// Title is the item's name: as it is now, or as it will be for a new
	// one.
	Title string `json:"title"`
	// Where is the calendar, address book or category it is in.
	Where string `json:"where,omitempty"`
	// Scope is, for a repeating event, "occurrence" (this one only) or
	// "series" (every occurrence); "" for anything else.
	Scope string `json:"scope,omitempty"`
	// Occurrence is the occurrence a "this one only" change is to, as a
	// person reads a time.
	Occurrence string `json:"occurrence,omitempty"`
	// Repeats is how the series repeats, in words ("Every Friday"), for a
	// change to a repeating event; the rule itself where it has no words.
	Repeats string        `json:"repeats,omitempty"`
	Fields  []FieldChange `json:"fields"`
	// Note is one sentence the person should read before approving, or "".
	Note string `json:"note,omitempty"`
}

// planned is a changing call worked out and not yet made: what it will
// do, and the function that does it.
type planned struct {
	change Change
	// apply makes the change and returns the model's result.
	apply func(ctx context.Context) (string, error)
}

// planner works a changing call out from its arguments.
type planner func(ctx context.Context, userID string, args json.RawMessage) (planned, error)

// changing makes a tool that changes something in the person's Nextcloud.
//
// Every one asks first, whatever anyone chose: tool.AlwaysAsk for an
// unattended run, which therefore never makes such a change, and MustAsk
// for a chat, so that no "ask first" setting and no "always allow" can let
// one run unasked. Run refuses a call nobody approved as well, so the rule
// does not rest on the loop alone. The change is worked out again at the
// moment it is made, from what Nextcloud holds then, by the same planner
// that drew the card.
func (t *Tools) changing(name, description string, parameters json.RawMessage, userID string, plan planner) tool.Tool {
	return tool.Tool{
		Name: name, Description: description, Parameters: parameters,
		Approval: tool.AlwaysAsk,
		MustAsk:  alwaysMustAsk,
		Run: func(ctx context.Context, call tool.Call) (string, error) {
			if !call.Approved {
				return "", errNotApproved
			}
			work, err := plan(ctx, userID, call.Args)
			if err != nil {
				return "", err
			}
			out, err := work.apply(ctx)
			if err != nil {
				return "", err
			}
			t.Logger.LogAttrs(ctx, slog.LevelInfo, "a Nextcloud change was made", slog.String("tool", name), slog.String("user_id", userID),
				slog.String("action", work.change.Action))
			return out, nil
		},
	}
}

// Preview is what a waiting call of one of the changing tools will do, for
// its approval card. ok is false for a tool that is not one of them, so a
// caller can ask about any waiting call. The error is the model's wording
// of why the change cannot be made, which is also what the person should
// read.
func (t *Tools) Preview(ctx context.Context, userID, toolName string, args json.RawMessage) (Change, bool, error) {
	plan, mine := t.planners()[toolName]
	if !mine {
		return Change{}, false, nil
	}
	work, err := plan(ctx, userID, args)
	if err != nil {
		return Change{}, true, err
	}
	return work.change, true, nil
}

// planners is every changing tool's planner, by name.
func (t *Tools) planners() map[string]planner {
	return map[string]planner{
		CreateEventTool:   t.planCreateEvent,
		UpdateEventTool:   t.planUpdateEvent,
		DeleteEventTool:   t.planDeleteEvent,
		CreateContactTool: t.planCreateContact,
		UpdateContactTool: t.planUpdateContact,
		CreateNoteTool:    t.planCreateNote,
		UpdateNoteTool:    t.planUpdateNote,
	}
}

// alwaysMustAsk is MustAsk for a tool every call of which a person must
// approve, under every policy.
func alwaysMustAsk(json.RawMessage) bool { return true }

// ChangingNames is the tools that change a contact, an event or a note:
// each draws its card from a Preview and keeps its arguments out of the
// saved message (soloclef_api/internal/chat, cards.go).
func ChangingNames() []string {
	return []string{CreateEventTool, UpdateEventTool, DeleteEventTool, CreateContactTool, UpdateContactTool, CreateNoteTool, UpdateNoteTool}
}

// AlwaysAskNames is every tool here that changes something in the
// person's Nextcloud, and so asks every time: the contact, event and note
// changes and the two file changes. No "ask first" mark applies to them,
// so the settings page lists none of them.
func AlwaysAskNames() []string {
	return append(ChangingNames(), CreateTool, TrashTool)
}

// readArgs decodes a call's arguments, refusing a field the tool does not
// have: a misspelt field silently ignored would be a change the person
// approved and did not get.
func readArgs(args json.RawMessage, into any) error {
	decoder := json.NewDecoder(strings.NewReader(string(args)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("the arguments are not readable: %w", err)
	}
	return nil
}

// clip bounds a text a result or a card shows, by characters.
func clip(text string, most int) (string, bool) {
	runes := []rune(text)
	if len(runes) <= most {
		return text, false
	}
	return string(runes[:most]), true
}
