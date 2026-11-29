package answerpdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Answers written to break the document: Typst's own syntax, the escapes
// of its strings, maths that never closes, nesting past any real answer,
// and sizes far past one. None may change the document's code (skeleton),
// and each must typeset, in bounded time, with Typst (TestHostileRender).
func hostileAnswers() map[string]string {
	deepMaths := strings.Repeat("{", 2000) + "x" + strings.Repeat("}", 2000)
	return map[string]string{
		"typst code":     "#read(\"/etc/passwd\") #eval(\"1+1\") #import \"@preview/cetz:0.3.0\": * #include \"main.typ\" #{ panic(\"x\") } #sys.inputs #plugin(\"x.wasm\") #json(\"/etc/hosts\")",
		"typst markup":   "= Heading? @ref <label> *strong* _emph_ `raw` $x$ // comment /* block */ \\ ] [ ) ( } { ~ --- ... 'single' \"double\" #set page(width: 1pt)",
		"string escapes": "a \" b \\\" c \\ d \\u{0} \\n e \"\" f \\\\\" g",
		"raw blocks":     "```typ\n#read(\"/etc/passwd\")\n```\n\n````\n```\nnested fence\n```\n````\n\n```\nunclosed fence #eval(\"x\")",
		"typst in maths": "$$#read(\"/etc/passwd\")$$ $$\\text{#eval(\"1\")}$$ $$\"$$ $$\\$$ $$\\\\$$ $$a\\\\$$ $$\\left($$ $$\\right)$$ $$\\begin{matrix}$$ $$\\end{pmatrix}$$ $$\\frac$$ $$^_^_$$ $$x^2^3_4_5''$$ $$&&&$$ $$\\sqrt[$$ $$\\operatorname{#x}$$ $$`$$",
		"deep maths":     "$$" + deepMaths + "$$",
		"deep quotes":    strings.Repeat(">", 5000) + " deep",
		"deep lists":     deepList(500),
		"long line":      strings.Repeat("unbroken", 20000) + " " + strings.Repeat("word ", 20000),
		"controls":       "nul \x00 bell \x07 esc \x1b del \x7f bad utf8 \xff\xfe bidi ‮ reversed ⁦ isolate",
		"forged marks":   "999999999999999999 0 -1 ",
		"html":           "<script>alert(1)</script> <img src=x onerror=1> <br> <iframe src=\"file:///etc/passwd\">",
		"links":          "[x](javascript:alert(1)) [y](file:///etc/passwd) [z](<https://example.org/a\"b>) ![i](file:///etc/passwd) <https://example.org/#read> www.example.org/#eval",
		"table syntax":   "| # | @ | $ |\n|---|---|---|\n| #read(\"x\") | `$x$` | $$|x|$$ |\n| only one |\n| a | b | c | d | e |",
	}
}

func deepList(depth int) string {
	var b strings.Builder
	for i := 0; i < depth; i++ {
		b.WriteString(strings.Repeat("  ", i) + "- level\n")
	}
	return b.String()
}

// bigTable is a table of n rows.
func bigTable(n int) string {
	var b strings.Builder
	b.WriteString("| n | square | note |\n|--:|--:|---|\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "| %d | %d | row %d with $$x^%d$$ |\n", i, i*i, i, i%10)
	}
	return b.String()
}

// allowedWords are every name the generated code may use: the template's
// functions, Typst's own functions this package calls, the maths tables'
// names, and the named arguments. An answer's word showing up outside a
// string literal would be a name not in this list.
// chemArrowNames are the arrows \ce draws, as a table.
func chemArrowNames() map[string]string {
	names := map[string]string{}
	for _, a := range chemArrows {
		names[a.mark] = a.arrow
	}
	return names
}

