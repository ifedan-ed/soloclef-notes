package markdownmemory

import "strings"

// noUpdateSentinels are four words a model
// writes to mean "leave it alone". A request carrying one changes nothing and
// is answered with the stored document, which is a 200 rather than a refusal.
var noUpdateSentinels = map[string]bool{
	"NO_UPDATE": true,
	"NO UPDATE": true,
	"NO_CHANGE": true,
	"NO CHANGE": true,
}

// Outcome is what a save decided: either the document to store and answer
// with, or the message the route turns into a 400, or neither — the no-op,
// which answers with what is already stored.
type Outcome struct {
	// Store is the text to write, meaningful only when Write is true.
	Store string
	// Write is false for a no-op and for a refusal.
	Write bool
	// Refusal is the message the route answers a 400 with, empty when
	// there is none.
	Refusal string
	// Answer is the document the response carries.
	Answer string
}

// Save is the assistant's write: the chat's update_memory tool calls it, and
// it holds the model to the format the tool's prompt asks for, refusing a
// document with no "## " heading so the model is told to write one. A
// person's write from Settings is SaveWrittenByPerson instead. No model is
// involved: a document that breaks the rules is refused, never rewritten.
//
// The order is load-bearing: the preamble is
// stripped before the sentinel is looked for, so "  no update  " is a no-op;
// the size is checked before the heading rule, so a 30,000-character document
// with no heading is refused for its length.
func Save(requested, stored string) Outcome {
	next := strippedPreamble(memoryStrip(requested))

	// strings.ToUpper is Go's simple case mapping, which does not expand a
	// few characters ("ß" to "SS", "ﬁ" to "FI") as the full mapping does. No
	// expansion can produce one of the four words above, so the difference
	// does not matter here; it would against a wider vocabulary.
	if noUpdateSentinels[strings.ToUpper(next)] {
		return Outcome{Answer: stored}
	}
	if message, refused := tooLong(next); refused {
		return Outcome{Refusal: message, Answer: stored}
	}
	if message, refused := headingless(next); refused {
		return Outcome{Refusal: message, Answer: stored}
	}

	// The document is re-rendered before it is written, which is what
	// normalises a legacy bullet and an ISO week date and what drops a
	// headingless line.
	rendered := renderDocument(parseDocument(next))
	return Outcome{Store: rendered, Write: true, Answer: rendered}
}
