package answerpdf

import (
	"encoding/json"
	"regexp"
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
	// Answer is Numbered.Text: the answer's Markdown with its citations
	// already numbered.
	Answer string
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

// sourcesHeading is the heading of the list of sources, as the copy and the
// Markdown download name it (soloclef_web/features/markdown-copy).
const sourcesHeading = "Sources"

// Compose writes what pandoc reads: the Markdown body and its metadata (the
// title and the date, which pandoc sets in the document's own title and
// date styles and in the PDF's properties).
func Compose(doc Document) (markdown, metadata []byte) {
	question := strings.Join(strings.Fields(doc.Question), " ")
	title := question
	cut := false
	if title == "" {
		title = untitled
	} else if utf8.RuneCountInString(title) > titleLimit {
		title, cut = shortened(title, titleLimit), true
	}
	// pandoc reads metadata strings as Markdown, so the title is escaped to
	// read as the words that were typed. JSON is YAML, which is what the
	// metadata file is read as, and it escapes every character a question
	// can hold.
	metadata, _ = json.Marshal(map[string]string{
		"title": plain(title),
		"date":  doc.Date.Format("2 January 2006"),
		"lang":  "en-GB",
	})

	var body strings.Builder
	if cut {
		body.WriteString("> " + plain(question) + "\n\n")
	}
	answer := forPandoc(tidy(doc.Answer))
	body.WriteString(strings.TrimSpace(answer))
	if len(doc.Sources) > 0 {
		body.WriteString("\n\n" + strings.Repeat("#", topHeading(answer)) + " " + sourcesHeading + "\n\n")
		for i, source := range doc.Sources {
			body.WriteString(strconv.Itoa(i+1) + ". " + sourceLine(source) + "\n")
		}
	}
	body.WriteString("\n")
	return []byte(body.String()), metadata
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

// sourceLine is one source as a list item: its name, linked when it has an
// address. A web page named by its address is that address, shown once.
func sourceLine(source Source) string {
	if source.Href == "" || !webAddress(source.Href) {
		return plain(source.Name)
	}
	// Angle brackets let the address hold brackets and spaces; the three
	// characters that would end it early are percent-encoded, which every
	// browser reads back as the same address.
	destination := strings.NewReplacer("<", "%3C", ">", "%3E", " ", "%20", "\n", "").Replace(source.Href)
	return "[" + plain(source.Name) + "](<" + destination + ">)"
}

func webAddress(href string) bool {
	return strings.HasPrefix(href, "https://") || strings.HasPrefix(href, "http://")
}

var atxHeading = regexp.MustCompile(`(?m)^ {0,3}(#{1,6})[ \t]`)

// topHeading is the level the sources' heading takes: the answer's own top
// level, so the list reads as one more section of it, and level 2 for an
// answer with no headings (level 1 would outrank the question's title).
func topHeading(answer string) int {
	top := 0
	for _, s := range splitCode(answer) {
		if s.code {
			continue
		}
		for _, match := range atxHeading.FindAllStringSubmatch(s.text, -1) {
			if level := len(match[1]); top == 0 || level < top {
				top = level
			}
		}
	}
	if top == 0 {
		return 2
	}
	return top
}
