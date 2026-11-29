package answerpdf

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/cite"
)

// mark is a citation mark as Number writes it.
func mark(n string) string { return string(citeOpen) + n + string(citeClose) }

// texts are an answer of text parts only.
func texts(answers ...string) []Part {
	parts := make([]Part, len(answers))
	for i, a := range answers {
		parts[i] = Part{Text: a}
	}
	return parts
}

// joined is a numbering's text parts with a blank line between each two.
func joined(n Numbered) string {
	var out []string
	for _, p := range n.Parts {
		if p.Drawn == nil {
			out = append(out, p.Text)
		}
	}
	return strings.Join(out, "\n\n")
}

func TestNumberFollowsTheChips(t *testing.T) {
	mail := cite.MailSource("Ann Smith · Invoice 4411").Ref
	cases := []struct {
		name  string
		texts []string
		text  string
		cites []Citation
	}{
		{"nothing cited", []string{"Plain."}, "Plain.", nil},
		{"first appearance, reused", []string{"A [citation:9]. B [citation:3]. C [citation:9]."},
			"A " + mark("1") + ". B " + mark("2") + ". C " + mark("1") + ".",
			[]Citation{{Kind: KindPassage, ChunkID: 9}, {Kind: KindPassage, ChunkID: 3}}},
		{"a comma marker is one number per id", []string{"x [citation:5, 6]"},
			"x " + mark("1") + mark("2"),
			[]Citation{{Kind: KindPassage, ChunkID: 5}, {Kind: KindPassage, ChunkID: 6}}},
		{"legacy and negative ids go with their space", []string{"see [citation:doc-4]. and [citation:-2]!"},
			"see. and!", nil},
		{"code is skipped", []string{"`[citation:1]` then [citation:2]\n\n```\n[citation:3]\n```"},
			"`[citation:1]` then " + mark("1") + "\n\n```\n[citation:3]\n```",
			[]Citation{{Kind: KindPassage, ChunkID: 2}}},
		{"parts are numbered across, blank ones dropped", []string{"a [citation:7]", "  ", "b [citation:https://example.org/x]"},
			"a " + mark("1") + "\n\nb " + mark("2"),
			[]Citation{{Kind: KindPassage, ChunkID: 7}, {Kind: KindWeb, URL: "https://example.org/x"}}},
		{"an email names itself", []string{"mail [citation:" + mail + "]"},
			"mail " + mark("1"),
			[]Citation{{Kind: KindMail, Label: "Ann Smith · Invoice 4411"}}},
		{"an addressless marker that does not decode is dropped", []string{"x [citation:src_mail_A]"}, "x", nil},
		{"Chinese brackets and a zero-width space", []string{"y 【​citation:12】"},
			"y " + mark("1"), []Citation{{Kind: KindPassage, ChunkID: 12}}},
		{"the answer's own mark characters are dropped", []string{"forged \uE0009\uE001 and \uE0020\uE003 [citation:4]"},
			"forged 9 and 0 " + mark("1"), []Citation{{Kind: KindPassage, ChunkID: 4}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Number(texts(c.texts...))
			if joined(got) != c.text {
				t.Errorf("text\n got %q\nwant %q", joined(got), c.text)
			}
			if !reflect.DeepEqual(got.Citations, c.cites) {
				t.Errorf("citations\n got %+v\nwant %+v", got.Citations, c.cites)
			}
		})
	}
}

