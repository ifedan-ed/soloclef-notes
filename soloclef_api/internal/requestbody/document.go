package requestbody

import (
	"mime"
	"strings"
	"unicode/utf8"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// Decode reads the body as the object a route's fields are read from.
//
// It returns either the object, or the one model-level failure reported
// instead, or ErrNotUTF8 or ErrUndecodable for a body that is not JSON at all
// (see the package comment).
func Decode(contentType string, body []byte) (*wirejson.Object, *errorenvelope.Failure, error) {
	// The empty body is tested FIRST, before the media type. An absent body
	// is the model being absent -- "Field required" -- whatever the
	// Content-Type says: an empty body with application/json, with text/plain
	// and with no Content-Type header at all all answer "Field required".
	//
	// Testing the media type first would make an empty body with a non-JSON
	// Content-Type answer NotAnObject, the complaint reserved for a body that
	// is present and is not a mapping, on every route of the API that takes a
	// required body (document_order_test.go).
	if len(body) == 0 {
		return nil, modelFailure(FieldRequired), nil
	}
	if !readsAsJSON(contentType) {
		// The body is read as JSON only for these media types; any other is
		// the model-level refusal rather than a complaint about the header.
		// This is reached only for a body that is actually there: "hi" as
		// text/plain is NotAnObject.
		return nil, modelFailure(NotAnObject), nil
	}
	if !utf8.Valid(body) {
		return nil, nil, ErrNotUTF8
	}
	if carriesUnpairedSurrogate(body) {
		return nil, nil, ErrUndecodable
	}

	value, err := wirejson.Decode(body)
	if err != nil {
		return nil, nil, ErrUndecodable
	}
	if value == nil {
		// An explicit JSON null is the model being absent, not a bad mapping.
		return nil, modelFailure(FieldRequired), nil
	}
	object, isObject := value.(*wirejson.Object)
	if !isObject {
		return nil, modelFailure(NotAnObject), nil
	}
	return object, nil, nil
}

// readsAsJSON is the media-type test applied before parsing a body as
// JSON: the type itself, or any type whose subtype ends in +json. Parameters
// such as charset are ignored, and a request with no content type at all is not
// one of them.
func readsAsJSON(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return media == "application/json" || strings.HasSuffix(media, "+json")
}

func modelFailure(message string) *errorenvelope.Failure {
	return &errorenvelope.Failure{Location: []string{BodyRoot}, Message: message}
}
