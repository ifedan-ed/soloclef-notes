package nextcloudtools

import (
	"encoding/json"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_agent/event"
)

// The cards the website draws for the contact, calendar and notes tools.
//
// A card is not only shown: it is saved with the message, synced to every
// open page of the thread, and published if the thread is shared. So it
// holds names and times only: an event's title and when it is, a
// contact's name, a note's title. Never an email address, a phone number,
// a description or a note's text; those stay in the result the model read.

// CardPayload is what the browser is sent when one of these tools ends.
type CardPayload struct {
	// Status is "completed".
	Status string `json:"status"`
	// Kind is what the call read or did: "calendars", "events",
	// "contacts", "notes", "event", "contact", "note" or "change".
	Kind  string     `json:"kind"`
	Items []CardItem `json:"items"`
	// More says the result listed fewer than there were.
	More bool `json:"more,omitempty"`
	// Change is what a changing call did; set when Kind is "change".
	Change *CardChange `json:"change,omitempty"`
}

// CardItem is one event, contact, note or calendar on a card.
type CardItem struct {
	Title string `json:"title"`
	// Start and End are an event's, as the result showed them.
	Start  string `json:"start,omitempty"`
	End    string `json:"end,omitempty"`
	AllDay bool   `json:"all_day,omitempty"`
	// Where is the calendar, address book or category.
	Where string `json:"where,omitempty"`
}

// CardChange is a change made.
type CardChange struct {
	// Done is "created", "updated" or "deleted".
	Done  string `json:"done"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Link opens the item, or its day, in Nextcloud; "" for a deleted one.
	Link string `json:"link,omitempty"`
}

// cardBlocks is each tool's result block, and the card kind it makes.
var cardBlocks = map[string]struct{ block, kind string }{
	CalendarsTool:     {"nextcloud_calendars", "calendars"},
	EventsTool:        {"nextcloud_events", "events"},
	SearchEventTool:   {"nextcloud_events", "events"},
	ReadEventTool:     {"nextcloud_event", "event"},
	SearchContactTool: {"nextcloud_contacts", "contacts"},
	ReadContactTool:   {"nextcloud_contact", "contact"},
	SearchNoteTool:    {"nextcloud_notes", "notes"},
	ReadNoteTool:      {"nextcloud_note", "note"},
	CreateEventTool:   {"nextcloud_change", "change"},
	UpdateEventTool:   {"nextcloud_change", "change"},
	DeleteEventTool:   {"nextcloud_change", "change"},
	CreateContactTool: {"nextcloud_change", "change"},
	UpdateContactTool: {"nextcloud_change", "change"},
	CreateNoteTool:    {"nextcloud_change", "change"},
	UpdateNoteTool:    {"nextcloud_change", "change"},
}

// Card returns what the card of one of these tools may show of a finished
// call; ok is false for any other tool's result and for a failed call,
// which then get the chat's default card.
//
// It reads the result text the model was given, as every card here does:
// the text is the one thing a live call, a saved turn and a replayed one
// all have. Each item is a JSON line in the result's block (jsonLine), so
// reading it back is exact: nothing a title says can pose as another item.
// A result with nothing in it (no events that week) is a card with no
// items.
func Card(result event.Event) (any, bool) {
	shape, mine := cardBlocks[result.Tool]
	if !mine || result.IsError {
		return nil, false
	}
	card := CardPayload{Status: "completed", Kind: shape.kind, Items: []CardItem{}}
	open := "<" + shape.block + ">\n"
	start := strings.Index(result.Text, open)
	if start < 0 {
		// The plain sentence of an empty result.
		if shape.kind == "change" || shape.kind == "event" || shape.kind == "contact" || shape.kind == "note" {
			return nil, false
		}
		return card, true
	}
	body := result.Text[start+len(open):]
	end := strings.Index(body, "</"+shape.block+">")
	if end < 0 {
		return nil, false
	}
	card.More = strings.Contains(body[end:], "\nMore ")
	// A read holds one item, on the line after the heading; what follows it
	// is the item's own text, which may hold anything, braces included.
	single := shape.kind == "event" || shape.kind == "contact" || shape.kind == "note" || shape.kind == "change"
	for _, line := range strings.Split(body[:end], "\n") {
		if !strings.HasPrefix(line, "{") {
			continue
		}
		if single && (card.Change != nil || len(card.Items) > 0) {
			break
		}
		var item struct {
			Title       string `json:"title"`
			Name        string `json:"name"`
			Start       string `json:"start"`
			End         string `json:"end"`
			AllDay      bool   `json:"all_day"`
			Calendar    string `json:"calendar"`
			AddressBook string `json:"address_book"`
			Category    string `json:"category"`
			Done        string `json:"done"`
			Kind        string `json:"kind"`
			Link        string `json:"link"`
		}
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, false
		}
		if shape.kind == "change" {
			card.Change = &CardChange{Done: item.Done, Kind: item.Kind, Title: item.Title, Link: item.Link}
			continue
		}
		title := item.Title
		where := item.Calendar
		switch shape.kind {
		case "calendars":
			title, where = item.Name, ""
		case "contacts", "contact":
			title, where = item.Name, item.AddressBook
		case "notes", "note":
			where = item.Category
		}
		card.Items = append(card.Items, CardItem{Title: title, Start: item.Start, End: item.End, AllDay: item.AllDay, Where: where})
	}
	if shape.kind == "change" && card.Change == nil {
		return nil, false
	}
	return card, true
}
