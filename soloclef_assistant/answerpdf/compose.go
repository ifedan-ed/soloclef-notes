package answerpdf

import (
	_ "embed"
	"github.com/yuin/goldmark/ast"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Document is one answer as it is printed.
type Document struct {
	// Question is what was asked: the title. Empty for an answer that has
	// no question before it, which is titled "Answer".
	Question string
	// Date is the day the answer was written, in the reader's time zone.
	Date time.Time
	// Parts are Numbered.Parts: the answer's texts, their citations
	// already numbered, and what its cards drew, in order.
	Parts []Part
	// Sources are the numbered sources in number order (Sources).
	Sources []Source
}

// untitled is the title of an answer with no question before it.
const untitled = "Answer"

// titleLimit is the most characters of the question the title holds. A
// longer question (a pasted paragraph, a list of instructions) would fill
// the first page in heading type, so the title is its opening words and the
// whole question follows it as a quotation.
const titleLimit = 200

// template is how an answer looks: the page, the faces and the styles, and
// the functions the composed document calls (answer.typ).
//
//go:embed answer.typ
var template string

// Compose writes the Typst document of an answer: the template, then the
// title, the date, the answer and its sources, every one of them written as
// data (typst.go says why).
func Compose(doc Document) []byte {
	question := strings.Join(strings.Fields(stripMarks(doc.Question)), " ")
	title := question
	cut := false
	if title == "" {
		title = untitled
	} else if utf8.RuneCountInString(title) > titleLimit {
		title, cut = shortened(title, titleLimit), true
	}

	// Each text part is parsed on its own, as the chat draws each one: a
	// fence or a list left open at the end of one part does not swallow
	// what comes after it.
	texts := make([]parsedText, len(doc.Parts))
	top := 0
	size := 0
	for i, part := range doc.Parts {
		if part.Drawn != nil {
			continue
		}
		// The maths marks are this package's own; the citation marks in
		// the answer were put there by Number and are kept.
		answer := strings.NewReplacer(string(mathOpen), "", string(mathClose), "").Replace(part.Text)
		answer, formulas := extractMaths(tidy(answer))
		source := []byte(answer)
		parsed := parseMarkdown(source)
		texts[i] = parsedText{source: source, formulas: formulas, doc: parsed}
		if level := headingLevel(parsed); level > 0 && (top == 0 || level < top) {
			top = level
		}
		size += 2 * len(answer)
	}
	if top == 0 {
		top = 2
	}

	var out strings.Builder
	out.Grow(len(template) + size + 256)
	out.WriteString(template)
	out.WriteString("\n#show: answer.with(title: " + typstString(title) +
		", date: " + typstString(doc.Date.Format("2 January 2006")) +
		", year: " + strconv.Itoa(doc.Date.Year()) +
		", month: " + strconv.Itoa(int(doc.Date.Month())) +
		", day: " + strconv.Itoa(doc.Date.Day()) + ")\n")
	if cut {
		out.WriteString("#answer-question(" + typstString(question) + ")\n")
	}
	out.WriteString("#{\n")
	figure := 0
	for i, part := range doc.Parts {
		if i > 0 {
			out.WriteString("parbreak()\n")
		}
		if part.Drawn != nil {
			if part.Drawn.Figure != nil {
				figure++
			}
			writeDrawn(&out, part.Drawn, figure)
			continue
		}
		body := &typstWriter{source: texts[i].source, formulas: texts[i].formulas, sources: len(doc.Sources), part: i}
		body.writeBody(texts[i].doc)
		out.WriteString(body.out.String())
	}
	out.WriteString("}\n")
	if len(doc.Sources) > 0 {
		out.WriteString("#answer-sources(level: " + strconv.Itoa(top) + ",\n")
		for _, s := range doc.Sources {
			address := "none"
			if webAddress(s.Href) {
				address = typstString(s.Href)
			}
			out.WriteString("  (" + typstString(breakable(stripMarks(s.Name))) + ", " + address + "),\n")
		}
		out.WriteString(")\n")
	}
	return []byte(out.String())
}

// parsedText is one text part, ready to be written.
type parsedText struct {
	source   []byte
	formulas []formula
	doc      ast.Node
}

// shortened is text cut to at most limit characters at a word, with "…".
func shortened(text string, limit int) string {
	runes := []rune(text)
	cut := limit
	for at := limit; at > limit/2; at-- {
		if runes[at] == ' ' {
			cut = at
			break
		}
	}
	return strings.TrimRight(string(runes[:cut]), " ,;:.-") + "…"
}

func webAddress(href string) bool {
	return strings.HasPrefix(href, "https://") || strings.HasPrefix(href, "http://")
}

// breakable is a source's name with a place to break after each "/", "?",
// "&", "=", "-", "_" and "." of an address: to the line breaker a long
// address is one word, and it would run off the page. The break is a
// zero-width space, so nothing shows where the line does not break.
func breakable(name string) string {
	if !strings.Contains(name, "://") {
		return name
	}
	var b strings.Builder
	for _, r := range name {
		b.WriteRune(r)
		if strings.ContainsRune("/?&=-_.", r) {
			b.WriteRune('​')
		}
	}
	return b.String()
}
