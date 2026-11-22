package requestbody

import "git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"

// MaybeMapping is an object-or-null field of a body.
type MaybeMapping struct {
	Present bool
	// Value is nil for an explicit null, and a non-nil object otherwise —
	// including an empty one, which is a different write.
	Value *wirejson.Object
}

// MaybeMapping reads an object-or-null field; absent is nothing.
//
// Its refusal is not the model-level one: a field typed dict is "Input should
// be a valid dictionary", while a *body* that is not an object is "Input should
// be a valid dictionary or object to extract fields from".
func (m *Model) MaybeMapping(name string) MaybeMapping {
	value, present := m.body.Get(name)
	if !present {
		return MaybeMapping{}
	}
	if value == nil {
		return MaybeMapping{Present: true}
	}
	object, isObject := value.(*wirejson.Object)
	if !isObject {
		m.reject(NotADictionary, name)
		return MaybeMapping{Present: true}
	}
	return MaybeMapping{Present: true, Value: object}
}
