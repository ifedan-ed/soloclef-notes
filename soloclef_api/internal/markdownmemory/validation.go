package markdownmemory

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// The three validations the assistant's save runs before it writes, in its
// order. Each returns the message the route turns into a 400, which the
// chat's memory tool shows the model.

// strippedPreamble drops whatever a model wrote before the document's first
// heading.
//
// Note which split it uses: splitlines here but no strip beforehand, and the
// join is stripped. A document with no heading at all is returned stripped.
func strippedPreamble(content string) string {
	lines := memorySplitLines(content)
	for index, text := range lines {
		if strings.HasPrefix(text, "## ") && memoryStrip(text[3:]) != "" {
			return memoryStrip(strings.Join(lines[index:], "\n"))
		}
	}
	return memoryStrip(content)
}

// tooLong refuses a document past HardLimit. The numbers are grouped with
// commas, and the length is counted in characters (code points), the unit
// the limit is stated in.
func tooLong(content string) (string, bool) {
	length := utf8.RuneCountInString(content)
	if length <= HardLimit {
		return "", false
	}
	return "Memory exceeds " + grouped(HardLimit) + " character limit (" +
		grouped(length) + " chars). Consolidate by merging related items, " +
		"removing outdated entries, and shortening descriptions.", true
}

// headingless refuses content the document
// cannot hold is refused whatever its length, because the document stores the
// render of what it parsed and content it parses nothing out of renders to the
// empty string. An empty submission is still a deliberate clear, and legacy
// bullets still parse. Only the assistant's save (Save) runs it: a person's
// loose text is filed under Notes instead (SaveWrittenByPerson).
func headingless(content string) (string, bool) {
	stripped := memoryStrip(content)
	if stripped == "" {
		return "", false
	}
	if hasExplicitHeading(stripped) {
		return "", false
	}
	if len(parseDocument(stripped).sections) > 0 {
		return "", false
	}
	return "Memory must be markdown with at least one ## heading.", true
}

// grouped writes a non-negative count with a comma between thousands.
func grouped(count int) string {
	digits := strconv.Itoa(count)
	var text strings.Builder
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			text.WriteByte(',')
		}
		text.WriteRune(digit)
	}
	return text.String()
}
