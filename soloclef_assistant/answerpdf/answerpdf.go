// Package answerpdf typesets one chat answer as a PDF: the question as its
// title, the date, the answer with its headings, lists, tables, code,
// footnotes and maths, the figures and tables its cards drew, in place, and
// the sources its citations point at as a numbered list at the end.
//
// The steps are separate so each is tested on its own:
//
//   - ReadAnswer reads a saved answer's parts: its texts, and what its cards
//     drew, a figure drawn again by the trusted code that drew it
//     (drawn.go);
//   - Number turns the citation markers of its texts into the numbers the
//     reader saw on the chips (numbering.go);
//   - Sources names the numbered sources, given the titles of the passages
//     the caller owns (sources.go);
//   - Compose writes the Typst document: the template (answer.typ), then
//     the answer, tidied the way the chat tidies it before drawing it
//     (markdown.go), parsed as GitHub's Markdown and written as Typst code
//     with every word of it a string (typst.go), its maths translated from
//     LaTeX (maths.go and the maths_* files beside it);
//   - Typesetter.Render runs Typst on it, bounded and shut off from files
//     and the network (render.go).
package answerpdf
