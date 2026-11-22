package requestbody

import (
	"strconv"
	"unicode/utf8"
)

// Text reads a required text field with length constraints.
//
// A missing field, a null and a number are all refused: a string is read out
// of nothing but a string. The length is counted in characters (code points)
// rather than bytes, so a limit means the same in every script.
func (m *Model) Text(name string, minLength, maxLength int) string {
	value, present := m.body.Get(name)
	if !present {
		m.reject(FieldRequired, name)
		return ""
	}
	text, isText := value.(string)
	if !isText {
		m.reject(NotAString, name)
		return ""
	}
	m.checkLength(name, text, minLength, maxLength)
	return text
}

// OptionalText reads a text-or-null field: absent and null are both nil, and
// anything that is not a string is refused.
func (m *Model) OptionalText(name string, maxLength int) *string {
	value, present := m.body.Get(name)
	if !present || value == nil {
		return nil
	}
	text, isText := value.(string)
	if !isText {
		m.reject(NotAString, name)
		return nil
	}
	m.checkLength(name, text, 0, maxLength)
	return &text
}

// checkLength applies the minimum and maximum length, and reports whether
// the value passed both — which is what a field that also carries a pattern
// needs, since the two lengths are checked before the pattern
// (internal/requestbody/pattern.go).
func (m *Model) checkLength(name, text string, minLength, maxLength int) bool {
	length := utf8.RuneCountInString(text)
	if minLength > 0 && length < minLength {
		m.reject("String should have at least "+characters(minLength), name)
		return false
	}
	if maxLength > 0 && length > maxLength {
		m.reject("String should have at most "+characters(maxLength), name)
		return false
	}
	return true
}

// characters words a length, which pluralises: the
// refusal for an empty name reads "at least 1 character".
func characters(count int) string {
	if count == 1 {
		return "1 character"
	}
	return strconv.Itoa(count) + " characters"
}
