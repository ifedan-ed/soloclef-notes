// Package markdownmemory serves the markdown document the chat keeps about a
// signed-in account: one memory per account, in "user".memory_md.
//
//	GET  /api/v1/users/me/memory
//	PUT  /api/v1/users/me/memory
//	POST /api/v1/users/me/memory/reset
//
// The routes owe nothing outside that column, and no model is reached: the
// save pipeline here is the validation and the re-render only.
//
// A write *rewrites* what it is given. Two saves share one parser and
// renderer. The assistant's (Save, called by the chat's memory tool) strips
// a preamble and refuses a document that is too long or has no heading; a
// person's (SaveWrittenByPerson, called by these routes) accepts any text
// and keeps what stands outside a heading under "## Notes". Both re-render
// the document through one parser, which normalises a legacy bullet and an
// ISO week date into a plain date. So the bytes a client gets back are the
// parser's, and the parser rests on three rules wider than Go's standard
// library: the whitespace set, the line boundaries, and the acceptance of a
// week date. Each is in its own file beside this one (memory_text.go,
// isodate.go), with the vectors that pin it.
package markdownmemory

// The document's size limits, which the response carries on every route.
const (
	SoftLimit = 18_000
	HardLimit = 25_000
)
