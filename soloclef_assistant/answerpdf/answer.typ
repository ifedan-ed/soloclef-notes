// How a chat answer looks as a PDF (soloclef_assistant/answerpdf).
//
// compose.go writes the document as this file followed by a few lines that
// call it: `#show: answer.with(...)` with the title and the date, the
// answer as Typst code, and `#answer-sources(...)`. Every word of the answer
// arrives as a string, never as markup, so nothing here has to guard
// against what an answer says. The file reads nothing from disk and
// imports nothing: the fonts are the ones the typesetter is given
// (render.go), and every face named below is among them.

// Colours: the chat's own greys, and its link blue.
#let ink = rgb("#1f2328")
#let heading-ink = rgb("#111827")
#let muted = rgb("#59636e")
#let quiet = rgb("#6e7781")
#let quote-ink = rgb("#4b5563")
#let rule-colour = rgb("#d0d7de")
#let shade = rgb("#f3f4f6")
#let code-ground = rgb("#f6f8fa")
#let code-edge = rgb("#e5e7eb")
#let link-colour = rgb("#0b57d0")

// Faces, each with the ones after it for the characters it lacks. Carlito
// is the body face (the open twin of Calibri, the face Studio's documents
// and decks are set in); Noto Sans CJK covers Chinese, Japanese and Korean;
// Noto Color Emoji the emoji, ahead of DejaVu Sans so a heart is red as on
// the screen; DejaVu Sans the rest (Arabic, Hebrew, Armenian, symbols).
#let body-fonts = ("Carlito", "Noto Sans CJK SC", "Noto Color Emoji", "DejaVu Sans")
#let code-fonts = ("DejaVu Sans Mono", "Noto Sans Mono CJK SC", "Noto Color Emoji", "DejaVu Sans")
// Latin Modern Math: TeX's own maths face, as the chat's KaTeX draws it.
#let maths-fonts = ("Latin Modern Math", "Carlito", "Noto Sans CJK SC", "Noto Color Emoji", "DejaVu Sans")
// Words inside a formula (\text, \textbf…): Latin Modern Roman, the text
// face Latin Modern Math is made to sit with and the one KaTeX's \text
// copies, with its bold and italic, which the maths face lacks.
#let maths-text-fonts = ("Latin Modern Roman", "Carlito", "Noto Sans CJK SC", "Noto Color Emoji", "DejaVu Sans")

// The page and the styles, applied to the whole document.
#let answer(title: "", date: "", year: 2026, month: 1, day: 1, body) = {
  set document(title: title, date: datetime(year: year, month: month, day: day))
  set page(
    paper: "a4",
    margin: 22mm,
    footer: context align(center, text(size: 9pt, fill: quiet, counter(page).display())),
  )
  set text(font: body-fonts, size: 11pt, fill: ink, lang: "en", region: "gb", hyphenate: false)
  set par(leading: 0.7em, spacing: 1.1em)

  // Maths: its own face, and displayed formulas with room around them.
  show math.equation: set text(font: maths-fonts)
  show math.equation.where(block: true): set block(above: 1em, below: 1em)
  // An inline formula is measured by its real height, so a line holding a
  // tall one (a fraction, a root over a fraction) grows to fit it. By
  // default Typst gives it the height of plain text, and a fraction in one
  // list item reaches into the next.
  show math.equation.where(block: false): set text(top-edge: "bounds", bottom-edge: "bounds")

  // Headings: bold and dark, a size a level, never numbered; space above
  // to set a section off, little below to keep it with its text.
  set heading(numbering: none)
  show heading: set text(fill: heading-ink, weight: "bold")
  show heading: set par(leading: 0.5em)
  show heading.where(level: 1): set text(size: 15pt)
  show heading.where(level: 1): set block(above: 1.6em, below: 0.75em)
  show heading.where(level: 2): set text(size: 13pt)
  show heading.where(level: 2): set block(above: 1.5em, below: 0.7em)
  show heading.where(level: 3): set text(size: 12pt)
  show heading.where(level: 3): set block(above: 1.35em, below: 0.65em)
  show heading.where(level: 4): set text(size: 11pt)
  show heading.where(level: 4): set block(above: 1.2em, below: 0.6em)
  show heading.where(level: 5): set text(size: 11pt, style: "italic")
  show heading.where(level: 5): set block(above: 1.2em, below: 0.6em)
  show heading.where(level: 6): set text(size: 11pt, style: "italic", weight: "regular", fill: quote-ink)
  show heading.where(level: 6): set block(above: 1.2em, below: 0.6em)

  // Lists: the chat's markers, the space of a paragraph around a list,
  // and a tight list's items close together.
  set list(marker: ([•], [◦], [▪]), indent: 0.45em, body-indent: 0.6em, spacing: 0.6em)
  set enum(numbering: "1.a.i.", indent: 0.45em, body-indent: 0.6em, spacing: 0.6em)
  show list.where(tight: false): set list(spacing: 1.1em)
  show enum.where(tight: false): set enum(spacing: 1.1em)

  // Links in the chat's blue; a citation is one too (answer-cite).
  show link: set text(fill: link-colour)

  // Code: a monospace face a size down, a block on a light ground.
  show raw: set text(font: code-fonts)
  // Inline code is highlighted rather than boxed, so a long span can
  // break across lines like any other words.
  show raw.where(block: false): it => highlight(
    fill: shade, extent: 1.5pt, radius: 2pt, top-edge: "ascender", bottom-edge: "descender",
    text(size: 9.5pt, it),
  )
  show raw.where(block: true): it => block(
    width: 100%, fill: code-ground, stroke: 0.6pt + code-edge, radius: 3pt,
    inset: (x: 8pt, y: 7pt), above: 1em, below: 1.1em,
    text(size: 9pt, it),
  )
  show raw.where(block: true): set par(leading: 0.5em)

  // A quotation: a rule down its left side, in a softer ink.
  show quote.where(block: true): it => block(
    stroke: (left: 2.25pt + rule-colour), inset: (left: 10pt, y: 2pt),
    above: 1em, below: 1em,
    text(fill: quote-ink, it.body),
  )

  // The title block: the question, the date, and a rule under them.
  block(below: 0.9em, text(size: 18pt, weight: "bold", fill: heading-ink, par(leading: 0.45em, title)))
  block(
    width: 100%, stroke: (bottom: 0.75pt + rule-colour), inset: (bottom: 9pt), below: 1.6em,
    text(size: 10pt, fill: muted, date),
  )
  body
}

