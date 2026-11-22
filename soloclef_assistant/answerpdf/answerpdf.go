// Package answerpdf typesets one chat answer as a PDF: the question as its
// title, the date, the answer with its headings, lists, tables, code and
// maths, and the sources its citations point at as a numbered list at the
// end.
//
// The typesetting is the one Studio documents already get: pandoc and
// LibreOffice in the sandbox image (docker/sandbox/Dockerfile), run in the
// thread's own sandbox. pandoc reads the answer's Markdown, maths included,
// into a Word document in this package's styles (reference/), and
// LibreOffice draws that as PDF, its maths as real formulas. No other
// engine is added: the API has no LibreOffice of its own, and a second copy
// of it in the API's image would be a second thing to keep up to date.
//
// The steps are separate so each is tested on its own:
//
//   - Number reads the answer's text parts and turns its citation markers
//     into the numbers the reader saw on the chips (numbering.go);
//   - Sources names the numbered sources, given the titles of the passages
//     the caller owns (sources.go);
//   - Compose writes the Markdown and the metadata pandoc reads
//     (compose.go), with the answer's Markdown tidied the way the chat tidies
//     it before drawing it (markdown.go);
//   - Render runs pandoc and LibreOffice in a sandbox (render.go).
package answerpdf
