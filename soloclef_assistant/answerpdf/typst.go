package answerpdf

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// The answer's Markdown becomes Typst code here, from goldmark's parse of
// it: GitHub's Markdown, as the chat reads it (remark-gfm), with tables,
// strikethrough, task lists, footnotes and bare links.
//
// Every word of the answer is written as a Typst string literal
// (typstString) and every piece of structure as a call this file chose
// (heading, list, table, raw...). The answer is never written as Typst
// markup, so nothing in it, "#", "@", "<", "$", "`" or "*", is read by
// Typst as anything but the characters it is: an answer cannot run code,
// read a file, or change how the document looks. Maths is the one place
// the answer shapes Typst markup, and maths.go writes that from tables of
// its own in the same spirit.

// markdown is the parser: GitHub's dialect, with nothing else on. Raw HTML
// is parsed so that it can be read as words (writeInline, htmlText): the
// chat shows a tag as its characters, which in print reads as noise, so
// the few inline tags models write for their meaning (<br>, <sup>, <sub>,
// <b>, <i>…) are set as what they mean and every other tag is left out,
// its words kept.
var markdown = goldmark.New(goldmark.WithExtensions(
	extension.Table, extension.Strikethrough, extension.TaskList, extension.Linkify, extension.Footnote,
))

// blockDepth bounds how deep lists and quotations nest in the output. A
// real answer nests three or four levels; a hostile one (">>>>>>…" ten
// thousand times) would otherwise make Typst code nested past what Typst
// parses. Deeper content is printed as plain text at that depth.
const blockDepth = 24

// The private-use characters an answer's maths and citations are marked
// with before the parse (Number, extractMaths). The answer's own copies of
// them are removed first (stripMarks), so every one in the parsed text is
// a mark this package put there.
const (
	citeOpen  = ''
	citeClose = ''
	mathOpen  = ''
	mathClose = ''
)

// stripMarks removes the private-use characters the marks are made of.
func stripMarks(text string) string {
	if !strings.ContainsAny(text, "") {
		return text
	}
	return strings.Map(func(r rune) rune {
		if r >= citeOpen && r <= mathClose {
			return -1
		}
		return r
	}, text)
}

// formula is one formula of the answer, taken out before the parse.
type formula struct {
	latex   string
	display bool
	// source is how the answer wrote it, put back where maths cannot be
	// drawn (a link's address).
	source string
}

// typstWriter writes one answer's body as Typst code.
type typstWriter struct {
	source   []byte
	formulas []formula
	// sources is how many sources the document lists: a citation number
	// beyond it is printed as text, never as a link to a missing entry.
	sources int
	// part is the text part's number in the answer, so that the labels of
	// its footnotes are unique in the document.
	part int
	// footnotes are the part's footnote definitions by index, and noted
	// the ones already set: a second reference points at the first.
	footnotes map[int]*extast.Footnote
	noted     map[int]bool
	out       strings.Builder
	depth     int
}

