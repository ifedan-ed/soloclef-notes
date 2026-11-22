package documents

import (
	"strconv"
	"strings"
	"unicode"
)

// idMostDigits bounds how long a document id may be before it is refused
// like any other bad id, so a giant query string is not read digit by digit
// into a number nobody can have.
const idMostDigits = 4300

// readIDNumber reads one id of the status poll's comma-separated list, after
// the surrounding whitespace has been stripped.
//
// It is NOT the reader the other parameters of the API use
// (internal/requestnumber.WholeNumber): that one reads a parameter typed as
// a number, and this one reads pieces of a text parameter. They accept
// different texts:
//
//	"61.0"   WholeNumber reads 61      readIDNumber refuses
//	"٦١"     WholeNumber refuses       readIDNumber reads 61: any Unicode decimal digit
//	"６１"   WholeNumber refuses       readIDNumber reads 61
//
// What they share: an optional sign, single underscores between digits and
// nowhere else, leading zeros, and no radix prefix or exponent.
//
// Three more rules that a request can reach:
//
//   - there is no width. Twenty digits are an integer, and what happens next
//     is the statement's business, so the sign of a number past int64 is kept
//     (number.beyond);
//   - past 4300 digits it is refused. The count is of digits: a sign and the
//     underscores do not count and leading zeros do;
//   - nothing may stand between the sign and the first digit, and no space
//     may stand anywhere inside, because the only whitespace forgiven is at
//     the two ends and that has already been stripped.
//
// A decimal digit is a character of Unicode's category Nd. Go has no table
// of their values, so the value is worked out from a rule Unicode
// guarantees instead: decimal digits are encoded in unbroken runs of ten,
// zero first.
func readIDNumber(text string) (number, bool) {
	negative := false
	switch {
	case strings.HasPrefix(text, "-"):
		negative = true
		text = text[1:]
	case strings.HasPrefix(text, "+"):
		text = text[1:]
	}

	digits := make([]byte, 0, len(text)+1)
	if negative {
		digits = append(digits, '-')
	}
	count := 0
	previousWasUnderscore := true // so that a leading underscore is refused
	for _, character := range text {
		if character == '_' {
			if previousWasUnderscore {
				return number{}, false
			}
			previousWasUnderscore = true
			continue
		}
		value, isDigit := decimalValue(character)
		if !isDigit {
			return number{}, false
		}
		digits = append(digits, '0'+value)
		count++
		previousWasUnderscore = false
	}
	// No digits at all, or a trailing underscore.
	if count == 0 || previousWasUnderscore {
		return number{}, false
	}
	if count > idMostDigits {
		return number{}, false
	}

	value, err := strconv.ParseInt(string(digits), 10, 64)
	if err != nil {
		// Only a range error is reachable: the syntax was just checked.
		if negative {
			return number{beyond: -1}, true
		}
		return number{beyond: 1}, true
	}
	return number{value: value}, true
}

// decimalValue is the digit a character of category Nd stands for.
func decimalValue(character rune) (byte, bool) {
	if character >= '0' && character <= '9' {
		return byte(character - '0'), true
	}
	if !unicode.Is(unicode.Nd, character) {
		return 0, false
	}
	// Walk back to the start of the run this digit is in. Runs are whole
	// tens -- some scripts have several tens back to back -- so the distance
	// from the start, modulo ten, is the value.
	start := character
	for unicode.Is(unicode.Nd, start-1) {
		start--
	}
	return byte((character - start) % 10), true
}
