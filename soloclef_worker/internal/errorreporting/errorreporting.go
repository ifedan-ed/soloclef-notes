// Package errorreporting sets up a worker process's log, and with error
// reports switched on, sends every line it logs at ERROR to the collector
// (soloclef_errorreports/servererrors). The worker and the indexer each call
// Start first thing, under their own settings' prefix.
package errorreporting

import (
	"log/slog"
	"os"

	"git.danvics.com/danvics/soloclef/soloclef_errorreports/servererrors"
)

// Start reads <prefix>ERROR_REPORTS_* and makes the process's default
// logger: text lines on standard error, and a report for each ERROR line
// while reports are on. The returned reporter is nil while they are off;
// Flush it (nil-safe) on the way out, so the error that stopped the process
// is sent.
//
// The log is a handler of its own (slog.NewTextHandler), whether reports are
// on or off, so the lines read the same either way. Wrapping the standard
// library's default handler instead would deadlock: it writes through the
// log package, which slog.SetDefault points back at the new default.
func Start(env func(string) string, prefix, component string) (*servererrors.Reporter, error) {
	settings, err := servererrors.LoadSettings(env, prefix)
	if err != nil {
		return nil, err
	}
	reporter, err := servererrors.New(settings, component)
	if err != nil {
		return nil, err
	}
	slog.SetDefault(slog.New(servererrors.LogHandler(slog.NewTextHandler(os.Stderr, nil), reporter)))
	return reporter, nil
}
