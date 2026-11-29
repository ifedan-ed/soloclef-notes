package answerpdf

import (
	"regexp"
	"strconv"
	"strings"
)

// The answer's Markdown is tidied the way the chat tidies it before drawing
// it (soloclef_web/lib/markdown/answer-markdown.ts), so the PDF reads the
// text the way the screen did: sandbox links reduced to their words, every
// form of maths written as $$...$$, and headings put on lines of their own.
var (
	sandboxLink = regexp.MustCompile(`(?i)\[([^\]]*)\]\(\s*sandbox:[^)]*\)`)
	// The forms of maths a model writes besides $$...$$.
	mathForms = []*regexp.Regexp{
		regexp.MustCompile(`\\\[([\s\S]*?)\\\]`),
		regexp.MustCompile(`\\\(([\s\S]*?)\\\)`),
		regexp.MustCompile(`\\begin\{equation\}([\s\S]*?)\\end\{equation\}`),
		regexp.MustCompile(`\\begin\{displaymath\}([\s\S]*?)\\end\{displaymath\}`),
		regexp.MustCompile(`\\begin\{math\}([\s\S]*?)\\end\{math\}`),
	}
	// codedMath is maths a model wrapped in backticks ("`$x$`"), which the
	// chat draws as maths, not code.
	codedMath = regexp.MustCompile("`(\\$\\$[^`\\n]+?\\$\\$|\\$[^$`\\n]+\\$)`")
	// A heading glued to the sentence before it ("done.## Next"). A single
	// "#" counts only after sentence punctuation, so "C# is" stays text.
	gluedHeading    = regexp.MustCompile(`([^\n#])(#{2,6}[ \t])`)
	gluedTopHeading = regexp.MustCompile(`([.!?:;)\]])(#[ \t])`)
)

// tidy is normalizeAnswerMarkdown.
func tidy(content string) string {
	content = sandboxLink.ReplaceAllString(content, "$1")
	for _, form := range mathForms {
		content = form.ReplaceAllString(content, "$$$$${1}$$$$")
	}
	content = codedMath.ReplaceAllString(content, "$1")
	content = gluedHeading.ReplaceAllString(content, "$1\n\n$2")
	content = gluedTopHeading.ReplaceAllString(content, "$1\n\n$2")
	return content
}

// extractMaths takes the formulas out of the tidied answer before it is
// parsed, each replaced by a mark (mathOpen, its index, mathClose) that the
// Markdown parser reads as one ordinary character run. Maths is full of
// characters Markdown means something by ("*", "_", "\\", "|"), so it is
// kept away from the parser, and a "|" inside a formula in a table cell no
// longer splits the cell.
//
// The chat reads maths only between double dollars, so that currency
// ("$3 and $5") stays text: $$...$$ inside a line is inline maths, and on
// lines of its own it is a displayed formula. A single dollar is left as
// it is, and the parser reads it as a dollar. Code is left alone: a dollar
// there is a dollar.
func extractMaths(text string) (string, []formula) {
	var out strings.Builder
	var formulas []formula
	out.Grow(len(text))
	for _, segment := range splitCode(text) {
		if segment.code {
			out.WriteString(segment.text)
			continue
		}
		formulas = takeMaths(&out, segment.text, formulas)
	}
	return out.String(), formulas
}

// takeMaths writes one stretch of text that holds no code, with its
// formulas as marks.
func takeMaths(out *strings.Builder, text string, formulas []formula) []formula {
	for i := 0; i < len(text); {
		switch {
		case strings.HasPrefix(text[i:], "$$"):
			end := strings.Index(text[i+2:], "$$")
			if end < 0 {
				// An opening with no close is two dollars of text.
				out.WriteString(`\$\$`)
				i += 2
				continue
			}
			inner := text[i+2 : i+2+end]
			after := i + 2 + end + 2
			if strings.TrimSpace(inner) == "" {
				out.WriteString(`\$\$\$\$`)
				i = after
				continue
			}
			formulas = append(formulas, formula{
				latex:   inner,
				display: ownLines(text, i, after),
				source:  text[i:after],
			})
			out.WriteRune(mathOpen)
			out.WriteString(strconv.Itoa(len(formulas) - 1))
			out.WriteRune(mathClose)
			i = after
		case text[i] == '\\' && i+1 < len(text):
			// An escape is kept whole, so "\$" stays one escaped dollar
			// and is not read as a backslash and a dollar.
			out.WriteString(text[i : i+2])
			i += 2
		default:
			out.WriteByte(text[i])
			i++
		}
	}
	return formulas
}

