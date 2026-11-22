// Package redact takes out of an error report's text what must never reach
// the collector, wherever it turns up: an error message that quotes a URL,
// a stack frame's address, a log line's attribute.
//
// A report names no person and carries no secret. Most of that is kept out
// by what the senders put in at all; this is the net under them, run over
// every string that leaves, because an upstream library's message can quote
// anything.
package redact

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

var (
	// A URL or an absolute path followed by a query string: the path stays,
	// the query (search words, sign-in codes, signatures) goes.
	queryPattern = regexp.MustCompile(`((?:https?://|/)[^\s'"<>?]*)\?[^\s'"<>]*`)
	emailPattern = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	// A personal access key (principal.TokenPrefix) opens an account.
	accessKeyPattern = regexp.MustCompile(`\bsc_pat_[A-Za-z0-9_-]+`)
	// A JSON Web Token: the session tokens are these.
	jwtPattern    = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]*\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*`)
	bearerPattern = regexp.MustCompile(`(?i)\b(bearer\s+)[^\s'",]+`)
	// A run of URL-safe characters long enough to be a random token: share
	// links, media links and the app's hand-off codes are base64url of 18
	// to 48 random bytes, and they sit in paths. tokenLike below decides.
	runPattern = regexp.MustCompile(`[A-Za-z0-9_-]{20,}`)
)

// Text is s without anything a report may not carry.
func Text(s string) string {
	s = queryPattern.ReplaceAllString(s, "$1?…")
	s = emailPattern.ReplaceAllString(s, "[email]")
	s = accessKeyPattern.ReplaceAllString(s, "sc_pat_…")
	s = jwtPattern.ReplaceAllString(s, "[token]")
	s = bearerPattern.ReplaceAllString(s, "${1}…")
	return runPattern.ReplaceAllStringFunc(s, func(run string) string {
		if tokenLike(run) {
			return "[token]"
		}
		return run
	})
}

// tokenLike says whether a run of URL-safe characters is a random token
// rather than a word, an identifier or a build hash. Random base64url of 20
// characters or more holds an upper-case letter, a lower-case letter and a
// digit all but always; a bundler's chunk hash (lower-case hex), a route
// ("notebook-research-results") and most identifiers do not, so stack frames
// keep their file names.
func tokenLike(run string) bool {
	var upper, lower, digit bool
	for _, r := range run {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	return upper && lower && digit
}

// URL is an address or a path as a report may hold it: no user, no query, no
// fragment, and no token in its path.
func URL(address string) string {
	if parsed, err := url.Parse(address); err == nil {
		parsed.User = nil
		parsed.RawQuery, parsed.ForceQuery = "", false
		parsed.Fragment, parsed.RawFragment = "", ""
		return Text(parsed.String())
	}
	if cut := strings.IndexAny(address, "?#"); cut >= 0 {
		address = address[:cut]
	}
	return Text(address)
}