// typstString is text as a Typst string literal: exactly the characters
// given, whatever they are. Only the backslash and the quote have a
// meaning inside one, and both are escaped; control characters are
// written as escapes so the literal stays on one line; invalid UTF-8
// becomes U+FFFD, which Typst would refuse to read otherwise.
func typstString(text string) string {
	var b strings.Builder
	b.Grow(len(text) + 2)
	b.WriteByte('"')
	for _, r := range strings.ToValidUTF8(text, "�") {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '"':
			b.WriteString(`\"`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			b.WriteString(`\u{` + strconv.FormatInt(int64(r), 16) + `}`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// writeBody writes the answer's blocks.
func (w *typstWriter) writeBody(doc ast.Node) {
	w.footnotes, w.noted = map[int]*extast.Footnote{}, map[int]bool{}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if f, ok := n.(*extast.Footnote); ok && entering {
			w.footnotes[f.Index] = f
		}
		return ast.WalkContinue, nil
	})
	w.writeBlocks(doc)
}

// writeBlocks writes the blocks under n with a paragraph break between
// each two. Without it Typst would set a tight list straight after a
// paragraph as part of that paragraph, with no space above it.
func (w *typstWriter) writeBlocks(n ast.Node) {
	wrote := false
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		if child.Kind() == extast.KindFootnoteList {
			// Footnotes are set where they are referred to (footnote).
			continue
		}
		if child.Kind() == ast.KindHTMLBlock && htmlText(blockText(child, w.source)) == "" {
			continue
		}
		if wrote && !continuesItem(n, child) {
			w.out.WriteString("parbreak()\n")
		}
		wrote = w.writeBlock(child) || wrote
	}
}

// continuesItem says whether child, a block of the list item n, is a list
// nested in a tight item: it follows the item's text as the item's own
// next line, a line's leading below it, as the items around it are.
func continuesItem(n, child ast.Node) bool {
	list, ok := n.Parent().(*ast.List)
	return ok && n.Kind() == ast.KindListItem && list.IsTight && child.Kind() == ast.KindList
}

// writeBlock writes one block, and says whether it wrote anything.
func (w *typstWriter) writeBlock(n ast.Node) bool {
	if w.depth >= blockDepth {
		w.out.WriteString(typstString(plainText(n, w.source)) + "\n")
		return true
	}
	w.depth++
	defer func() { w.depth-- }()
	switch n := n.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		rtl := w.rightToLeft(n)
		if rtl {
			w.out.WriteString("answer-rtl(")
		}
		w.out.WriteString("{")
		w.writeInlines(n)
		w.out.WriteString("}")
		if rtl {
			w.out.WriteString(")")
		}
		w.out.WriteString("\n")
	case *ast.Heading:
		rtl := w.rightToLeft(n)
		if rtl {
			w.out.WriteString("answer-rtl(")
		}
		w.out.WriteString("heading(level: " + strconv.Itoa(n.Level) + ", {")
		w.writeInlines(n)
		w.out.WriteString("})")
		if rtl {
			w.out.WriteString(")")
		}
		w.out.WriteString("\n")
	case *ast.ThematicBreak:
		w.out.WriteString("answer-rule()\n")
	case *ast.FencedCodeBlock:
		w.writeCode(string(n.Language(w.source)), n)
	case *ast.CodeBlock:
		w.writeCode("", n)
	case *ast.Blockquote:
		w.out.WriteString("quote(block: true, {\n")
		w.writeBlocks(n)
		w.out.WriteString("})\n")
	case *ast.List:
		w.writeList(n)
	case *extast.Table:
		w.writeTable(n)
	case *ast.HTMLBlock:
		// The words of an HTML block, without its tags.
		w.out.WriteString("{" + typstString(htmlText(blockText(n, w.source))) + "}\n")
	default:
		// A block kind none of the extensions above makes; its text, so
		// nothing the answer said is lost.
		w.out.WriteString(typstString(plainText(n, w.source)) + "\n")
	}
	return true
}

// codeLanguage is the language names a fenced block may give for
// highlighting: a word, as Typst's raw takes it. Anything else is no
// language.
var codeLanguage = regexp.MustCompile(`^[A-Za-z0-9_+#.-]{1,32}$`)

// writeCode prints a fenced block as code. Every language takes this one
// path, ```mermaid included: the chat draws diagrams with draw_figure, so an
// older answer's Mermaid fence is just source, printed like any other.
func (w *typstWriter) writeCode(language string, n ast.Node) {
	var code bytes.Buffer
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		segment := lines.At(i)
		code.Write(segment.Value(w.source))
	}
	lang := "none"
	if codeLanguage.MatchString(language) {
		lang = typstString(strings.ToLower(language))
	}
	w.out.WriteString("raw(block: true, lang: " + lang + ", " + typstString(strings.TrimRight(code.String(), "\n")) + ")\n")
}

