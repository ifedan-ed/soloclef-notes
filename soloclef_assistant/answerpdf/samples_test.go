package answerpdf

import (
	"fmt"
	"strings"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/cite"
)

// sample is one saved answer as the route reads it: the question, the
// answer's text parts, and the titles of the passages it cites. The set
// covers what an answer holds in practice, and is what the real render test
// typesets for a person to look at (SOLOCLEF_ANSWERPDF_TEST_OUT).
type sample struct {
	name     string
	question string
	texts    []string
	// content, when set, is the whole saved answer (texts is then unused):
	// for an answer whose cards drew figures and tables.
	content  func(testing.TB) []byte
	passages map[int64]Passage
}

func samples() []sample {
	return []sample{
		{
			name:     "maths",
			question: "Derive the quadratic formula and show where the discriminant comes from; also what does $3 buy?",
			texts: []string{"## Completing the square\n\n" +
				"Start from $$ax^2 + bx + c = 0$$ with $$a \\neq 0$$ [citation:812]. Divide by $$a$$ and move the constant:\n\n" +
				"$$\nx^2 + \\frac{b}{a}x = -\\frac{c}{a}\n$$\n\n" +
				"Add $$\\left(\\frac{b}{2a}\\right)^2$$ to both sides:\n\n" +
				"$$\n\\left(x + \\frac{b}{2a}\\right)^2 = \\frac{b^2 - 4ac}{4a^2}\n$$\n\n" +
				"so\n\n$$\nx = \\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}.\n$$\n\n" +
				"## The discriminant\n\nWrite \\(\\Delta = b^2 - 4ac\\). Then:\n\n" +
				"- $$\\Delta > 0$$: two real roots;\n- $$\\Delta = 0$$: one double root $$x = -\\tfrac{b}{2a}$$;\n- $$\\Delta < 0$$: two complex roots $$x = \\frac{-b \\pm i\\sqrt{|\\Delta|}}{2a}$$.\n\n" +
				"## More notation\n\n" +
				"\\[\n\\int_0^{\\infty} e^{-x^2}\\,dx = \\frac{\\sqrt{\\pi}}{2}, \\qquad \\sum_{n=1}^{\\infty} \\frac{1}{n^2} = \\frac{\\pi^2}{6}\n\\]\n\n" +
				"$$\n\\begin{aligned}\nf(x) &= \\lim_{h \\to 0} \\frac{f(x+h) - f(x)}{h} \\\\\n&\\approx \\frac{\\partial f}{\\partial x}\\Big|_{x_0}\n\\end{aligned}\n$$\n\n" +
				"A matrix: $$A = \\begin{pmatrix} 1 & 2 \\\\ 3 & 4 \\end{pmatrix}, \\det A = -2$$, and a piecewise function\n\n" +
				"$$\n|x| = \\begin{cases} x & \\text{if } x \\ge 0 \\\\ -x & \\text{otherwise} \\end{cases}\n$$\n\n" +
				"Greek and accents: $$\\hat{\\theta}, \\bar{x}, \\vec{v}, \\alpha_i^{(k)}, \\mathbf{F} = m\\mathbf{a}, \\mathbb{R}^n, \\nabla \\cdot \\mathbf{E} = \\frac{\\rho}{\\varepsilon_0}$$.\n\n" +
				"Prices stay text: a coffee is $3 and a cake $5, and `$PATH` is code. Binomial $$\\binom{n}{k} = \\frac{n!}{k!(n-k)!}$$, roots $$\\sqrt[3]{27} = 3$$.\n"},
			passages: map[int64]Passage{812: {Title: "Algebra notes", Page: 4}},
		},
		{
			name:     "long-table",
			question: "List the elements of the first four periods with their properties",
			texts:    []string{longTable()},
		},
		{
			name:     "nested-lists",
			question: "Plan a three-day revision schedule",
			texts: []string{"Here is a plan.\n\n" +
				"1. **Day one: foundations**\n   - Morning\n     - Read chapter 1, which is long enough that this item wraps onto a second line under its own bullet point\n     - Make notes\n       1. Definitions\n       2. Worked examples\n   - Afternoon: practice set A\n2. **Day two: practice**\n   - [x] Past paper 2023\n   - [ ] Past paper 2024\n   - Review mistakes\n3. **Day three: review**\n\n" +
				"A paragraph right after the list.\n\n- Loose list item one\n\n- Loose list item two\n\n  With a second paragraph inside the item.\n\n- Loose item three\n\n" +
				"| After | List |\n|---|---|\n| a | table |\n\nText after the table, with ~~struck~~ words and a [link](https://example.com/plan).\n\n" +
				"5. A list starting at five\n6. Continues at six\n\n### A heading after a list\n\n- last list\n"},
		},
		{
			name:     "code",
			question: "Show a Python and a Go function that read a file, and a shell one-liner",
			texts: []string{"Python:\n\n```python\ndef read(path: str) -> str:\n    \"\"\"Read a file, $HOME expanded.\"\"\"\n    with open(os.path.expanduser(path)) as f:  # a comment long enough to reach past the right edge of the page, and further still\n        return f.read()\n```\n\n" +
				"Go:\n\n```go\nfunc read(path string) (string, error) {\n\tdata, err := os.ReadFile(path) // #include <stdio.h> is not Go\n\treturn string(data), err\n}\n```\n\n" +
				"Shell: `cat \"$HOME/.bashrc\" | grep -c '#'` counts lines with a `#`.\n\n" +
				"~~~\nno language, tildes, $$x$$ stays code, *not emphasis*\n~~~\n\n" +
				"> A quotation with `inline $code` and *emphasis*.\n>\n> > And a nested quotation.\n\n" +
				"Inline `` code with ` backtick `` and a very long inline code span `aVeryLongIdentifierThatGoesOnAndOnWithoutAnySpacesAtAllToTestWrapping_and_more_and_more` here.\n"},
		},
		{
			name:     "cjk",
			question: "用中文、日本語、한국어 explain photosynthesis briefly",
			texts: []string{"## 光合作用（中文）\n\n光合作用是植物利用光能，把二氧化碳和水转化为葡萄糖并释放氧气的过程 [citation:7]。其总反应式为：\n\n" +
				"$$\n6\\,\\mathrm{CO_2} + 6\\,\\mathrm{H_2O} \\xrightarrow{\\text{光}} \\mathrm{C_6H_{12}O_6} + 6\\,\\mathrm{O_2}\n$$\n\n" +
				"## 光合成（日本語）\n\n**光合成**とは、植物が光エネルギーを使って、二酸化炭素と水から糖を作り、酸素を放出する反応である。\n\n" +
				"## 광합성 (한국어)\n\n광합성은 식물이 빛 에너지를 이용하여 이산화탄소와 물로부터 포도당을 만들고 산소를 내놓는 과정이다.\n\n" +
				"| 语言 | 名称 |\n|---|---|\n| 中文 | 光合作用 |\n| 日本語 | 光合成 |\n| 한국어 | 광합성 |\n\nMixed: English and 中文 in one sentence, with Ελληνικά and Кириллица too.\n"},
			passages: map[int64]Passage{7: {Title: "生物学教科书", Page: 52}},
		},
		{
			name: "long-question",
			question: strings.Repeat("I am writing a report on the history of the printing press in Europe and I need to understand ", 1) +
				"how Gutenberg's movable type spread from Mainz to the rest of the continent between 1450 and 1500, which cities adopted it first, " +
				"what the economics of an early print shop looked like (paper, ink, labour, the cost of a press), how the Church and the universities reacted, " +
				"and whether the claim that the press caused the Reformation holds up. Please also include *a short timeline* and cite sources where you can; " +
				"keep it under a page if possible, but do not leave out the economics, which my supervisor asked about twice ($$ matters!).",
			texts: []string{"The press spread along trade routes [citation:https://en.wikipedia.org/wiki/Printing_press].\n\n" +
				"### Timeline\n\n- **1450s**: Mainz.\n- **1465**: Subiaco, then Rome.\n- **1469**: Venice.\n- **1470**: Paris.\n- **1476**: Westminster (Caxton).\n\n" +
				"The economics were those of a capital-heavy trade: paper was the largest cost [citation:https://www.britannica.com/technology/printing-press].\n"},
		},
		{
			name:     "many-citations",
			question: "Summarise the evidence on vitamin D supplementation",
			texts:    []string{manyCitations()},
			passages: func() map[int64]Passage {
				named := map[int64]Passage{}
				for id := int64(100); id < 118; id++ {
					named[id] = Passage{Title: fmt.Sprintf("Vitamin D review %d: a long document title that names the journal, the year and the authors", id-99), Page: id - 90}
				}
				return named
			}(),
		},
		{
			name:     "maths-corpus",
			question: "Every kind of formula the chat draws",
			texts:    []string{mathsCorpusAnswer()},
		},
		{
			name:     "markdown-edges",
			question: "Footnotes, HTML, emoji, right-to-left text, a wide table, an image and a diagram",
			texts: []string{"Footnotes are numbered[^1], named ones too[^note], and a second reference reuses its number[^1].\n\n" +
				"[^1]: The first footnote, with a [link](https://example.org/fn).\n[^note]: A named one with **bold** and $$x^2$$.\n\n" +
				"- [x] Done\n- [ ] To do\n  - [x] Nested and done\n\n" +
				"Inline HTML: a line<br>break, x<sup>2</sup>, H<sub>2</sub>O, <b>bold</b>, <i>italic</i>, <u>underlined</u>, <kbd>Ctrl</kbd>+<kbd>C</kbd>, <mark>marked</mark>, <span style=\"color:red\">a span</span>, an unclosed <b>tag, and </i> a stray close.\n\n" +
				"<div align=\"center\">Text inside an HTML block.</div>\n\n<details><summary>More</summary>\n\nText after a details tag.\n\n</details>\n\n" +
				"Emoji: 😀 👍🏽 ✅ ❤️ 🇳🇬 🧪 and ☀ ★ → ✓.\n\n" +
				"مرحبا بالعالم، هذا نص عربي يشرح الفكرة. A sentence in English with العربية in the middle, and עברית too.\n\n" +
				"| Drug | Class | Dose | Route | Frequency | Max | Renal | Hepatic | Pregnancy | Notes |\n|---|---|---|---|---|---|---|---|---|---|\n" +
				"| Amoxicillin | Penicillin | 25 mg/kg | PO | 12-hourly | 1 g | Reduce if eGFR < 30 | None | Safe | https://www.example.org/a/very/long/path/to/a/monograph/amoxicillin-oral-suspension-paediatric |\n" +
				"| Ceftriaxone | Cephalosporin | 50–80 mg/kg | IV/IM | Daily | 4 g | None | Caution | Safe | Avoid with calcium-containing infusions in neonates |\n\n" +
				"![A chest X-ray showing right lower lobe consolidation](https://example.org/images/xray.png) and an inline ![icon](https://example.org/i.png) here.\n\n" +
				"```mermaid\ngraph TD\n  A[Fever] --> B{Under 3 months?}\n  B -->|Yes| C[Admit]\n  B -->|No| D[Assess]\n```\n"},
		},
		{
			name:     "figure-and-table",
			question: "How fast is fast breathing in a child, and how do nephritic and nephrotic syndrome differ?",
			content: func(t testing.TB) []byte {
				return saved(t,
					textPart("Fast breathing is counted over a full minute, and the threshold falls with age [citation:51]:"),
					figurePart(t, example(t, "bar_chart")),
					textPart("So a 9-month-old breathing $$52$$ times a minute has fast breathing, while a 2-year-old at the same rate does not."),
					toolPart("web_crawl", map[string]any{"status": "completed", "pages": []any{
						map[string]any{"url": "https://www.who.int/publications/i/item/9789241506823", "status": "success", "content_preview": "IMCI"}}}),
					textPart("## Nephritic or nephrotic\n\nThe table beside this answer sets the two side by side; the deciding findings are the urine and the albumin [citation:52]."),
					figurePart(t, example(t, "comparison_table")),
					textPart("A line chart of the same idea:"),
					figurePart(t, example(t, "line_chart")),
					textPart("Check every child's oxygen saturation as well."),
				)
			},
			passages: map[int64]Passage{51: {Title: "WHO IMCI chart booklet", Page: 4}, 52: {Title: "Nelson Textbook of Pediatrics", Page: 2741}},
		},
		{
			name:     "amoxicillin-azithromycin",
			question: "compare amoxicillin and azithromycin in children with a table",
			texts: []string{"Both are oral antibiotics used often in children, but they belong to different classes and suit different infections [citation:41].\n\n" +
				"| | **Amoxicillin** | **Azithromycin** |\n|---|---|---|\n" +
				"| Class | Aminopenicillin (β-lactam) | Macrolide (azalide) |\n" +
				"| How it works | Blocks cell-wall synthesis; bactericidal | Blocks the 50S ribosome; mainly bacteriostatic |\n" +
				"| Usual dose | 45–90 mg/kg/day in 2–3 doses; high dose 80–90 mg/kg/day for otitis media | 10 mg/kg on day 1, then 5 mg/kg/day on days 2–5 |\n" +
				"| Course | 5–10 days | 3–5 days (long half-life) |\n" +
				"| First choice for | Otitis media, streptococcal pharyngitis, community-acquired pneumonia | Atypical pneumonia (*Mycoplasma*), pertussis, penicillin allergy |\n" +
				"| Common side effects | Diarrhoea, rash | Diarrhoea, abdominal pain, vomiting |\n" +
				"| Cautions | Penicillin allergy; the rash with EBV infection | QT prolongation; resistance in *S. pneumoniae* |\n" +
				"| Liquid form | 125 mg/5 mL, 250 mg/5 mL | 200 mg/5 mL |\n\n" +
				"**In short:** amoxicillin is the first-line choice for most common bacterial infections in children; azithromycin is kept for atypical organisms and for children who cannot take penicillins [citation:41, 42].\n\n" +
				"> Doses are for children with normal kidney function; check a local formulary [citation:42].\n"},
			passages: map[int64]Passage{41: {Title: "BNF for Children", Page: 312}, 42: {Title: "WHO AWaRe antibiotic book", Page: 96}},
		},
	}
}

