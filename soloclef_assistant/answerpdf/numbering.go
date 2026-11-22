package answerpdf

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/cite"
)

// The citation numbers follow the chips' rule exactly
// (soloclef_web/lib/citations/citation-numbering.ts, and the phone app's
// copy of it), so "[3]" in the PDF is the chip the reader saw as 3:
//
//	read the text parts in order, skipping code (fenced and inline); each
//	distinct marker value gets the next number from 1 the first time it
//	appears and keeps it after. Legacy "doc-" and negative ids are not
//	numbered, and an addressless source that does not decode is not either.
//
// Nothing about the numbers is stored; the saved text holds the markers in
// order, so the rule over the same text gives the same numbers anywhere.

// codeRegion is the web's FENCED_OR_INLINE_CODE (lib/markdown/code-regions.ts).
// It is copied rather than improved on purpose: a marker the chips skip must
// be skipped here too, or every number after it would differ.
var codeRegion = regexp.MustCompile("```[\\s\\S]*?```|`[^`\\n]+`")

// citationMarker is the web's CITATION_REGEX with the spaces and tabs in
// front of it (numbered-markdown.ts, MARKER_WITH_SPACE): a marker that names
// nothing numbered goes with its space, so "see [citation:doc-4]." reads
// "see." and not "see .". Group 1 is the space, group 2 the value.
var citationMarker = regexp.MustCompile(`([ \t]*)[[【]\x{200B}?citation:\s*(https?://[^\]】\x{200B}]+|urlcite\d+|srccite\d+|src_(?:mail|app)_[A-Za-z0-9_-]+|(?:doc-)?-?\d+(?:\s*,\s*(?:doc-)?-?\d+)*)\s*\x{200B}?[\]】]`)

// The kinds of a cited source.
const (
	KindPassage = "chunk"
	KindWeb     = "url"
	KindMail    = "mail"
	KindApp     = "app"
)

// Citation is one numbered source of an answer: its number is its index in
// Numbered.Citations plus one.
type Citation struct {
	Kind string
	// ChunkID is the passage's id, for KindPassage.
	ChunkID int64
	// URL is the page's address, for KindWeb.
	URL string
	// Label is what an email or an app result says it is, for KindMail and
	// KindApp: the words the server wrote into the marker (cite.MailSource).
	Label string
}

// key is the citation's identity within one answer: two markers with the
// same key are one source with one number.
func (c Citation) key() string {
	switch c.Kind {
	case KindPassage:
		return "chunk:" + strconv.FormatInt(c.ChunkID, 10)
	case KindWeb:
		return "url:" + c.URL
	default:
		return "source:" + c.Kind + ":" + c.Label
	}
}

// Numbered is an answer's text with its markers written as numbers, and its
// sources in number order.
type Numbered struct {
	// Text is the text parts joined by blank lines, each marker replaced by
	// "[n]" written as character references ("&#91;n&#93;"). A backslash
	// escape would not do: the answer's maths tidying reads "\[1\]" as
	// display maths, and a bare "[1][2]" is a reference link's shape.
	Text      string
	Citations []Citation
}

// Number joins an answer's text parts and numbers its citations.
func Number(texts []string) Numbered {
	var kept []string
	for _, text := range texts {
		if strings.TrimSpace(text) != "" {
			kept = append(kept, text)
		}
	}
	joined := strings.Join(kept, "\n\n")
	numbers := map[string]int{}
	var citations []Citation
	numberOf := func(c Citation) int {
		key := c.key()
		if n, ok := numbers[key]; ok {
			return n
		}
		citations = append(citations, c)
		numbers[key] = len(citations)
		return len(citations)
	}
	// Fast path: most answers to a casual question cite nothing.
	if !strings.Contains(joined, "citation:") {
		return Numbered{Text: joined}
	}
	var out strings.Builder
	last := 0
	for _, code := range codeRegion.FindAllStringIndex(joined, -1) {
		out.WriteString(numberMarkers(joined[last:code[0]], numberOf))
		out.WriteString(joined[code[0]:code[1]])
		last = code[1]
	}
	out.WriteString(numberMarkers(joined[last:], numberOf))
	return Numbered{Text: out.String(), Citations: citations}
}

// numberMarkers replaces each marker of a text with no code in it. A comma
// marker is one number per id, as the reader sees one chip per id.
func numberMarkers(text string, numberOf func(Citation) int) string {
	return citationMarker.ReplaceAllStringFunc(text, func(whole string) string {
		parts := citationMarker.FindStringSubmatch(whole)
		space, value := parts[1], parts[2]
		var written strings.Builder
		for _, c := range markerCitations(value) {
			written.WriteString("&#91;" + strconv.Itoa(numberOf(c)) + "&#93;")
		}
		if written.Len() == 0 {
			return ""
		}
		return space + written.String()
	})
}

// markerCitations is what one marker's value names: an address, an
// addressless source, or one or more passage ids. The placeholders the web
// renderer makes for itself ("urlcite0") are never in saved text and name
// nothing here.
func markerCitations(captured string) []Citation {
	value := strings.TrimSpace(captured)
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return []Citation{{Kind: KindWeb, URL: value}}
	}
	if strings.HasPrefix(value, "src_") {
		if c, ok := addressless(value); ok {
			return []Citation{c}
		}
		return nil
	}
	var out []Citation
	for _, raw := range strings.Split(value, ",") {
		id := strings.TrimSpace(raw)
		if strings.HasPrefix(id, "doc-") {
			continue
		}
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n < 0 {
			// Negative ids are the legacy anonymous documents, drawn as
			// inert pills and never numbered. Zero is numbered, as the
			// chips number it, and named as a source that is gone.
			continue
		}
		out = append(out, Citation{Kind: KindPassage, ChunkID: n})
	}
	return out
}

// maxLabelBytes is the longest label a marker may carry: the server's own
// bound and the "…" it adds to a label it cut. A longer one was not written
// by the server, so, as on the chips, it is not drawn.
const maxLabelBytes = cite.MaxLabelBytes + len("…")

// addressless decodes an email's or an app's marker (cite.LabelOf), held to
// the chips' checks: a label that is empty, too long or not UTF-8 is not a
// citation.
func addressless(value string) (Citation, bool) {
	kind, label, ok := cite.LabelOf(value)
	if !ok || label == "" || len(label) > maxLabelBytes || !utf8.ValidString(label) {
		return Citation{}, false
	}
	switch kind {
	case cite.Mail:
		return Citation{Kind: KindMail, Label: label}, true
	case cite.App:
		return Citation{Kind: KindApp, Label: label}, true
	}
	return Citation{}, false
}
