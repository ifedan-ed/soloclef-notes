package markdownmemory

import (
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/trimspace"
)

// The three pieces of text handling the memory parser rests on: what counts
// as whitespace, how a document is stripped, and where it breaks into lines.
// Each is wider than Go's standard library, and stored documents were
// written under these rules, so the vectors in memory_text_test.go pin them.
//
// Do not replace these with strings.TrimSpace, strings.Split or
// unicode.IsLetter: each would be a different document for input a client can
// send today.

// memorySpace, memoryStrip and memoryRightStrip are internal/trimspace's,
// under this slice's own names. They live there because a second slice
// needs them — internal/agentrules strips a rule's permission and pattern —
// and one definition of whitespace is better than two. The vectors that pin
// them stay in memory_text_test.go beside the parser they decide.
func memorySpace(r rune) bool {
	return trimspace.IsSpace(r)
}

// memoryStrip removes leading and trailing whitespace (memorySpace).
func memoryStrip(text string) string {
	return trimspace.Strip(text)
}

// memoryRightStrip removes trailing whitespace (memorySpace).
func memoryRightStrip(text string) string {
	return trimspace.RightStrip(text)
}

// lineBoundaries is the set of line breaks a document is split on, which is
// wider than "\n": it includes the vertical tab, the form feed, the three
// C1/C0 separators, the next line, and the two Unicode line and paragraph
// separators. A document carrying U+2028 or U+001C is several lines here and
// would be one line to a naive split.
var lineBoundaries = map[rune]bool{
	'\n':     true, // line feed
	'\v':     true, // vertical tab
	'\f':     true, // form feed
	'\r':     true, // carriage return, and "\r\n" as one boundary
	'\u001c': true, // file separator
	'\u001d': true, // group separator
	'\u001e': true, // record separator
	'\u0085': true, // next line
	' ':      true, // line separator
	' ':      true, // paragraph separator
}

// memorySplitLines splits on every boundary above,
// treats "\r\n" as one, and yields no trailing empty line for a document that
// ends with a boundary.
func memorySplitLines(text string) []string {
	lines := []string{}
	current := strings.Builder{}
	runes := []rune(text)
	for index := 0; index < len(runes); index++ {
		character := runes[index]
		if !lineBoundaries[character] {
			current.WriteRune(character)
			continue
		}
		if character == '\r' && index+1 < len(runes) && runes[index+1] == '\n' {
			index++
		}
		lines = append(lines, current.String())
		current.Reset()
	}
	if current.Len() > 0 {
		lines = append(lines, current.String())
	}
	return lines
}
