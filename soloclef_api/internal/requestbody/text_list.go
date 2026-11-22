package requestbody

import "strconv"

// TextList reads a list-of-text field whose default is an empty list.
//
// An absent field is the default; a value that is not a list is refused once;
// and an item that is not a string is refused under its own index, which
// is reported as a further element of the location path — the string "0",
// not the number, because the envelope renders every part of a location as
// text.
func (m *Model) TextList(name string) []string {
	value, present := m.body.Get(name)
	if !present {
		return []string{}
	}
	items, isList := value.([]any)
	if !isList {
		m.reject(NotAList, name)
		return []string{}
	}

	texts := make([]string, 0, len(items))
	for index, item := range items {
		text, isText := item.(string)
		if !isText {
			m.reject(NotAString, name, itemIndex(index))
			continue
		}
		texts = append(texts, text)
	}
	return texts
}

// itemIndex is an item's position in a location path: the string "0", not
// the number, because the envelope renders every part of a location as text.
func itemIndex(index int) string {
	return strconv.Itoa(index)
}