func (w *typstWriter) writeList(n *ast.List) {
	tight := "true"
	if !n.IsTight {
		tight = "false"
	}
	// Typst sets a tight list a line's leading from the text around it,
	// which reads as no gap at all; a list that is not inside another
	// list gets a paragraph's space above and below (answer-spaced).
	outer := n.Parent() == nil || n.Parent().Kind() != ast.KindListItem
	if outer {
		w.out.WriteString("answer-spaced(")
	}
	if n.IsOrdered() {
		w.out.WriteString("enum(start: " + strconv.Itoa(max(n.Start, 0)) + ", tight: " + tight + ",\n")
	} else {
		w.out.WriteString("list(tight: " + tight + ",\n")
	}
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		w.out.WriteString("{\n")
		w.writeBlocks(item)
		w.out.WriteString("},\n")
	}
	w.out.WriteString(")")
	if outer {
		w.out.WriteString(")")
	}
	w.out.WriteString("\n")
}

func (w *typstWriter) writeTable(n *extast.Table) {
	columns := len(n.Alignments)
	if columns == 0 {
		return
	}
	align := make([]string, columns)
	for i, a := range n.Alignments {
		switch a {
		case extast.AlignCenter:
			align[i] = "center"
		case extast.AlignRight:
			align[i] = "right"
		default:
			align[i] = "left"
		}
	}
	// A one-column table's align must still be an array: "(left,)".
	w.out.WriteString("answer-table(columns: " + strconv.Itoa(columns) + ", align: (" + strings.Join(align, ", ") + ",),\n")
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		header := row.Kind() == extast.KindTableHeader
		if header {
			w.out.WriteString("table.header(")
		}
		cells := 0
		for cell := row.FirstChild(); cell != nil && cells < columns; cell = cell.NextSibling() {
			w.out.WriteString("{")
			w.writeInlines(cell)
			w.out.WriteString("}, ")
			cells++
		}
		// A row with fewer cells than the header is filled out, so every
		// row starts in the first column.
		for ; cells < columns; cells++ {
			w.out.WriteString("[], ")
		}
		if header {
			w.out.WriteString("),")
		}
		w.out.WriteString("\n")
	}
	w.out.WriteString(")\n")
}

// writeInlines writes the inline content under n, each piece a statement
// of the enclosing code block. An HTML tag that formats (htmlStyles) opens
// a call here that its closing tag closes; one still open when n's content
// ends is closed then, and a closing tag with no opening is dropped, so the
// calls always balance however the tags do.
func (w *typstWriter) writeInlines(n ast.Node) {
	var open []string
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		if raw, ok := child.(*ast.RawHTML); ok && w.depth < blockDepth {
			open = w.htmlTag(raw, open)
			continue
		}
		w.writeInline(child)
	}
	for range open {
		w.out.WriteString("});")
	}
}

// htmlTag writes one inline HTML tag, and answers the tags open after it.
func (w *typstWriter) htmlTag(raw *ast.RawHTML, open []string) []string {
	tag := htmlTagPattern.FindStringSubmatch(string(raw.Segments.Value(w.source)))
	if tag == nil {
		return open
	}
	closing, name := tag[1] == "/", strings.ToLower(tag[2])
	if name == "br" {
		w.out.WriteString("linebreak();")
		return open
	}
	call, styled := htmlStyles[name]
	if !styled {
		return open
	}
	if !closing {
		if len(open) >= blockDepth {
			return open
		}
		w.out.WriteString(call + "({")
		return append(open, name)
	}
	// A closing tag closes back to its opening, and the ones opened
	// inside it with it.
	for i := len(open) - 1; i >= 0; i-- {
		if open[i] == name {
			for range open[i:] {
				w.out.WriteString("});")
			}
			return open[:i]
		}
	}
	return open
}

// htmlTagPattern is one HTML tag: whether it closes, and its name.
var htmlTagPattern = regexp.MustCompile(`^<(/?)\s*([A-Za-z][A-Za-z0-9]*)\b[^>]*>$`)