func longTable() string {
	elements := []string{"Hydrogen", "Helium", "Lithium", "Beryllium", "Boron", "Carbon", "Nitrogen", "Oxygen", "Fluorine", "Neon",
		"Sodium", "Magnesium", "Aluminium", "Silicon", "Phosphorus", "Sulfur", "Chlorine", "Argon", "Potassium", "Calcium",
		"Scandium", "Titanium", "Vanadium", "Chromium", "Manganese", "Iron", "Cobalt", "Nickel", "Copper", "Zinc",
		"Gallium", "Germanium", "Arsenic", "Selenium", "Bromine", "Krypton"}
	var b strings.Builder
	b.WriteString("The table below lists them in order.\n\n| Z | Element | Symbol | Period | Group | Notes |\n|--:|:--|:-:|--:|--:|---|\n")
	for i, name := range elements {
		note := "—"
		if i%5 == 0 {
			note = "A longer note that wraps inside its cell, about where the element is found and what it is used for"
		}
		fmt.Fprintf(&b, "| %d | %s | %s | %d | %d | %s |\n", i+1, name, name[:min(2, len(name))], 1+i/8, 1+i%18, note)
	}
	b.WriteString("\nThe table ends here, and this paragraph follows it.\n")
	return b.String()
}

func manyCitations() string {
	var b strings.Builder
	b.WriteString("## Findings\n\n")
	mail := cite.MailSource("Dr A. Okafor · Re: vitamin D trial results").Ref
	app := cite.AppSource("Linear issue SOL-412 · Review of D3 dosing").Ref
	for i := 0; i < 18; i++ {
		fmt.Fprintf(&b, "Finding %d is supported by a passage [citation:%d]", i+1, 100+i)
		if i%3 == 0 {
			fmt.Fprintf(&b, " and a web page [citation:https://example.org/vitamin-d/study-%d?ref=a_b&x=%%20y]", i)
		}
		if i%4 == 1 {
			fmt.Fprintf(&b, " and again [citation:%d, %d]", 100, 101)
		}
		b.WriteString(".\n\n")
	}
	b.WriteString("An email said so [citation:" + mail + "], an app too [citation:" + app + "], a legacy marker [citation:doc-3] and a gone passage [citation:999].\n")
	return b.String()
}

// mathsCorpusAnswer is the maths corpus as one answer: each category a
// heading, each formula displayed, and one inline in a sentence.
func mathsCorpusAnswer() string {
	var b strings.Builder
	category := ""
	for _, c := range mathsCorpus {
		if c.category != category {
			category = c.category
			fmt.Fprintf(&b, "## %s\n\n", category)
		}
		fmt.Fprintf(&b, "$$\n%s\n$$\n\nInline: $$%s$$ in a line of text.\n\n", c.latex, c.latex)
	}
	return b.String()
}
