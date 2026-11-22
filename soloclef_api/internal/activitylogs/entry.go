package activitylogs

import (
	"errors"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// errNotAMapping is a log_metadata column holding something other than an
// object. The answer's `log_metadata` is an object or null, so such a row
// is a 500 rather than an answer of a shape clients do not expect.
var errNotAMapping = errors.New("activitylogs: log_metadata is not an object")

// Build renders one log, in the key order clients have always been sent:
// created_at and id first, then the entry's five own fields.
//
// The datetime ends in "Z", as the single-log answers have always written it.
func Build(entry Entry) (*wirejson.Object, error) {
	metadata, err := readMetadata(entry.Metadata)
	if err != nil {
		return nil, err
	}

	rendered := wirejson.NewObject()
	rendered.Set("created_at", wirejson.DateTimeZ(entry.CreatedAt))
	rendered.Set("id", entry.ID)
	rendered.Set("level", entry.Level)
	rendered.Set("status", entry.Status)
	rendered.Set("message", entry.Message)
	rendered.Set("source", textOrNil(entry.Source))
	rendered.Set("log_metadata", metadata)
	return rendered, nil
}

// readMetadata reads the json column for the answer. A SQL NULL is null;
// anything that is not an object is an error rather than a guess.
func readMetadata(stored []byte) (any, error) {
	if len(stored) == 0 {
		return nil, nil
	}
	value, err := wirejson.Decode(stored)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, nil
	}
	object, isObject := value.(*wirejson.Object)
	if !isObject {
		return nil, errNotAMapping
	}
	// A float inside the column is written in its shortest form here
	// (internal/wirejson.DecimalFloat). The log summary beside these
	// routes renders the same column with the other float spelling; each
	// keeps the one its clients have always read.
	return wirejson.DecimalFloats(object), nil
}

func textOrNil(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

// marshal is the one place this slice renders a body to bytes, so the routes
// and the test cannot drift into two renderings.
func marshal(rendered *wirejson.Object) (string, error) {
	body, err := wirejson.Marshal(rendered)
	if err != nil {
		return "", err
	}
	return string(body), nil
}
