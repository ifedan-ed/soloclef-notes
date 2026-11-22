package markdownmemory

import (
	"reflect"
	"testing"
)

// memoryStrip removes the four C0 separators that Go's unicode.IsSpace does
// not, which is why it is not strings.TrimSpace: a document wrapped in
// U+001C is stripped down to its heading, and would otherwise be a line of
// prose with no heading and refused.
func TestMemoryStripRemovesTheSeparatorsTrimSpaceKeeps(t *testing.T) {
	for _, separator := range []rune{0x1c, 0x1d, 0x1e, 0x1f} {
		text := string(separator) + "## H" + string(separator)
		if got := memoryStrip(text); got != "## H" {
			t.Errorf("memoryStrip(%q) = %q, want %q", text, got, "## H")
		}
	}
	for _, space := range []string{" ", "\t", "\n", "\v", "\f", "\r", "\u00a0", "\u2028", "\u3000"} {
		text := space + "x" + space
		if got := memoryStrip(text); got != "x" {
			t.Errorf("memoryStrip(%q) = %q, want %q", text, got, "x")
		}
	}
}

// A memory document breaks lines on ten boundaries, not one: each of these
// inside a document makes two lines.
func TestMemorySplitLinesBreaksOnEveryLineBoundary(t *testing.T) {
	for _, boundary := range []string{"\n", "\v", "\f", "\r", "\u001c", "\u001d", "\u001e", "\u0085", "\u2028", "\u2029"} {
		got := memorySplitLines("a" + boundary + "b")
		if !reflect.DeepEqual(got, []string{"a", "b"}) {
			t.Errorf("memorySplitLines(%q) = %q, want [a b]", "a"+boundary+"b", got)
		}
	}
	if got := memorySplitLines("a\r\nb"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf(`memorySplitLines("a\r\nb") = %q, want [a b]`, got)
	}
	if got := memorySplitLines("a\n"); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("a trailing boundary yields no empty line: %q", got)
	}
	if got := memorySplitLines("a\n\nb"); !reflect.DeepEqual(got, []string{"a", "", "b"}) {
		t.Errorf("a blank line between two is kept: %q", got)
	}
	if got := memorySplitLines(""); len(got) != 0 {
		t.Errorf("an empty document is no lines: %q", got)
	}
}
