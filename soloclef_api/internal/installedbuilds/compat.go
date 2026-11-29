package installedbuilds

import (
	"fmt"
	"strings"
)

// An Answer is server code kept only because an installed build needs it:
// a route the current apps no longer call, a response field they no longer
// read, a query value they no longer send. Every one is listed here, and
// every file that holds one carries the line
//
//	// installed-builds: <ID>
//
// beside it. compat_test.go holds the two together: each answer is needed
// by at least one snapshot (Needs), and each marker in the server's source
// names an answer listed here. So when a snapshot is removed, the test names
// every answer no build needs any more and every place to delete it from;
// nothing lingers, and nothing is kept without saying for whom.
type Answer struct {
	// ID is the marker's name.
	ID string
	// Needs is what a build must do for the answer to be needed; it is
	// needed while any snapshot does any one of them.
	Needs []Need
	// Why is what breaks on a phone without it.
	Why string
	// Code is the files that hold it, relative to soloclef_api.
	Code []string
}

// A Need is one thing an installed build does that an Answer serves. Set
// exactly one of Field and Query, or neither for the route itself.
type Need struct {
	// Operation is "METHOD /path", as calls.json names it.
	Operation string
	// Field is a response field the build requires, by its dotted path in
	// the snapshot's success answer ("announcements"; a list's items are
	// stepped into).
	Field string
	// Query is a query parameter and the value the build sends in it:
	// {"category", "announcements"}.
	Query [2]string
}

func (n Need) String() string {
	switch {
	case n.Field != "":
		return fmt.Sprintf("%s reading %q", n.Operation, n.Field)
	case n.Query[0] != "":
		return fmt.Sprintf("%s?%s=%s", n.Operation, n.Query[0], n.Query[1])
	}
	return n.Operation
}

// Answers is every compatibility answer the server holds today.
var Answers = []Answer{
	{
		ID: "folders-created-by-id",
		Needs: []Need{
			{Operation: "GET /api/v1/folders", Field: "created_by_id"},
			{Operation: "POST /api/v1/folders", Field: "created_by_id"},
		},
		Why: "1.2.0 checks every answer against its openapi.json, which requires created_by_id (nullable) on a " +
			"folder, and refuses the answer without it: Add sources' Library, the automation builder's folders, and " +
			"every folder create, rename and move. It is always null, so no answer names an account.",
		Code: []string{"internal/folders/render.go"},
	},
}

// A Retirement is a call an installed build makes that the server, on
// purpose, no longer serves: the build gets Status (the router's 404, its 405
// for a method on a path that serves another, or the gate's 401 for a link
// page asked without a credential), and Why says what
// the build does with it and why that is right. It is the one other way a
// call may go unserved; anything not listed here or answered above is a
// broken phone (cmd/api's TestEveryRouteAnInstalledBuildCallsIsServed).
type Retirement struct {
	Operation string
	Status    int
	Why       string
}

// Retired is every call an installed build makes that is answered without
// a route by decision. Each is still made by a snapshot (compat_test.go),
// and its contract case expects Status. None today.
var Retired = []Retirement{}

// NeededBy says which builds make a retired call, by Label.
func (r Retirement) NeededBy(builds []Build) []string {
	return Answer{Needs: []Need{{Operation: r.Operation}}}.NeededBy(builds)
}

// IsRetired says whether an operation is a listed retirement.
func IsRetired(operation string) (Retirement, bool) {
	for _, retired := range Retired {
		if sameOperation(retired.Operation, operation) {
			return retired, true
		}
	}
	return Retirement{}, false
}

// NeededBy says which builds need an answer, by Label.
func (a Answer) NeededBy(builds []Build) []string {
	var out []string
	for _, build := range builds {
		for _, need := range a.Needs {
			if build.does(need) {
				out = append(out, build.Label())
				break
			}
		}
	}
	return out
}

func (b Build) does(need Need) bool {
	for _, call := range b.Calls {
		if !sameOperation(call.Operation(), need.Operation) {
			continue
		}
		switch {
		case need.Field != "":
			return b.RequiresField(call, need.Field)
		case need.Query[0] != "":
			values, sent := call.Query[need.Query[0]]
			if !sent {
				return false
			}
			for _, value := range values {
				if value == need.Query[1] {
					return true
				}
			}
			return false
		}
		return true
	}
	return false
}

// sameOperation compares two "METHOD /path" names with the parameters'
// names ignored: the app's snapshot and the server may call {token}
// {share_token}.
func sameOperation(a, b string) bool { return Shape(a) == Shape(b) }

// Shape is an operation with every path parameter written as {}.
func Shape(operation string) string {
	var out strings.Builder
	depth := 0
	for _, r := range operation {
		switch {
		case r == '{':
			depth++
			if depth == 1 {
				out.WriteString("{}")
			}
		case r == '}':
			depth--
		case depth == 0:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// Marker is the comment that ties a file to an answer.
func Marker(id string) string { return "installed-builds: " + id }