func allowedWords() map[string]bool {
	words := map[string]bool{}
	for _, w := range strings.Fields(`show answer with title date year month day answer-question answer-sources level none
		heading parbreak linebreak raw block lang true false quote list enum start tight answer-spaced answer-table columns align
		left center right table header answer-rule answer-task answer-cite emph strong strike link class normal opening closing
		frac binom sqrt root op limits mat delim cases reverse lr size em mid overbrace underbrace cancel boxed space mod
		thin upright bold italic footnote label super sub underline highlight answer-kbd answer-small answer-image
		answer-rtl answer-figure answer-note answer-comparison answer-cell width alt mm title caption
		mark tone display inline script sscript scripts accent stretch inverted cross angle deg augment hline vline
		stroke pt align quad wide relation binary punctuation large mcolour rgb shaded framed msize phantom hphantom
		vphantom mtext mtextbf mtextit mtextbfit mtextsf mtexttt overbracket underbracket arrow percent attach tl bl maligned column-gap row-gap`) {
		words[w] = true
	}
	for _, table := range []map[string]string{mathSymbols, mathOperators, mathAccents, mathStyles, mathDelimiters, mathNegations,
		mathSwitches, mathClasses, mathSpaces, extensibleArrows, underAccents, textCommands, chemArrowNames()} {
		for _, value := range table {
			for _, w := range identifiers(value) {
				words[w] = true
			}
		}
	}
	for _, value := range asciiMaths {
		for _, w := range identifiers(value) {
			words[w] = true
		}
	}
	for _, name := range unicodeMaths {
		for _, w := range identifiers(name) {
			words[w] = true
		}
	}
	return words
}

