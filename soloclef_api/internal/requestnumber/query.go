package requestnumber

import "net/url"

// QueryValue is the value a query parameter carries, and whether it was named
// at all — which for a parameter with a default is the difference between the
// default and a 422.
//
// A query string may name a parameter twice, and a parameter typed as a
// single value then takes one of the two: here the **last** value wins, so
// `?hours=1&hours=2` is 2. `url.Values.Get` returns the first, which is why
// every route reads its query through this one function: two helpers for one
// rule would answer about two different rows for one request.
//
// Nothing here coerces: a value that is not a whole number is still Parse's
// 422, in the same words.
func QueryValue(query url.Values, name string) (string, bool) {
	values, named := query[name]
	if !named || len(values) == 0 {
		return "", false
	}
	return values[len(values)-1], true
}
