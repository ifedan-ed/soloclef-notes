// Package requestbody reads a request's JSON body against the shape a route
// declares, and reports what it cannot read as the 422 envelope's failures
// (internal/errorenvelope).
//
// A body can fail in many ways at once: a field that is missing, one of the
// wrong type, one too long, a list whose third item is a number. They are
// all reported together, in the shape's field order, each with its location
// path. So the failures are produced here and written there, exactly as a
// path parameter's are (internal/requestnumber).
//
// A body that is not JSON at all is refused by Middleware before the route
// runs: a 422 "JSON decode error" for a body that is not valid JSON, and a
// 400 for one that is not UTF-8 (ErrUndecodable and ErrNotUTF8). The 422 is
// located at the body and not at a byte offset; a client shows the message.
//
// The messages are fixed sentences the web app and the phone app show, and
// some match on (FieldRequired, JSONDecodeError), so they change only with
// the clients.
package requestbody

import "errors"

// ErrUndecodable is a body that is not JSON this package can read: a syntax
// error, data after the value, NaN, or an escape naming half of a surrogate
// pair (surrogate.go says why that one is refused).
var ErrUndecodable = errors.New("requestbody: the body is not valid JSON")

// ErrNotUTF8 is a body whose bytes are not UTF-8, so it is not text at all.
var ErrNotUTF8 = errors.New("requestbody: the body is not UTF-8")

// JSONDecodeError is the message a body that is not valid JSON is refused
// with. Clients match on it.
const JSONDecodeError = "JSON decode error"

// UnparseableBody is the sentence a body that is not UTF-8, or that did not
// arrive whole, is refused with in a 400.
const UnparseableBody = "There was an error parsing the body"

// The messages each kind of field failure is reported with.
const (
	// FieldRequired is reported for a field that is absent, and for a body that
	// is absent or JSON null, where the missing field is the model itself.
	FieldRequired = "Field required"
	// NotAnObject is the model-level message for a body that decoded to
	// something other than an object, and for one whose content type is not
	// read as JSON at all.
	NotAnObject = "Input should be a valid dictionary or object to extract fields from"
	// NotAString is reported for any text field whose value is not text,
	// including null: a number is not coerced to a string.
	NotAString = "Input should be a valid string"
	// NotAList is reported for a field typed list whose value is not one.
	NotAList = "Input should be a valid list"
	// NotABoolean is reported for a value of a type no bool can be read from.
	NotABoolean = "Input should be a valid boolean"
	// BooleanUnreadable is reported for a value of the right kind that still
	// names no truth: the integer 2, the word "maybe", the empty string.
	BooleanUnreadable = "Input should be a valid boolean, unable to interpret input"
	// NotAnInteger is reported for a value of a type no int can be read from,
	// null among them.
	NotAnInteger = "Input should be a valid integer"
	// IntegerUnreadable is reported for a string that names no integer.
	IntegerUnreadable = "Input should be a valid integer, unable to parse string as an integer"
	// IntegerFractional is reported for a JSON number with a fraction.
	IntegerFractional = "Input should be a valid integer, got a number with a fractional part"
	// IntegerTooLarge is reported for a float no int64 can hold, which — unlike
	// an integer of the same size — is a refusal rather than a 500.
	IntegerTooLarge = "Unable to parse input string as an integer, exceeded maximum size"
	// NotFinite is reported for a float that is NaN or an infinity.
	NotFinite = "Input should be a finite number"
	// NotADictionary is reported for a *field* typed dict whose value is not
	// one. It is not NotAnObject, which is the model-level message.
	NotADictionary = "Input should be a valid dictionary"
)

// BodyRoot is the first element of every failure's location path for a body
// field. The envelope drops it from the message it builds and keeps it in
// error.fields, which is why it is part of the location rather than added
// there.
const BodyRoot = "body"
