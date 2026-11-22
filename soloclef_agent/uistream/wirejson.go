package uistream

import (
	"bytes"
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// The frames this package writes have one fixed form: a space after each
// comma and colon, and every character outside printable ASCII as a \uXXXX
// escape (a surrogate pair outside the basic plane).
//
// The clients parse JSON and would accept any spacing. The form is fixed so
// that a frame is plain ASCII whatever text it carries, which no proxy, log
// or terminal can mangle, and so that a whole stream can be compared with a
// recorded one byte for byte (testdata/turn.sse).
//
// Two things callers handing this package their own values should know. A Go
// map is written with its keys sorted; use a struct, or a json.RawMessage
// built in the wanted order, when the order matters to a reader. And a
// number is written as Go formats it, so a float with no fraction has no
// ".0".

const hexDigits = "0123456789abcdef"

// appendString writes s as a JSON string in the fixed form above.
func appendString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			switch {
			case c == '"' || c == '\\':
				dst = append(dst, '\\', c)
			case c >= 0x20 && c < 0x7f:
				dst = append(dst, c)
			case c == '\n':
				dst = append(dst, '\\', 'n')
			case c == '\r':
				dst = append(dst, '\\', 'r')
			case c == '\t':
				dst = append(dst, '\\', 't')
			case c == '\b':
				dst = append(dst, '\\', 'b')
			case c == '\f':
				dst = append(dst, '\\', 'f')
			default:
				dst = appendEscape(dst, rune(c))
			}
			continue
		}
		// A byte that is not valid UTF-8 decodes as U+FFFD with size 1, and
		// is written as that character, so a frame is always valid UTF-8.
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		dst = appendRune(dst, r)
	}
	return append(dst, '"')
}

// appendRune escapes one non-ASCII character, as a surrogate pair when it is
// outside the basic plane, as JSON's \u escape requires.
func appendRune(dst []byte, r rune) []byte {
	if r >= 0x10000 {
		r -= 0x10000
		dst = appendEscape(dst, 0xd800+(r>>10))
		return appendEscape(dst, 0xdc00+(r&0x3ff))
	}
	return appendEscape(dst, r)
}

func appendEscape(dst []byte, r rune) []byte {
	return append(dst, '\\', 'u', hexDigits[r>>12&0xf], hexDigits[r>>8&0xf], hexDigits[r>>4&0xf], hexDigits[r&0xf])
}

// appendValue writes any JSON-encodable value in the fixed form. It lets
// encoding/json do the encoding and then respaces and re-escapes the result,
// rather than reimplementing an encoder for every Go type.
func appendValue(dst []byte, v any) ([]byte, error) {
	var compact bytes.Buffer
	enc := json.NewEncoder(&compact)
	// Go would otherwise write <, > and & as six-character unicode escapes,
	// which is valid JSON but longer, and not the fixed form.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return dst, fmt.Errorf("uistream: value cannot be encoded: %w", err)
	}
	return respace(dst, bytes.TrimRight(compact.Bytes(), "\n")), nil
}

// respace copies compact JSON, adding a space after each comma and colon and
// escaping every non-ASCII character inside strings.
func respace(dst, src []byte) []byte {
	inString := false
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case !inString:
			i++
			dst = append(dst, c)
			switch c {
			case '"':
				inString = true
			case ',', ':':
				dst = append(dst, ' ')
			}
		case c == '\\':
			// An escape is two bytes that go through untouched. (For \uXXXX
			// the four digits follow as ordinary characters.)
			dst = append(dst, c, src[i+1])
			i += 2
		case c == '"':
			i++
			dst = append(dst, c)
			inString = false
		case c == 0x7f:
			i++
			dst = appendEscape(dst, rune(c))
		case c < utf8.RuneSelf:
			i++
			dst = append(dst, c)
		default:
			r, size := utf8.DecodeRune(src[i:])
			i += size
			dst = appendRune(dst, r)
		}
	}
	return dst
}
