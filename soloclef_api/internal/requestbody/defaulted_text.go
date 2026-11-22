package requestbody

// TextOr reads a text field that carries a **default**, which is a third
// shape beside Text's required one and OptionalText's text-or-null.
//
// An agent permission rule's `pattern` is one: text of 1 to 255 characters,
// "*" when absent. Null is not one of its values, so the three inputs are
// three different answers and only the first is the default:
//
//	absent  -> the fallback, and no length check: a default is not
//	           validated
//	null    -> "Input should be a valid string", as for any text field
//	""      -> "String should have at least 1 character"
//
// Reading it as OptionalText would make an explicit null the fallback: a 201
// where a 422 is the answer.
func (m *Model) TextOr(name, fallback string, minLength, maxLength int) string {
	value, present := m.body.Get(name)
	if !present {
		return fallback
	}
	text, isText := value.(string)
	if !isText {
		m.reject(NotAString, name)
		return fallback
	}
	m.checkLength(name, text, minLength, maxLength)
	return text
}
