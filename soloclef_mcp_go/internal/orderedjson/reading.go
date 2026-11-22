package orderedjson

// The readers here are how the tool renderers read a backend reply: a missing
// member takes the fallback, and a present one is printed whatever its kind.
// A null title prints as "None" and a number as the number; that is the
// pinned text of the tool results (see the package comment), so a reader does
// not second-guess the reply's types.

// Text is the member printed with Display, or the fallback when the member is
// absent.
func Text(value Value, key, fallback string) string {
	member, present := value.Lookup(key)
	if !present {
		return fallback
	}
	return Display(member)
}

// Display prints a value for a person or a model: a string as it stands,
// anything else in the notation of Of.
func Display(value Value) string {
	if value.Kind == String {
		return value.String
	}
	return Of(value)
}

// Truthy says whether a member is worth printing: a non-empty string or
// container, a non-zero number, or true. Null is never truthy.
func Truthy(value Value) bool {
	switch value.Kind {
	case Null:
		return false
	case Bool:
		return value.Bool
	case Int:
		return value.Int != 0
	case Float:
		return value.Float != 0
	case String:
		return value.String != ""
	case Array:
		return len(value.Array) > 0
	case Object:
		return len(value.Members) > 0
	}
	return false
}

// TruthyText is the member printed with Display when it is present and
// truthy, and otherwise nothing, for an optional line of a rendering.
func TruthyText(value Value, key string) string {
	member, present := value.Lookup(key)
	if !present || !Truthy(member) {
		return ""
	}
	return Display(member)
}

// Number is the member read as an integer (a float is truncated), or the
// fallback when it is absent or not a number.
func Number(value Value, key string, fallback int) int {
	member, present := value.Lookup(key)
	if !present {
		return fallback
	}
	switch member.Kind {
	case Int:
		return int(member.Int)
	case Float:
		return int(member.Float)
	default:
		return fallback
	}
}

// Decimal is the member read as a float, or the fallback when it is absent or
// not a number, for a score printed with a fixed number of places.
func Decimal(value Value, key string, fallback float64) float64 {
	member, present := value.Lookup(key)
	if !present {
		return fallback
	}
	switch member.Kind {
	case Int:
		return float64(member.Int)
	case Float:
		return member.Float
	default:
		return fallback
	}
}

// Members is the member read as an array; nil when absent or not an array.
func Members(value Value, key string) []Value {
	member, present := value.Lookup(key)
	if !present || member.Kind != Array {
		return nil
	}
	return member.Array
}
