package toolschema

import (
	"fmt"
	"strings"
)

// Refusals are written in pydantic's ValidationError format: a count line, then
// per fault the field path, the sentence, the bracketed type, value and value
// type, and a documentation link. Models have read a great many of these and
// correct a call from one reliably, and the sentences are pinned surface
// (internal/toolmanifest/testdata/argument_refusals.json).
//
// pydanticVersion is the version in every refusal's documentation link, so the
// link leads to the page that explains that fault type.
const pydanticVersion = "2.13"

// Fault is one rejected parameter, in the terms of that format.
type Fault struct {
	// Location is the field path, e.g. "start_urls" or "start_urls.0".
	Location string
	// Message is the sentence put first, e.g. "Field required".
	Message string
	// Type is the machine name for the fault, e.g. "int_parsing"; it is
	// printed twice, in the bracket and in the documentation link.
	Type string
	// InputValue is the offending value in literal notation
	// (orderedjson.Truncated), already truncated.
	InputValue string
	// InputType is the offending value's type name (orderedjson.TypeName).
	InputType string
}

// ValidationReport is every fault found in one call's arguments.
//
// Report() prints it in the format described at the top of this file.
type ValidationReport struct {
	ArgumentsTitle string
	Faults         []Fault
}

func (r *ValidationReport) Error() string { return r.Report() }

// Report renders the refusal in the ValidationError format.
func (r *ValidationReport) Report() string {
	noun := "validation errors"
	if len(r.Faults) == 1 {
		noun = "validation error"
	}
	lines := []string{fmt.Sprintf("%d %s for %s", len(r.Faults), noun, r.ArgumentsTitle)}
	for _, fault := range r.Faults {
		lines = append(lines,
			fault.Location,
			fmt.Sprintf("  %s [type=%s, input_value=%s, input_type=%s]",
				fault.Message, fault.Type, fault.InputValue, fault.InputType),
			fmt.Sprintf("    For further information visit https://errors.pydantic.dev/%s/v/%s",
				pydanticVersion, fault.Type),
		)
	}
	return strings.Join(lines, "\n")
}

// choiceList renders a choice parameter's members as the format lists them: comma
// separated, with "or" before the last.
func choiceList(choices []string) string {
	quoted := make([]string, 0, len(choices))
	for _, choice := range choices {
		quoted = append(quoted, "'"+choice+"'")
	}
	switch len(quoted) {
	case 0:
		return ""
	case 1:
		return quoted[0]
	default:
		return strings.Join(quoted[:len(quoted)-1], ", ") + " or " + quoted[len(quoted)-1]
	}
}

// plural returns the noun with an "s" unless the count is one, which is how
// The format writes "1 character" and "2 characters".
func plural(noun string, count int) string {
	if count == 1 {
		return noun
	}
	return noun + "s"
}
