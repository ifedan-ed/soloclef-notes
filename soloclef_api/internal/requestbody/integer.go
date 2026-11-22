package requestbody

import (
	"math"
	"strconv"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestnumber"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// Number reads a required integer field with lax coercion, which is not a
// type assertion and not the same rule as a query parameter's — though it
// shares the string branch with it (internal/requestnumber).
//
// The branches, for an integer field of POST /api/v1/logs:
//
//	1, "1", " 1 ", "1_000", "1.0", 1.0, 1e18, true, false -> read
//	1.5                  -> "…got a number with a fractional part"
//	1e19                 -> "Unable to parse input string as an integer, exceeded maximum size"
//	1e400                -> "Input should be a finite number"
//	"abc", ""            -> "…unable to parse string as an integer"
//	null, [], {}         -> "Input should be a valid integer"
//	99999999999999999999 -> read, and the query then fails: a 500, not a 422
//
// A whole number too wide for a column is recorded as out of range rather
// than as a validation failure, because the route answers it after the body
// has validated.
func (m *Model) Number(name string) int64 {
	value, present := m.body.Get(name)
	if !present {
		m.reject(FieldRequired, name)
		return 0
	}
	return m.numberAt(value, []string{name})
}

// numberAt is the coercion above applied at one location, which is a field's
// own name for a scalar and the field plus an index for an item of a list
// (NumberList). The rules are the field's; only where a failure is reported
// differs.
func (m *Model) numberAt(value any, path []string) int64 {
	switch typed := value.(type) {
	case bool:
		// A JSON boolean is read as an integer in lax mode, so an id of
		// `true` is id 1.
		if typed {
			return 1
		}
		return 0
	case wirejson.RawInt:
		return m.wholeNumber(string(typed))
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			m.reject(NotFinite, path...)
			return 0
		}
		if typed != math.Trunc(typed) {
			m.reject(IntegerFractional, path...)
			return 0
		}
		if typed >= math.MaxInt64 || typed <= math.MinInt64 {
			m.reject(IntegerTooLarge, path...)
			return 0
		}
		return int64(typed)
	case string:
		digits, readable := requestnumber.WholeNumber(typed)
		if !readable {
			m.reject(IntegerUnreadable, path...)
			return 0
		}
		return m.wholeNumber(digits)
	default:
		m.reject(NotAnInteger, path...)
		return 0
	}
}

// wholeNumber holds the one case that is not a refusal: a whole number of any
// width is read, so a value too wide for a column is the query's failure and
// the route's sanitised 500.
func (m *Model) wholeNumber(digits string) int64 {
	value, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		m.outOfRange = true
		return 0
	}
	return value
}