// htmlStyles are the inline tags set as what they mean, by the Typst call
// that sets them (answer.typ has the two of the template's own).
var htmlStyles = map[string]string{
	"b": "strong", "strong": "strong", "i": "emph", "em": "emph", "cite": "emph", "dfn": "emph", "var": "emph",
	"u": "underline", "ins": "underline", "s": "strike", "del": "strike", "strike": "strike",
	"sup": "super", "sub": "sub", "mark": "highlight", "small": "answer-small",
	"code": "answer-kbd", "kbd": "answer-kbd", "samp": "answer-kbd", "tt": "answer-kbd",
}

// htmlText is HTML's words: its tags dropped, its character references
// read, its spaces run together.
func htmlText(html string) string {
	words := htmlAnyTag.ReplaceAllString(html, " ")
	words = string(util.ResolveEntityNames(util.ResolveNumericReferences([]byte(words))))
	return strings.Join(strings.Fields(words), " ")
}

// htmlAnyTag is a tag, a comment or a declaration.
var htmlAnyTag = regexp.MustCompile(`(?s)<!--.*?-->|<[!?/]?[A-Za-z][^>]*>`)

// blockText is the source lines of a block, as written.
func blockText(n ast.Node, source []byte) string {
	var b strings.Builder
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		segment := lines.At(i)
		b.Write(segment.Value(source))
	}
	if html, ok := n.(*ast.HTMLBlock); ok && html.HasClosure() {
		b.Write(html.ClosureLine.Value(source))
	}
	return b.String()
}

// rightToLeft says whether a paragraph or a heading starts with a letter of
// a script written right to left (Arabic, Hebrew…). It is then set from the
// right (the template's answer-rtl), as a browser sets text marked
// dir="auto"; mixed text inside it is ordered by the Unicode rules either
// way.
func (w *typstWriter) rightToLeft(n ast.Node) bool {
	for _, r := range plainText(n, w.source) {
		switch {
		case unicode.In(r, unicode.Arabic, unicode.Hebrew, unicode.Syriac, unicode.Thaana, unicode.Nko):
			return true
		case unicode.IsLetter(r):
			return false
		}
	}
	return false
}

func (w *typstWriter) writeInline(n ast.Node) {
	if w.depth >= blockDepth {
		w.text(plainText(n, w.source))
		return
	}
	w.depth++
	defer func() { w.depth-- }()
	switch n := n.(type) {
	case *ast.Text:
		w.text(unescape(n.Segment.Value(w.source)))
		switch {
		case n.HardLineBreak():
			w.out.WriteString("linebreak();")
		case n.SoftLineBreak():
			// A line break in the source is a space, except between two
			// characters of a script written without spaces (Chinese,
			// Japanese), where a space would show.
			if !softBreakVanishes(n, w.source) {
				w.out.WriteString(`" ";`)
			}
		}
	case *ast.String:
		w.text(string(n.Value))
	case *ast.CodeSpan:
		var code strings.Builder
		for child := n.FirstChild(); child != nil; child = child.NextSibling() {
			if t, ok := child.(*ast.Text); ok {
				code.Write(t.Segment.Value(w.source))
			}
		}
		w.out.WriteString("raw(" + typstString(breakableCode(code.String())) + ");")
	case *ast.Emphasis:
		style := "emph"
		if n.Level >= 2 {
			style = "strong"
		}
		w.out.WriteString(style + "({")
		w.writeInlines(n)
		w.out.WriteString("});")
	case *extast.Strikethrough:
		w.out.WriteString("strike({")
		w.writeInlines(n)
		w.out.WriteString("});")
	case *ast.Link:
		w.link(string(n.Destination), func() { w.writeInlines(n) })
	case *ast.AutoLink:
		url := string(n.URL(w.source))
		label := string(n.Label(w.source))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(url, "mailto:") {
			url = "mailto:" + url
		}
		w.link(url, func() { w.text(label) })
	case *ast.Image:
		// A picture is named, not shown: the PDF is made without fetching
		// anything. Its description, and where it is, linked when that is
		// a web address, as the chat's image card has an Open button.
		destination := w.restore(string(n.Destination))
		address := "none"
		if lower := strings.ToLower(destination); strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
			address = typstString(destination)
		}
		w.out.WriteString("answer-image(" + address + ", {")
		w.writeInlines(n)
		w.out.WriteString("});")
	case *extast.TaskCheckBox:
		w.out.WriteString("answer-task(" + strconv.FormatBool(n.IsChecked) + ");")
	case *ast.RawHTML:
		// Past blockDepth, where writeInlines no longer opens calls: the
		// tag is dropped.
	case *extast.FootnoteLink:
		w.footnote(n.Index)
	case *extast.FootnoteBacklink:
		// The footnote's way back to its reference: a page has none.
	default:
		w.text(plainText(n, w.source))
	}
}

