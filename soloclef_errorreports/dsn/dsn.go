// Package dsn reads a collector's DSN (https://KEY@HOST/PROJECT) with the
// Sentry SDK's own parser, so a DSN a process starts with is one both the
// reporter and the relay can use.
package dsn

import (
	"errors"
	"os"
	"strings"

	"github.com/getsentry/sentry-go"
)

// Project is where one DSN's reports go.
type Project struct {
	// EnvelopeURL is the project's envelope endpoint (/api/<id>/envelope/).
	EnvelopeURL string
	// PublicKey is the key a report is sent with, in its X-Sentry-Auth
	// header (never in the URL, so it is in no access log).
	PublicKey string
}

// ErrNotADSN is the only error Parse returns: the parser's own can quote the
// value, and the key in it is a secret.
var ErrNotADSN = errors.New("not a DSN (https://KEY@HOST/PROJECT, as the collector shows it)")

// Parse reads a DSN.
func Parse(value string) (Project, error) {
	parsed, err := sentry.NewDsn(value)
	if err != nil {
		return Project{}, ErrNotADSN
	}
	return Project{EnvelopeURL: parsed.GetAPIURL().String(), PublicKey: parsed.GetPublicKey()}, nil
}

// ReadFile returns the DSN a file holds, or what is wrong with it in words
// that finish "<setting> names <path>, which ...". A DSN is given as a file
// so that `docker inspect` does not print its key; for the same reason the
// value never appears in the problem.
func ReadFile(path string) (value, problem string) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", "cannot be read"
	}
	value = strings.TrimSpace(string(content))
	if value == "" {
		return "", "is empty"
	}
	if _, err := Parse(value); err != nil {
		return "", "does not hold a DSN (https://KEY@HOST/PROJECT, as the collector shows it)"
	}
	return value, ""
}
