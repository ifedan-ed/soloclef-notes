package requestbody

import "regexp"

// TextMatching reads a required text field that must match a pattern, as a
// prompt's mode must (internal/prompts).
//
// Three things about it (the vectors are in pattern_test.go):
//
//   - a value that is not a string is NotAString, not the pattern's message:
//     the type is checked first, so `mode: null` and `mode: 7` are both
//     "Input should be a valid string";
//   - the length constraints are checked **before** the pattern, both of them,
//     so a value that is too short and also does not match names its length;
//   - the message names the pattern exactly as it was written, quoted with
//     apostrophes: `String should match pattern '^(transform|explore)$'`.
//
// The constraint is applied with Go's regexp (RE2), which reads `^` and `$`
// as the ends of the whole text rather than of a line, and never lets `$`
// match before a trailing newline: a mode of "transform\n" is refused. The
// web app checks the same patterns with JavaScript's engine, so a pattern
// should stay an anchored alternation of literals, which both read alike.
func (m *Model) TextMatching(name string, minLength, maxLength int, pattern *regexp.Regexp) string {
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
	if !m.checkLength(name, text, minLength, maxLength) {
		return text
	}
	m.checkPattern(name, text, pattern)
	return text
}

// MaybeTextMatching reads the same field on a partial update: text or null,
// where the text carries the pattern. A null skips the pattern as it skips
// the length.
func (m *Model) MaybeTextMatching(name string, minLength, maxLength int, pattern *regexp.Regexp) MaybeText {
	value, present := m.body.Get(name)
	if !present {
		return MaybeText{}
	}
	if value == nil {
		return MaybeText{Present: true}
	}
	text, isText := value.(string)
	if !isText {
		m.reject(NotAString, name)
		return MaybeText{Present: true}
	}
	if m.checkLength(name, text, minLength, maxLength) {
		m.checkPattern(name, text, pattern)
	}
	return MaybeText{Present: true, Value: &text}
}

func (m *Model) checkPattern(name, text string, pattern *regexp.Regexp) {
	if pattern == nil || pattern.MatchString(text) {
		return
	}
	m.reject(PatternMismatch(pattern), name)
}

// PatternMismatch words the refusal, naming the pattern as it was written.
func PatternMismatch(pattern *regexp.Regexp) string {
	return "String should match pattern '" + pattern.String() + "'"
}