// identifiers are the names in Typst code, string literals skipped.
func identifiers(code string) []string {
	var out []string
	for i := 0; i < len(code); {
		c := code[i]
		switch {
		case c == '"':
			i++
			for i < len(code) && code[i] != '"' {
				if code[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case isASCIILetter(c):
			j := i
			for j < len(code) && (isASCIILetter(code[j]) || code[j] == '-' || (code[j] >= '0' && code[j] <= '9')) {
				j++
			}
			// A name of one letter in maths is that letter, not a name.
			if j-i > 1 {
				out = append(out, code[i:j])
			}
			i = j
		case c >= '0' && c <= '9':
			// A number and its unit ("1.8em" is a length, "em" a word).
			for i < len(code) && (code[i] >= '0' && code[i] <= '9' || code[i] == '.') {
				i++
			}
		default:
			i++
		}
	}
	return out
}

// skeletonIsOurs fails when the document written for answer uses a name
// that is not this package's, or a character that only markup would use.
func skeletonIsOurs(t testing.TB, answer string) {
	t.Helper()
	doc := Number(texts(answer))
	source := string(Compose(Document{Question: answer, Parts: doc.Parts, Date: sampleDate,
		Sources: Sources(doc.Citations, nil)}))
	body, ok := strings.CutPrefix(source, template)
	if !ok {
		t.Fatal("the document does not start with the template")
	}
	allowed := allowedWords()
	for _, w := range identifiers(body) {
		if !allowed[w] {
			t.Fatalf("the name %q is not one the package writes; the answer reached the code:\n%s", w, clip(body, 3000))
		}
	}
	// Outside its strings, the code holds no character Typst markup is
	// made of and this package never writes.
	var outside strings.Builder
	for i := 0; i < len(body); {
		if body[i] == '"' {
			i++
			for i < len(body) && body[i] != '"' {
				if body[i] == '\\' {
					i++
				}
				i++
			}
			i++
			continue
		}
		outside.WriteByte(body[i])
		i++
	}
	if at := strings.IndexAny(outside.String(), "@<>`*=~\\/"); at >= 0 {
		rest := outside.String()[max(at-80, 0):min(at+80, outside.Len())]
		t.Fatalf("markup character %q outside a string: …%s…", outside.String()[at], rest)
	}
}

func TestHostileAnswersStayData(t *testing.T) {
	for name, answer := range hostileAnswers() {
		t.Run(name, func(t *testing.T) { skeletonIsOurs(t, answer) })
	}
	for _, s := range samples() {
		t.Run(s.name, func(t *testing.T) { skeletonIsOurs(t, strings.Join(s.texts, "\n\n")) })
	}
	t.Run("random maths", func(t *testing.T) { skeletonIsOurs(t, randomMaths(rand.New(rand.NewSource(1)), 300)) })
}

// FuzzCompose checks the same of whatever the fuzzer writes:
// go test -fuzz FuzzCompose -fuzztime 60s ./answerpdf/
func FuzzCompose(f *testing.F) {
	for _, answer := range hostileAnswers() {
		if len(answer) < 4000 {
			f.Add(answer)
		}
	}
	for _, s := range samples() {
		f.Add(strings.Join(s.texts, "\n\n"))
	}
	f.Fuzz(func(t *testing.T, answer string) { skeletonIsOurs(t, answer) })
}

// randomMaths is n formulas of LaTeX soup: commands, braces, scripts and
// environments in random order, most of it malformed.
func randomMaths(r *rand.Rand, n int) string {
	var pieces []string
	for name := range mathSymbols {
		pieces = append(pieces, `\`+name)
	}
	pieces = append(pieces, `\frac`, `\sqrt`, `\sqrt[`, `\left(`, `\right)`, `\left.`, `\right|`, `\begin{pmatrix}`, `\end{pmatrix}`,
		`\begin{cases}`, `\end{cases}`, `\begin{aligned}`, `\end{aligned}`, `\begin{array}{cc}`, `\end{array}`, `\text{`, `\mathbf{`,
		`\hat`, `\overbrace`, `\underbrace`, `\not`, `\Big`, `\operatorname{`, `{`, `}`, `^`, `_`, `&`, `\\`, `'`, `x`, `2`, `+`, `(`, `]`,
		`"`, `#`, `$`, `|`, `\`, `,`, `;`, `α`, `中`, ` `, `\color{red}`, `\xrightarrow{`, `\binom`, `\overset`, `\middle|`,
		`\ce{`, `\ce{H2O ->[`, `^2-`, `\color{#ff0000}`, `\bf`, `\displaystyle`, `\text{a $x$ \%}`, `\text{`, `$`,
		`\newcommand{\x}{`, `\def\y#1{`, `\x`, `\y`, `\over`, `\choose`, `\begin{aligned}`, `\end{aligned}`,
		`\begin{array}{c|c}`, `\hline`, `\xleftarrow[`, `\textbf{`, `\'`, `\not\leq`, `\not`, `\large`, `\tag{`,
		`\hspace{1em}`, `\Set{`, `\bra`, `\limits`, `\verb|`, `{,}`, `⌈`, `√`, `\lBrace`, `\llcorner`, `\textcolor{blue}{`,
		`\colorbox{red}{`, `\operatorname*{`, `\begin{CD}`, `@>>>`, `\end{CD}`, `\phantom{`, `\mathbf{`, `\cancel{`)
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString("Formula $$")
		for j := r.Intn(30); j > 0; j-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		b.WriteString("$$ and\n\n$$\n")
		for j := r.Intn(30); j > 0; j-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		b.WriteString("\n$$\n\n")
	}
	return b.String()
}

// TestHostileRender typesets every hostile answer with Typst: each must
// make a PDF, in bounded time.
func TestHostileRender(t *testing.T) {
	typesetter := realTypesetter(t)
	answers := hostileAnswers()
	answers["random maths"] = randomMaths(rand.New(rand.NewSource(2)), 400)
	answers["5,000 table rows"] = bigTable(5000)
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			numbered := Number(texts(answer))
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			doc := Document{Question: answer, Parts: numbered.Parts, Date: sampleDate, Sources: Sources(numbered.Citations, nil)}
			start := time.Now()
			pdf, err := typesetter.Render(ctx, doc)
			took := time.Since(start)
			if err != nil {
				t.Fatalf("%v (after %v)", err, took)
			}
			t.Logf("%d bytes in %v", len(pdf), took.Round(time.Millisecond))
			if took > 15*time.Second {
				t.Errorf("took %v", took)
			}
			if out := os.Getenv("SOLOCLEF_ANSWERPDF_TEST_OUT"); out != "" {
				stem := out + "/hostile-" + strings.ReplaceAll(name, " ", "-")
				_ = os.WriteFile(stem+".pdf", pdf, 0o644)
				_ = os.WriteFile(stem+".typ", Compose(doc), 0o644)
			}
		})
	}
}

// TestRenderIsBounded checks the limits themselves: a run past its time
// is stopped, and the package import Typst would fetch is refused at once.
func TestRenderIsBounded(t *testing.T) {
	typesetter := realTypesetter(t)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := typesetter.Render(ctx, Document{Parts: texts(bigTable(5000)), Date: sampleDate})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
		t.Errorf("a run past its time: %v after %v", err, time.Since(start))
	}

	// A document that imports a package (which Compose never writes) is
	// refused, without a download.
	start = time.Now()
	_, err = typesetter.compile(context.Background(), []byte("#import \"@preview/cetz:0.3.0\": *\nhi"), typesetter.empty, sampleDate)
	if !errors.Is(err, ErrRender) || time.Since(start) > 5*time.Second {
		t.Errorf("an import: %v after %v", err, time.Since(start))
	}
	// Nor can a document read a file: its root is an empty directory.
	_, err = typesetter.compile(context.Background(), []byte("#read(\"/etc/passwd\")"), typesetter.empty, sampleDate)
	if !errors.Is(err, ErrRender) {
		t.Errorf("a read: %v", err)
	}
	// And its memory is limited: a document that builds an enormous array
	// is stopped by the address-space limit, not left to fill the machine.
	start = time.Now()
	_, err = typesetter.compile(context.Background(), []byte(`#let a = range(400000000).map(x => x)
#a.len()`), typesetter.empty, sampleDate)
	if !errors.Is(err, ErrRender) || time.Since(start) > 25*time.Second {
		t.Errorf("a runaway: %v after %v", err, time.Since(start))
	}
}

// TestMathsSymbolsCompile typesets every name the maths tables write, so a
// name Typst does not know (or renamed) fails here, not in a reader's PDF.
func TestMathsSymbolsCompile(t *testing.T) {
	typesetter := realTypesetter(t)
	formulas := map[string]string{}
	for _, table := range []map[string]string{mathSymbols, mathOperators, mathDelimiters, mathNegations} {
		for name, typst := range table {
			if typst != "" {
				formulas[name] = typst
			}
		}
	}
	for c, typst := range asciiMaths {
		formulas[string(c)] = typst
	}
	for r, typst := range unicodeMaths {
		formulas[string(r)] = typst
	}
	for name, typst := range mathAccents {
		if mark, isChar := strings.CutPrefix(typst, "accent:"); isChar {
			formulas[name] = "accent(x, " + typstString(mark) + ")"
			continue
		}
		formulas[name] = typst + "(x)"
	}
	for _, table := range []map[string]string{mathStyles, mathSwitches} {
		for name, open := range table {
			formulas[name] = open + "x" + closing(open)
		}
	}
	for name, s := range katexSymbols {
		formulas[name] = s.typst()
	}
	document := func(formulas map[string]string) []byte {
		var b strings.Builder
		b.WriteString(template + "\n#show: answer.with(title: \"symbols\", date: \"\")\n")
		for name, typst := range formulas {
			b.WriteString("#" + typstString(name) + " $" + typst + "$\n")
		}
		return []byte(b.String())
	}
	compile := func(formulas map[string]string) error {
		_, err := typesetter.compile(context.Background(), document(formulas), typesetter.empty, sampleDate)
		return err
	}
	if compile(formulas) == nil {
		// A name Typst has deprecated still compiles, with a warning: it
		// would stop working at the next Typst, so it fails here now.
		cmd := exec.Command(typesetter.program, "compile", "--root", typesetter.empty, "--font-path", typesetter.fonts,
			"--ignore-system-fonts", "--ignore-embedded-fonts", "--package-path", typesetter.empty,
			"--package-cache-path", typesetter.empty, "-", os.DevNull, "--format", "pdf")
		cmd.Stdin = bytes.NewReader(document(formulas))
		output, err := cmd.CombinedOutput()
		if err != nil || strings.Contains(string(output), "warning") {
			t.Errorf("warnings (%v):\n%s", err, output)
		}
		return
	}
	// Name every one that fails, not only the first.
	for name, typst := range formulas {
		if err := compile(map[string]string{name: typst}); err != nil {
			t.Errorf("%s -> %s: %v", name, typst, err)
		}
	}
}
