// Package jsontext writes a JSON string with only the escapes JSON requires,
// which is the spelling the smtp2go request body is pinned to (its recorded
// fixtures are in mailer/smtp2go/testdata). A payload written another way is
// still valid JSON, which is why nothing would fail until a provider
// rendered it differently.
package jsontext

import (
	"fmt"
	"strings"
)

// WriteUTF8 writes s as a JSON string in raw UTF-8: the six short escapes,
// \u00XX for the other C0 controls, and every other character as itself.
//
// Go's own encoder cannot be used for this even with SetEscapeHTML off,
// because it escapes U+2028 and U+2029 -- and an automation's output is
// markdown someone else's agent wrote, so a line separator in it is not
// hypothetical.
func WriteUTF8(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}