// footnote sets footnote index where it is referred to: Typst's own
// footnote, at the foot of the page, its text the definition's. A second
// reference to it points at the first one's number.
func (w *typstWriter) footnote(index int) {
	label := typstString("answer-fn-" + strconv.Itoa(w.part) + "-" + strconv.Itoa(index))
	f, defined := w.footnotes[index]
	switch {
	case !defined:
		return
	case w.noted[index]:
		w.out.WriteString("footnote(label(" + label + "));")
	default:
		w.noted[index] = true
		w.out.WriteString("[#footnote({")
		for block := f.FirstChild(); block != nil; block = block.NextSibling() {
			if block != f.FirstChild() {
				w.out.WriteString("parbreak();")
			}
			if paragraph, ok := block.(*ast.Paragraph); ok {
				w.writeInlines(paragraph)
				continue
			}
			w.writeBlock(block)
		}
		w.out.WriteString("})#label(" + label + ")];")
	}
}

// link writes a link to an http, https or mailto address, and only the
// words for anything else: a "javascript:" or "file:" link in an answer is
// not something a reader should be able to click in a PDF.
func (w *typstWriter) link(destination string, words func()) {
	destination = w.restore(destination)
	lower := strings.ToLower(destination)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "mailto:") {
		words()
		return
	}
	w.out.WriteString("link(" + typstString(destination) + ", {")
	words()
	w.out.WriteString("});")
}

// text writes a run of the answer's words, with the marks in it as what
// they stand for: a citation's number, or a formula.
func (w *typstWriter) text(value string) {
	for value != "" {
		at := strings.IndexFunc(value, func(r rune) bool { return r == citeOpen || r == mathOpen })
		if at < 0 {
			w.out.WriteString(typstString(value) + ";")
			return
		}
		if at > 0 {
			w.out.WriteString(typstString(value[:at]) + ";")
		}
		open, size := utf8.DecodeRuneInString(value[at:])
		closing := citeClose
		if open == mathOpen {
			closing = mathClose
		}
		rest := value[at+size:]
		end := strings.IndexRune(rest, closing)
		number, err := strconv.Atoi(rest[:max(end, 0)])
		if end < 0 || err != nil {
			// A mark cut in two by the parse (it never is: marks hold no
			// Markdown) is dropped rather than guessed at.
			value = rest
			continue
		}
		if open == citeOpen {
			w.citation(number)
		} else {
			w.formula(number)
		}
		value = rest[end+utf8.RuneLen(closing):]
	}
}

// citation writes "[n]", linked to the source it numbers.
func (w *typstWriter) citation(n int) {
	if n >= 1 && n <= w.sources {
		w.out.WriteString("answer-cite(" + strconv.Itoa(n) + ");")
		return
	}
	w.out.WriteString(typstString("["+strconv.Itoa(n)+"]") + ";")
}

