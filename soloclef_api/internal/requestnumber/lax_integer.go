package requestnumber

import (
	"strings"
	"unicode"
)

// WholeNumber is how every integer parameter is read: the digits it names, or
// false when it names none.
//
// It is more forgiving than a plain `^[+-]?\d+$`, and the cases below are the
// rule (parse_test.go holds each):
//
//	"1_000"      -> 1000   single underscores between digits, as in an
//	                       integer literal
//	" 1 ", "\t1" -> 1      Unicode whitespace at either end is trimmed
//	"\u00a01"    -> 1      including a non-breaking space, U+2028 and U+3000
//	"0001", "+0" -> 1, 0   leading zeros and a leading plus
//	"1.0", "1.00" -> 1     a decimal form whose fraction is all zeros
//	"1_000.0"    -> 1000   underscores in that form's integer part too
//	"1.5"        -> refused
//	"1e3", "1.0e3", "0x10", "0b1" -> refused; no exponent and no radix prefix
//	"_1", "1_", "1__0", "1.0_0", ".0", "1." -> refused
//	"٢", "１"     -> refused; ASCII digits only
//
// The forgiving reading is what clients have been answered with, so an id
// of `1.0` in a path is a 200; narrowing it is a behaviour change, to be made
// on purpose and with the tests, not as a tidy-up.
func WholeNumber(text string) (string, bool) {
	trimmed := strings.TrimFunc(text, unicode.IsSpace)
	integer, fraction, hasFraction := strings.Cut(trimmed, ".")
	if hasFraction && !allZeros(fraction) {
		return "", false
	}
	return readIntegerLiteral(integer)
}

// readIntegerLiteral accepts an optional sign and then ASCII digits separated
// by at most one underscore each, and returns the digits with the underscores
// removed. An underscore that leads, trails or doubles is refused.
func readIntegerLiteral(text string) (string, bool) {
	digits := make([]byte, 0, len(text))
	if len(text) > 0 && (text[0] == '+' || text[0] == '-') {
		if text[0] == '-' {
			digits = append(digits, '-')
		}
		text = text[1:]
	}
	if text == "" {
		return "", false
	}

	previousWasUnderscore := false
	for index := 0; index < len(text); index++ {
		character := text[index]
		switch {
		case character >= '0' && character <= '9':
			digits = append(digits, character)
			previousWasUnderscore = false
		case character == '_':
			// Never first, never last, never two in a row.
			if index == 0 || index == len(text)-1 || previousWasUnderscore {
				return "", false
			}
			previousWasUnderscore = true
		default:
			return "", false
		}
	}
	return string(digits), true
}

// allZeros is the fraction a decimal form may carry: one or more ASCII zeros
// and nothing else, so "1.0" is one and "1." and "1.0_0" are not.
func allZeros(fraction string) bool {
	if fraction == "" {
		return false
	}
	for index := 0; index < len(fraction); index++ {
		if fraction[index] != '0' {
			return false
		}
	}
	return true
}