// The whole question, when the title had to be cut: a quotation under it.
#let answer-question(question) = quote(block: true, question)

// A table: ruled cells, a shaded and bold header row, text a size down
// (two for a wide table, whose columns are narrow), words hyphenated so a
// long one breaks inside its cell rather than running into the next, and
// the header repeated at the top of every page a long table crosses.
#let answer-table(columns: 1, align: (left,), ..rows) = {
  set text(size: if columns > 8 { 8pt } else if columns > 6 { 9pt } else { 10pt }, hyphenate: true)
  set par(leading: 0.5em, spacing: 0.6em)
  show table.cell.where(y: 0): set text(weight: "bold")
  block(above: 1.1em, below: 1.2em, table(
    columns: columns,
    align: (x, y) => align.at(x) + top,
    stroke: 0.6pt + rule-colour,
    inset: (x: 6pt, y: 5pt),
    fill: (_, y) => if y == 0 { shade },
    ..rows,
  ))
}

// A task list's box, ticked or not.
#let answer-task(done) = box(
  width: 0.72em, height: 0.72em, baseline: 0.08em, stroke: 0.7pt + muted, radius: 1.5pt,
  inset: 0pt,
  if done { align(center + horizon, text(size: 0.65em, fill: ink, font: "DejaVu Sans", "✓")) },
) + h(0.35em)

// A list that is not inside another, with a paragraph's space around it.
#let answer-spaced(body) = block(above: 1.1em, below: 1.1em, body)

// A thematic break.
#let answer-rule() = block(above: 1.2em, below: 1.2em, line(length: 100%, stroke: 0.6pt + rule-colour))

// A citation: its number in brackets, linked to its source in the list.
#let answer-cite(n) = link(label("answer-source-" + str(n)), "[" + str(n) + "]")

// The functions maths calls (maths.go), each with its argument as maths.
// A framed formula (LaTeX's \boxed, \fbox).
#let boxed(body) = box(stroke: 0.6pt + ink, inset: (x: 3pt, y: 3pt), outset: (y: 1pt), math.equation(body))
// A formula on a coloured ground (\colorbox), framed too for \fcolorbox.
#let shaded(colour, body, framed: false) = box(
  fill: colour, stroke: if framed { 0.6pt + ink } else { none },
  inset: (x: 3pt, y: 3pt), outset: (y: 1pt), math.equation(body),
)
// Lines of maths aligned at their & (\begin{aligned}…): display maths in
// a box, in a one-cell matrix, which Typst centres on the maths' axis.
#let maligned(body) = math.mat(delim: none, box({
  set block(above: 0pt, below: 0pt)
  math.equation(block: true, numbering: none, body)
}))
// Coloured maths (\color, \textcolor).
#let mcolour(colour, body) = text(fill: colour, body)
// Maths at a size (\large…), as a factor of the text's.
#let msize(scale, body) = text(size: scale * 1em, body)
// The space of the maths, with nothing drawn (\phantom): of its width
// only (\hphantom), or of its height only (\vphantom).
#let phantom(body) = hide(body)
#let hphantom(body) = box(height: 0pt, hide(body))
#let vphantom(body) = box(width: 0pt, hide(body))
// Words in a formula in a face of their own (\textbf, \textit…).
#let mtext(body) = text(font: maths-text-fonts, body)
#let mtextbf(body) = text(font: maths-text-fonts, weight: "bold", body)
#let mtextit(body) = text(font: maths-text-fonts, style: "italic", body)
#let mtextbfit(body) = text(font: maths-text-fonts, weight: "bold", style: "italic", body)
#let mtextsf(body) = text(font: body-fonts, body)
#let mtexttt(body) = text(font: code-fonts, size: 0.9em, body)