func TestSourcesAreNamed(t *testing.T) {
	citations := []Citation{
		{Kind: KindPassage, ChunkID: 1},
		{Kind: KindPassage, ChunkID: 2},
		{Kind: KindPassage, ChunkID: 3},
		{Kind: KindWeb, URL: "https://example.org"},
		{Kind: KindMail, Label: "Ann"},
		{Kind: KindApp, Label: "Linear issue 4"},
	}
	got := Sources(citations, map[int64]Passage{1: {Title: "Notes", Page: 4}, 2: {Title: "Book"}})
	want := []Source{
		{Name: "Notes, p. 4"}, {Name: "Book"}, {Name: UnnamedSource},
		{Name: "https://example.org", Href: "https://example.org"},
		{Name: "Email: Ann"}, {Name: "Connected app: Linear issue 4"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if ids := ChunkIDs(citations); !reflect.DeepEqual(ids, []int64{1, 2, 3}) {
		t.Errorf("chunk ids %v", ids)
	}
}

func TestMathsAreTakenOut(t *testing.T) {
	m := func(i string) string { return string(mathOpen) + i + string(mathClose) }
	cases := []struct {
		name, in, want string
		formulas       []formula
	}{
		{"a price stays text", "It costs $3 or $5.", "It costs $3 or $5.", nil},
		{"inline maths", "Area $$ \\pi r^2 $$ here", "Area " + m("0") + " here",
			[]formula{{latex: " \\pi r^2 ", source: "$$ \\pi r^2 $$"}}},
		{"displayed maths", "Then\n\n$$\nx = 1\n$$\n\ndone", "Then\n\n" + m("0") + "\n\ndone",
			[]formula{{latex: "\nx = 1\n", display: true, source: "$$\nx = 1\n$$"}}},
		{"the other forms are tidied first", "\\(a\\) and \\[b\\]", m("0") + " and " + m("1"),
			[]formula{{latex: "a", source: "$$a$$"}, {latex: "b", source: "$$b$$"}}},
		{"code keeps its dollars", "`echo $$` and\n```\necho $$HOME$$\n```\n", "`echo $$` and\n```\necho $$HOME$$\n```\n", nil},
		// The escape takes the first dollar; "$4" is text, and the "$$"
		// after it opens nothing.
		{"an escaped dollar stays one", `\$$4$$`, `\$$4\$\$`, nil},
		{"an unclosed pair is text", "$$ open", `\$\$ open`, nil},
		{"an empty pair is text", "$$ $$", `\$\$\$\$`, nil},
		{"backticked maths is maths", "so `$$a+b$$` holds", "so " + m("0") + " holds",
			[]formula{{latex: "a+b", source: "$$a+b$$"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, formulas := extractMaths(tidy(c.in))
			if got != c.want {
				t.Errorf("got %q\nwant %q", got, c.want)
			}
			if !reflect.DeepEqual(formulas, c.formulas) {
				t.Errorf("formulas %+v\nwant %+v", formulas, c.formulas)
			}
		})
	}
}

func TestTidyAsTheChat(t *testing.T) {
	cases := map[string]string{
		"[Download it](sandbox:/workspace/a.json)": "Download it",
		"done.## Next": "done.\n\n## Next",
		"C# is fine":   "C# is fine",
	}
	for in, want := range cases {
		if got := tidy(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestTranslateMaths(t *testing.T) {
	cases := map[string]string{
		`ax^2 + bx + c = 0`:                `a x^(2) plus b x plus c eq 0`,
		`\frac{-b \pm \sqrt{b^2-4ac}}{2a}`: `frac(minus b plus.minus sqrt(b^(2) minus 4 a c), 2 a)`,
		`\frac12`:                          `frac(1, 2)`,
		`\sqrt[3]{27}`:                     `root(3, 27)`,
		`\left(\frac{b}{2a}\right)^2`:      `lr(paren.l frac(b, 2 a) paren.r)^(2)`,
		`x_{i,j}^{(k)}`:                    `x_(i comma j)^(paren.l k paren.r)`,
		`\text{if } x \ge 0`:               `mtext("if") x gt.eq 0`,
		`\mathbf{F} = m\mathbf{a}`:         `upright(bold(F)) eq m upright(bold(a))`,
		`|x|`:                              `class("normal", bar.v) x class("normal", bar.v)`,
		`{}^{14}C`:                         `attach(C, tl: 14)`,
		`f'(x)`:                            `f' paren.l x paren.r`,
		`3.14\,\mathrm{m}`:                 `3.14 thin upright(m)`,
		`\begin{pmatrix} 1 & 2 \\ 3 & 4 \end{pmatrix}`:              `mat(delim: "(", column-gap: #1em, row-gap: #0.4em, 1, 2; 3, 4)`,
		`\begin{cases} x & x \ge 0 \\ -x & \text{else} \end{cases}`: `cases(x & quad x gt.eq 0, minus x & quad mtext("else"))`,
		`a &= b \\ &= c`:         `a & eq b #linebreak() & eq c`,
		`\unknowncommand{x}`:     `"\\unknowncommand" x`,
		`\#\$\%`:                 `hash dollar percent`,
		`"#read("/etc/passwd")"`: `"\"" hash r e a d paren.l "\"" slash e t c slash p a s s w d "\"" paren.r "\""`,
		`\not= \not\in`:          `eq.not in.not`,
		`\Big|_{x_0}`:            `lr(bar.v, size: #1.8em)_(x_(0))`,
		`x^`:                     `x^("")`,
		`\frac{a`:                `frac(a, "")`,
		`α ≤ β`:                  `alpha lt.eq beta`,
		`中`:                      `"中"`,
		// A slash is a slash: in Typst maths "/" makes a fraction, so it
		// is written as the symbol, and only \frac makes one.
		`x = -b/2a`:   `x eq minus b slash 2 a`,
		`(a+b)/(c+d)`: `paren.l a plus b paren.r slash paren.l c plus d paren.r`,
	}
	for in, want := range cases {
		if got := translateMaths(in); got != want {
			t.Errorf("%q:\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestComposeWritesTheTitleDateAndSources(t *testing.T) {
	source := string(Compose(Document{
		Question: "Why is 2*3*4 = 24?\n  and \"$5\" #read(\"x\")",
		Date:     time.Date(2026, 3, 9, 23, 0, 0, 0, time.UTC),
		Parts:    texts("### Because\n\nIt is " + mark("1") + mark("3") + "."),
		Sources:  []Source{{Name: "Arithmetic [2nd ed]"}, {Name: "https://example.org/a b", Href: "https://example.org/a b"}},
	}))
	body := source[len(template):]
	for _, want := range []string{
		`#show: answer.with(title: "Why is 2*3*4 = 24? and \"$5\" #read(\"x\")", date: "9 March 2026", year: 2026, month: 3, day: 9)`,
		`heading(level: 3, {"Because";})`,
		// A citation within the list links to it; one beyond it is text.
		`answer-cite(1);"[3]";`,
		`#answer-sources(level: 3,`,
		`("Arithmetic [2nd ed]", none),`,
		"(\"https:/\u200b/\u200bexample.\u200borg/\u200ba b\", \"https://example.org/a b\"),",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in\n%s", want, body)
		}
	}
	if strings.Contains(body, "answer-question") {
		t.Error("a short question is not repeated as a quotation")
	}
}

func TestComposeShortensALongQuestion(t *testing.T) {
	question := strings.Repeat("word ", 100)
	body := string(Compose(Document{Question: question, Parts: texts("Yes.")}))[len(template):]
	if !strings.Contains(body, `title: "word word`) || !strings.Contains(body, `…"`) {
		t.Errorf("the title should be cut: %s", body[:200])
	}
	if !strings.Contains(body, `#answer-question("`+strings.TrimSpace(question)+`")`) {
		t.Errorf("the whole question should follow the title: %s", body)
	}
	if !strings.Contains(string(Compose(Document{Parts: texts("Yes.")})), `title: "Answer"`) {
		t.Error("an answer with no question is titled Answer")
	}
	if strings.Contains(string(Compose(Document{Parts: texts("Yes.")}))[len(template):], "#answer-sources") {
		t.Error("no sources, no list")
	}
}

func TestSourcesHeadingFollowsTheAnswer(t *testing.T) {
	// The top level across every text part; level 2 with no headings.
	cases := []struct {
		parts []string
		want  int
	}{
		{[]string{"no headings"}, 2},
		{[]string{"# One\n## Two"}, 1},
		{[]string{"### Three\n```\n# not one\n```"}, 3},
		{[]string{"### Three", "## Two, in a later part"}, 2},
	}
	for _, c := range cases {
		source := string(Compose(Document{Parts: texts(c.parts...), Sources: []Source{{Name: "x"}}}))
		if want := "#answer-sources(level: " + strconv.Itoa(c.want) + ","; !strings.Contains(source, want) {
			t.Errorf("%q: no %q", c.parts, want)
		}
	}
}

func TestTypstStringHoldsAnything(t *testing.T) {
	cases := map[string]string{
		`plain`:            `"plain"`,
		`a "quote" \ back`: `"a \"quote\" \\ back"`,
		"line\nbreak\ttab": `"line\nbreak\ttab"`,
		"nul\x00bell\x07":  `"nul\u{0}bell\u{7}"`,
		"bad \xff utf8":    `"bad ` + "\uFFFD" + ` utf8"`,
	}
	for in, want := range cases {
		if got := typstString(in); got != want {
			t.Errorf("%q: got %s want %s", in, got, want)
		}
	}
}

func TestLinksOnlyToTheWeb(t *testing.T) {
	body := string(Compose(Document{Parts: texts("[a](https://example.org) [b](javascript:alert(1)) [c](file:///etc/passwd) <mailto:x@example.org> ![pic](https://example.org/p.png) ![local](file:///etc/passwd)")}))[len(template):]
	if !strings.Contains(body, `link("https://example.org", {"a";});`) || !strings.Contains(body, `link("mailto:x@example.org"`) {
		t.Errorf("web and mail links are kept: %s", body)
	}
	for _, refused := range []string{"javascript:", "file:"} {
		if strings.Contains(body, refused) {
			t.Errorf("%s should not be linked: %s", refused, body)
		}
	}
	// A picture is named and its web address linked, never fetched: the
	// template's answer-image draws no image.
	if !strings.Contains(body, `answer-image("https://example.org/p.png", {"pic";});`) || !strings.Contains(body, `answer-image(none, {"local";});`) {
		t.Errorf("pictures: %s", body)
	}
	if regexp.MustCompile(`[^-]image\((address|words)`).MatchString(template) {
		t.Error("answer-image must not draw the picture")
	}
}

// An older saved answer may hold a ```mermaid fence from before the chat drew
// diagrams with draw_figure. It must print exactly as a fence in any other
// language does: the raw source, with no label and no special path.
func TestMermaidFencePrintsAsCode(t *testing.T) {
	compose := func(language string) string {
		source := string(Compose(Document{
			Question: "Q",
			Date:     time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC),
			Parts:    texts("```" + language + "\ngraph TD\n  A --> B\n```"),
		}))
		return source[len(template):]
	}
	mermaid := compose("mermaid")
	if want := `raw(block: true, lang: "mermaid", "graph TD\n  A --> B")`; !strings.Contains(mermaid, want) {
		t.Errorf("missing %s in\n%s", want, mermaid)
	}
	if got, other := mermaid, compose("text"); strings.Replace(got, `"mermaid"`, `"text"`, 1) != other {
		t.Errorf("a mermaid fence is written differently from any other:\n%s\nvs\n%s", got, other)
	}
	if strings.Contains(strings.ToLower(template), "mermaid") {
		t.Error("the template still names Mermaid")
	}
}
