// Error reports, shared by every Go process that sends them.
//
// Reports go to a Sentry-compatible collector (GlitchTip, Sentry). The API,
// the worker and the indexer all report their own errors, and the API also
// relays the website's and the app's, so what a report may carry is decided
// here, once:
//
//   - redact: what must never leave in a report's text (queries, addresses,
//     tokens), for the processes' own reports and the relayed ones alike
//   - servererrors: a process's own errors, taken from its log (every line
//     at ERROR becomes a report), and its settings
module git.danvics.com/danvics/soloclef/soloclef_errorreports

go 1.25.0

require github.com/getsentry/sentry-go v0.45.1

require (
	golang.org/x/sys v0.18.0 // indirect
	golang.org/x/text v0.14.0 // indirect
)