// The sources the citations number, as a numbered list under a heading at
// the answer's own top level. Each entry is (name, address or none); an
// entry is labelled so its citations link to it.
#let answer-sources(level: 2, ..entries) = {
  heading(level: level, "Sources")
  enum(tight: false, spacing: 0.55em, ..entries.pos().enumerate(start: 1).map(((n, entry)) => {
    let (name, address) = entry
    [#metadata(n)#label("answer-source-" + str(n))]
    if address == none { name } else { link(address, name) }
  }))
}

// A figure the answer drew (draw_figure): its SVG, centred, with its title
// and caption drawn inside it, kept on one page.
#let answer-figure(path, width: 100%, alt: none) = block(
  width: 100%, above: 1.1em, below: 1.2em, breakable: false,
  align(center, image(path, width: width, alt: alt)),
)

// A line for a card the PDF names rather than draws (a page read, sources
// added, a saved deliverable).
#let answer-note(body) = block(above: 0.9em, below: 0.9em, text(size: 9.5pt, fill: muted, body))

// A comparison table the answer drew: its title above, the options across
// and the features down, a cell's mark as a tick, a cross or a wave and its
// tone as the cell's ground, in the figure's own light colours.
#let tone-ground = (good: rgb("#d9f0e2"), warn: rgb("#fbeecb"), bad: rgb("#f8d9d5"), accent: rgb("#fbe1dc"))
#let mark-glyph = (yes: ("✓", rgb("#1d8a4e")), no: ("✗", rgb("#c0392b")), partial: ("∿", rgb("#b87900")))
#let answer-cell(words, mark: none, tone: none) = table.cell(
  fill: if tone == none { none } else { tone-ground.at(tone) },
  {
    if mark != none {
      let (glyph, colour) = mark-glyph.at(mark)
      text(font: "DejaVu Sans", fill: colour, weight: "bold", glyph)
      if words != "" { h(0.35em) }
    }
    words
  },
)
#let answer-comparison(title: "", caption: "", columns: 2, ..cells) = {
  set text(size: 10pt)
  set par(leading: 0.5em, spacing: 0.6em)
  block(above: 1.1em, below: 1.2em, {
    if title != "" { block(below: 0.6em, text(size: 10.5pt, weight: "bold", fill: heading-ink, title)) }
    show table.cell.where(y: 0): set text(weight: "bold")
    show table.cell.where(x: 0): set text(weight: "bold")
    table(
      columns: (auto,) + (1fr,) * (columns - 1),
      align: left + top,
      stroke: 0.6pt + rule-colour,
      inset: (x: 6pt, y: 5pt),
      fill: (x, y) => if y == 0 or x == 0 { shade },
      ..cells,
    )
    if caption != "" { block(above: 0.6em, text(size: 9pt, fill: muted, caption)) }
  })
}

// A paragraph or a heading in a script written right to left, set from the
// right (typst.go, rightToLeft).
#let answer-rtl(body) = {
  set text(dir: rtl)
  body
}

// A picture the answer shows by its address: named, never fetched. Its
// description, then where it is, linked when that is a web address.
#let answer-image(address, words) = {
  let named = if words == [] or words == "" { "Image" } else { words }
  text(fill: muted, {
    "["
    named
    if address != none {
      " · "
      link(address, text(fill: link-colour, address.split("/").at(2, default: address)))
    }
    "]"
  })
}

// Keys and code an answer wrote as HTML (<kbd>, <code>), as inline code.
#let answer-kbd(body) = highlight(
  fill: shade, extent: 1.5pt, radius: 2pt, top-edge: "ascender", bottom-edge: "descender",
  text(font: code-fonts, size: 9.5pt, body),
)

// <small>.
#let answer-small(body) = text(size: 0.85em, body)
