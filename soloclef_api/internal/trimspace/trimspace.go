// Package trimspace is the one definition of whitespace the routes trim
// with: the Unicode White_Space property plus the four C0 information
// separators U+001C–U+001F.
//
// strings.TrimSpace leaves those four separators in place. They are
// invisible, a person never means them, and a value pasted from another
// program can carry them, so a trimmed value keeps none. The definition is
// kept in one place so that two routes cannot trim two ways: internal/
// markdownmemory strips a memory document and internal/agentrules strips a
// rule's permission and pattern before it validates them.
//
// The difference is reachable from a request. A new agent permission rule
// (internal/agentrules) with a permission of "tool:x\u001c" is stripped to
// "tool:x" and accepted; trimmed with strings.TrimSpace it would keep the
// separator, fail the permission pattern and be a 400. The vectors are in
// trimspace_test.go.
package trimspace

import (
	"strings"
	"unicode"
)

// IsSpace reports whether one character is whitespace: unicode.IsSpace or
// one of the separators U+001C–U+001F.
func IsSpace(r rune) bool {
	if r >= 0x1c && r <= 0x1f {
		return true
	}
	return unicode.IsSpace(r)
}

// Strip removes leading and trailing whitespace (IsSpace).
func Strip(text string) string {
	return strings.TrimFunc(text, IsSpace)
}

// RightStrip removes trailing whitespace (IsSpace).
func RightStrip(text string) string {
	return strings.TrimRightFunc(text, IsSpace)
}