func (w *typstWriter) formula(i int) {
	if i < 0 || i >= len(w.formulas) {
		return
	}
	f := w.formulas[i]
	typst := translateMaths(f.latex)
	if typst == "" {
		return
	}
	if f.display {
		// Spaces inside the dollars make it a displayed formula.
		w.out.WriteString("$ " + typst + " $;")
		return
	}
	w.out.WriteString("$" + typst + "$;")
}

// restore puts the formulas of a text back as the answer wrote them, for a
// link's address, where maths means nothing.
func (w *typstWriter) restore(value string) string {
	if !strings.ContainsRune(value, mathOpen) && !strings.ContainsRune(value, citeOpen) {
		return value
	}
	var b strings.Builder
	for value != "" {
		at := strings.IndexFunc(value, func(r rune) bool { return r == citeOpen || r == mathOpen })
		if at < 0 {
			b.WriteString(value)
			break
		}
		b.WriteString(value[:at])
		open, size := utf8.DecodeRuneInString(value[at:])
		rest := value[at+size:]
		closing := citeClose
		if open == mathOpen {
			closing = mathClose
		}
		end := strings.IndexRune(rest, closing)
		if end < 0 {
			value = rest
			continue
		}
		if i, err := strconv.Atoi(rest[:end]); err == nil && open == mathOpen && i < len(w.formulas) {
			b.WriteString(w.formulas[i].source)
		}
		value = rest[end+utf8.RuneLen(closing):]
	}
	return b.String()
}

// unescape is a text node's characters as the reader sees them: backslash
// escapes taken off, character references ("&#91;", "&amp;") resolved.
func unescape(value []byte) string {
	return string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(value))))
}

// plainText is the text under a node, for content printed as words only.
func plainText(n ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := node.(type) {
		case *ast.Text:
			b.WriteString(unescape(t.Segment.Value(source)))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		default:
			if node.Type() == ast.TypeBlock && node.Lines() != nil {
				lines := node.Lines()
				for i := 0; i < lines.Len(); i++ {
					segment := lines.At(i)
					b.Write(segment.Value(source))
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// softBreakVanishes says whether a line break between two characters
// takes no space: both sides are of a script written without spaces.
func softBreakVanishes(n *ast.Text, source []byte) bool {
	value := n.Segment.Value(source)
	next, ok := n.NextSibling().(*ast.Text)
	if len(value) == 0 || !ok {
		return false
	}
	before, _ := utf8.DecodeLastRune(value)
	after, _ := utf8.DecodeRune(next.Segment.Value(source))
	return spaceless(before) && spaceless(after)
}

func spaceless(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
		(r >= 0x3000 && r <= 0x303f) || (r >= 0xff00 && r <= 0xffef)
}

// parseMarkdown parses the answer.
func parseMarkdown(source []byte) ast.Node {
	return markdown.Parser().Parse(text.NewReader(source))
}

// headingLevel is the top heading level of one text part, or 0 for a
// part with no headings. The sources' heading takes the answer's own top
// level, so the list reads as one more section of it, and level 2 for an
// answer with no headings (level 1 would sit level with the question's
// title).
func headingLevel(doc ast.Node) int {
	top := 0
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := node.(*ast.Heading); ok && entering && (top == 0 || h.Level < top) {
			top = h.Level
		}
		return ast.WalkContinue, nil
	})
	return top
}

// breakableCode is inline code with a place to break after the
// punctuation of a long identifier or path ("a_long_name", "pkg.Func"),
// which would otherwise run past the margin as one unbreakable word. Short
// code is left exactly as it is.
func breakableCode(code string) string {
	const long = 24
	if len(code) <= long || strings.ContainsAny(code, "\u200B") {
		return code
	}
	var b strings.Builder
	run := 0
	for _, r := range code {
		b.WriteRune(r)
		run++
		if r == ' ' {
			run = 0
		}
		if run > 12 && strings.ContainsRune("_./-,:", r) {
			b.WriteRune('\u200B')
		}
	}
	return b.String()
}