// ownLines reports whether text[start:end] stands on lines of its own: only
// spaces between it and the line breaks around it.
func ownLines(text string, start, end int) bool {
	lineStart := strings.LastIndexByte(text[:start], '\n') + 1
	if strings.TrimSpace(text[lineStart:start]) != "" {
		return false
	}
	lineEnd := strings.IndexByte(text[end:], '\n')
	if lineEnd < 0 {
		lineEnd = len(text) - end
	}
	return strings.TrimSpace(text[end:end+lineEnd]) == ""
}

// segment is a stretch of an answer that is code, or that is not.
type segment struct {
	text string
	code bool
}

// splitCode cuts Markdown into code and the rest, the way a Markdown reader
// sees code: fenced blocks of ``` or ~~~ (a fence closes only on a line of
// the same character, at least as long), and inline code between equal runs
// of backticks. Indented code is not looked for: in an answer four spaces
// are far more often a list item's next line than a code block.
func splitCode(text string) []segment {
	var out []segment
	var prose strings.Builder
	flush := func() {
		if prose.Len() > 0 {
			out = append(out, segment{text: prose.String()})
			prose.Reset()
		}
	}
	lines := strings.SplitAfter(text, "\n")
	for i := 0; i < len(lines); i++ {
		fence, ok := fenceOpening(lines[i])
		if !ok {
			prose.WriteString(lines[i])
			continue
		}
		// The block runs to its closing fence, or to the end of the text.
		var block strings.Builder
		block.WriteString(lines[i])
		for i+1 < len(lines) {
			i++
			block.WriteString(lines[i])
			if closesFence(lines[i], fence) {
				break
			}
		}
		flush()
		out = append(out, segment{text: block.String(), code: true})
	}
	flush()
	// Inline code within the prose.
	var split []segment
	for _, s := range out {
		if s.code {
			split = append(split, s)
			continue
		}
		split = append(split, inlineCode(s.text)...)
	}
	return split
}

// fenceOpening is the fence a line opens ("```", "~~~~"), if it opens one.
func fenceOpening(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || len(trimmed) < 3 {
		return "", false
	}
	mark := trimmed[0]
	if mark != '`' && mark != '~' {
		return "", false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == mark {
		n++
	}
	if n < 3 {
		return "", false
	}
	// A backtick fence's info string may not hold a backtick.
	if mark == '`' && strings.ContainsRune(trimmed[n:], '`') {
		return "", false
	}
	return trimmed[:n], true
}

// closesFence reports whether a line closes the fence opened by fence.
func closesFence(line, fence string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return false
	}
	body := strings.TrimRight(trimmed, " \t\r\n")
	if len(body) < len(fence) {
		return false
	}
	for i := 0; i < len(body); i++ {
		if body[i] != fence[0] {
			return false
		}
	}
	return true
}

// inlineCode cuts a stretch of prose at its code spans: a run of backticks
// opens one, and the next run of the same length closes it. A run with no
// partner is text.
func inlineCode(text string) []segment {
	var out []segment
	last := 0
	for i := 0; i < len(text); {
		if text[i] == '\\' {
			i += 2
			continue
		}
		if text[i] != '`' {
			i++
			continue
		}
		run := backticks(text, i)
		close := -1
		for j := i + run; j < len(text); {
			if text[j] != '`' {
				j++
				continue
			}
			other := backticks(text, j)
			if other == run {
				close = j
				break
			}
			j += other
		}
		if close < 0 {
			i += run
			continue
		}
		if i > last {
			out = append(out, segment{text: text[last:i]})
		}
		out = append(out, segment{text: text[i : close+run], code: true})
		i = close + run
		last = i
	}
	if last < len(text) {
		out = append(out, segment{text: text[last:]})
	}
	return out
}

func backticks(text string, at int) int {
	n := 0
	for at+n < len(text) && text[at+n] == '`' {
		n++
	}
	return n
}
