package answerpdf

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The answer's maths is LaTeX, as a model writes it and as the chat draws it
// with KaTeX. Typst has maths of its own, with a different syntax, so each
// formula is translated here into Typst's maths markup.
//
// The translation is built for safety first: the formula is untrusted model
// text, and Typst's maths syntax can call code ("#read(...)"). So nothing of
// the formula is copied into the output as markup. What is written is only:
//
//   - names from the tables (symbols and functions these files chose, and
//     the template's own maths functions in answer.typ),
//   - single ASCII letters and runs of ASCII digits,
//   - non-ASCII symbol characters (an arrow, a relation, a Greek letter),
//     which mean nothing to Typst's syntax but themselves,
//   - the structure written here (parentheses of a call, commas between its
//     arguments, "^", "_", "&"), and numbers and colours this file checked
//     (a length of \hspace, a #rrggbb of \color),
//   - string literals (typstString), for everything else: text in \text{},
//     an unknown command, a character no table names.
//
// The set of commands is KaTeX's (the chat's): its symbols (maths_katex.go,
// from KaTeX's own table), its macros (mathMacros), its environments, its
// font, size, colour and spacing commands, \text and its accents
// (maths_text.go). Chemistry's \ce (maths_chem.go) is read too, though the
// chat's KaTeX does not load mhchem. A command none of these knows still
// prints: shown as it was typed, in upright type, so the reader sees what
// the model wrote rather than a silent gap. Nothing a formula holds makes
// the document fail to compile: every call written has its arguments, and
// every bracket the formula holds is a symbol, never syntax.

// mathsDepth bounds how deep groups and arguments nest. A real formula
// nests a handful of levels; a hostile one ("{{{{…") could otherwise
// recurse until the stack runs out. Deeper text is printed as it is.
const mathsDepth = 40

// maxExpansions bounds the macros expanded in one formula. A macro's body
// is this package's own and expands each argument once, so the output
// grows with the formula; the bound only stops a formula of thousands of
// \bra{\ket{…}} from costing more than its length suggests.
const maxExpansions = 2000

// maths is one formula being translated.
type maths struct {
	src   string
	at    int
	depth int
	// expanded counts the macros expanded in the whole formula: shared by
	// the translators of its macro bodies and its cells.
	expanded *int
	// defined are the macros the formula defines itself (\newcommand,
	// \def, \let), shared the same way. KaTeX keeps a definition for the
	// formula it is in, and so does this.
	defined map[string]mathMacro
}

// translateMaths is a LaTeX formula as Typst maths markup, without the
// dollars around it. Empty when the formula has nothing to show.
func translateMaths(latex string) string {
	m := &maths{src: latex, expanded: new(int), defined: map[string]mathMacro{}}
	return strings.TrimSpace(m.sequence(stopEnd))
}

// sub is a translator for part of the formula (a cell, a macro's body) one
// level deeper, sharing the formula's budget of expansions.
func (m *maths) sub(src string) *maths {
	return &maths{src: src, depth: m.depth + 1, expanded: m.expanded, defined: m.defined}
}

// What ends a sequence: the end of the formula, a closing brace, a
// "\right", an "\end", the "]" of an optional argument.
type stop int

const (
	stopEnd stop = 1 << iota
	stopBrace
	stopRight
	stopEnvEnd
	stopBracket
)

// sequence translates items until stop. It returns the items joined by
// spaces: Typst maths sets "a b" as "ab", as TeX sets "ab".
func (m *maths) sequence(until stop) string {
	var items []string
	// atom says whether the last item can carry a script: an alignment
	// point or a line break cannot.
	atom := false
	// pre holds the scripts written with no base ("{}^{14}_{6}C"): TeX sets
	// them before what follows, and so they are written as that item's
	// own scripts on its left (Typst's attach), aligned against it. With
	// nothing after them they stay on an invisible base.
	var pre *struct{ sup, sub string }
	push := func(item string, isAtom bool) {
		// Typst sets a word of text a space apart from the maths beside
		// it, where TeX sets none; the space TeX needs there ("15\
		// \text{mg}") would then be a second one, and is left out.
		if n := len(items); n > 0 && pre == nil {
			if textSpaces[item] && isText(items[n-1]) {
				return
			}
			if isText(item) && textSpaces[items[n-1]] {
				items = items[:n-1]
			}
		}
		if pre != nil && isAtom {
			attached := "attach(" + item
			if pre.sup != "" {
				attached += ", tl: " + pre.sup
			}
			if pre.sub != "" {
				attached += ", bl: " + pre.sub
			}
			items[len(items)-1] = attached + ")"
			pre, atom = nil, true
			return
		}
		pre = nil
		items = append(items, item)
		atom = isAtom
	}
	attach := func(kind byte, arg string) {
		if !atom && pre == nil && kind != '\'' {
			push(`""`, true)
			pre = &struct{ sup, sub string }{}
		}
		if pre != nil && kind != '\'' {
			if kind == '^' {
				pre.sup = arg
			} else {
				pre.sub = arg
			}
			items[len(items)-1] = `""`
			if pre.sup != "" {
				items[len(items)-1] += "^(" + pre.sup + ")"
			}
			if pre.sub != "" {
				items[len(items)-1] += "_(" + pre.sub + ")"
			}
			return
		}
		if !atom {
			push(`""`, true)
		}
		if kind == '\'' {
			items[len(items)-1] += "'"
			return
		}
		items[len(items)-1] += string(kind) + "(" + arg + ")"
	}
	joined := func() string { return strings.Join(items, " ") }
	for m.at < len(m.src) {
		c := m.src[m.at]
		switch {
		case c == '}' && until&stopBrace != 0:
			return joined()
		case c == ']' && until&stopBracket != 0:
			return joined()
		case c == '}':
			// A stray closing brace: TeX would refuse it; print nothing.
			m.at++
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			m.at++
		case c == '%':
			// TeX's comment runs to the end of the line. Within one line
			// a "%" is far more often a percentage the model meant ("50%"),
			// and KaTeX's dropping the rest of the formula there is the
			// chat's loss, not one to copy: a percent sign is printed.
			m.at++
			push("percent", true)
		case c == '^' || c == '_':
			m.at++
			arg := m.argument()
			if strings.TrimSpace(arg) == "" {
				arg = `""`
			}
			attach(c, arg)
		case c == '\'':
			m.at++
			attach('\'', "")
		case c == '\\':
			name := m.peekCommand()
			if (name == "right" && until&stopRight != 0) || (name == "end" && until&stopEnvEnd != 0) {
				return joined()
			}
			switch {
			case name == "\\" || name == "newline" || name == "cr":
				// A new line. Written as the call, never as Typst's "\",
				// whose backslash would escape whatever followed it.
				m.at += 1 + len(name)
				m.skipOptional()
				push("#linebreak()", false)
				continue
			case name == "limits" || name == "nolimits":
				// Where the scripts of the item before go: above and below
				// it, or beside it.
				m.at += 1 + len(name)
				if atom && len(items) > 0 && !strings.ContainsAny(items[len(items)-1], "^_") {
					wrap := "limits("
					if name == "nolimits" {
						wrap = "scripts("
					}
					items[len(items)-1] = wrap + items[len(items)-1] + ")"
				}
				continue
			case infix[name] != "":
				// \over and its kind take everything before them in the
				// group as one argument and everything after as the other.
				m.at += 1 + len(name)
				above := orEmpty(joined())
				below := orEmpty(m.nested(func() string { return m.sequence(until) }))
				return strings.ReplaceAll(strings.ReplaceAll(infix[name], "#1", above), "#2", below)
			}
			if open, ok := m.switchOpen(name); ok {
				// A switch (\bf, \displaystyle, \color{red}, \large) sets
				// the rest of its group.
				rest := strings.TrimSpace(m.nested(func() string { return m.sequence(until) }))
				if rest != "" {
					push(open+rest+closing(open), true)
				}
				return joined()
			}
			if item := m.command(); item != "" {
				push(item, true)
			}
		case c == '&':
			m.at++
			push("&", false)
		case c == '{':
			m.at++
			inner := m.nested(func() string { return m.sequence(stopBrace) })
			m.expect('}')
			switch {
			case inner == "":
			case punctuation[inner]:
				// "{,}" is TeX's way to write a decimal comma: a comma
				// that is not punctuation, with no space after it.
				push(`class("normal", `+inner+`)`, true)
			default:
				// The group's items join this sequence: a script after the
				// group goes on its last item, which TeX draws the same way.
				push(inner, !strings.HasSuffix(inner, "&") && !strings.HasSuffix(inner, "#linebreak()"))
			}
		case c >= '0' && c <= '9':
			push(m.number(), true)
		case c < utf8.RuneSelf && isASCIILetter(c):
			// Each letter on its own: "ab" in Typst would be a name.
			push(string(c), true)
			m.at++
		default:
			r, size := utf8.DecodeRuneInString(m.src[m.at:])
			m.at += size
			if item := character(r); item != "" {
				push(item, true)
			}
		}
	}
	return joined()
}

// punctuation are the symbols a group of one ("{,}") makes ordinary.
var punctuation = map[string]bool{"comma": true, "dot.basic": true, "semi": true, "colon": true}

// infix are the commands that divide their group in two (#1 before, #2
// after), as TeX's primitives do.
var infix = map[string]string{
	"over":   "frac(#1, #2)",
	"choose": "binom(#1, #2)",
	"atop":   `mat(delim: #none, #1; #2)`,
	"brace":  `mat(delim: "{", #1; #2)`,
	"brack":  `mat(delim: "[", #1; #2)`,
}

// switchOpen reads a switch (a command that sets the rest of its group)
// and answers the opening of the call that sets it, closed by as many
// ")" as it opens. A colour that is not one of the named colours or a
// #rrggbb leaves the rest as it is.
func (m *maths) switchOpen(name string) (string, bool) {
	if open, ok := mathSwitches[name]; ok {
		m.at += 1 + len(name)
		return open, true
	}
	if name != "color" {
		return "", false
	}
	m.at += 1 + len(name)
	if colour, ok := colourOf(m.rawArgument()); ok {
		return "mcolour(" + colour + ", ", true
	}
	return "(", true
}

// nested runs f one level deeper, or, past mathsDepth, prints the rest of
// the formula as text.
func (m *maths) nested(f func() string) string {
	if m.depth >= mathsDepth {
		rest := m.src[m.at:]
		m.at = len(m.src)
		return typstString(rest)
	}
	m.depth++
	defer func() { m.depth-- }()
	return f()
}

func (m *maths) rest() string { return m.src[m.at:] }

// expect steps over c if it is next. A formula missing its closing brace
// simply ends there.
func (m *maths) expect(c byte) {
	if m.at < len(m.src) && m.src[m.at] == c {
		m.at++
	}
}

func (m *maths) skipSpace() {
	for m.at < len(m.src) && strings.IndexByte(" \t\r\n", m.src[m.at]) >= 0 {
		m.at++
	}
}

// skipOptional steps over a "[...]" after a line break ("\\[4pt]").
func (m *maths) skipOptional() {
	rest := m.rest()
	if strings.HasPrefix(rest, "[") {
		if end := strings.IndexByte(rest, ']'); end >= 0 && end < 16 {
			m.at += end + 1
		}
	}
}

// number is a run of digits, with a decimal point between digits.
func (m *maths) number() string {
	start := m.at
	for m.at < len(m.src) {
		c := m.src[m.at]
		if c >= '0' && c <= '9' {
			m.at++
			continue
		}
		if c == '.' && m.at+1 < len(m.src) && m.src[m.at+1] >= '0' && m.src[m.at+1] <= '9' && m.at > start {
			m.at++
			continue
		}
		break
	}
	return m.src[start:m.at]
}

// argument is a command's argument: a group, a command, or one character.
func (m *maths) argument() string {
	m.skipSpace()
	if m.at >= len(m.src) {
		return ""
	}
	switch c := m.src[m.at]; {
	case c == '{':
		m.at++
		inner := m.nested(func() string { return m.sequence(stopBrace) })
		m.expect('}')
		return inner
	case c == '\\':
		return m.nested(m.command)
	case c == '}' || c == '^' || c == '_' || c == '&':
		return ""
	case c >= '0' && c <= '9':
		// One digit, as TeX takes it: \frac12 is a half.
		m.at++
		return string(c)
	case c < utf8.RuneSelf && isASCIILetter(c):
		m.at++
		return string(c)
	default:
		r, size := utf8.DecodeRuneInString(m.src[m.at:])
		m.at += size
		return character(r)
	}
}

// optional is a "[...]" argument, if one follows.
func (m *maths) optional() (string, bool) {
	m.skipSpace()
	if !strings.HasPrefix(m.rest(), "[") {
		return "", false
	}
	m.at++
	inner := m.nested(func() string { return m.sequence(stopBracket) })
	m.expect(']')
	return inner, true
}

// rawOptional is a "[...]" argument as its text, if one follows.
func (m *maths) rawOptional() (string, bool) {
	m.skipSpace()
	rest := m.rest()
	if !strings.HasPrefix(rest, "[") {
		return "", false
	}
	end := strings.IndexByte(rest, ']')
	if end < 0 {
		m.at = len(m.src)
		return rest[1:], true
	}
	m.at += end + 1
	return rest[1:end], true
}

// rawArgument is an argument as its text, for \text, the names of
// environments and operators, and a macro's arguments: a braced group
// without its braces, a command with its name, or one character.
func (m *maths) rawArgument() string {
	m.skipSpace()
	if m.at >= len(m.src) {
		return ""
	}
	if !strings.HasPrefix(m.rest(), "{") {
		if m.src[m.at] == '\\' {
			name := m.peekCommand()
			m.at += 1 + len(name)
			return `\` + name
		}
		r, size := utf8.DecodeRuneInString(m.src[m.at:])
		m.at += size
		return string(r)
	}
	depth := 0
	start := m.at + 1
	for i := m.at; i < len(m.src); i++ {
		switch m.src[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				m.at = i + 1
				return m.src[start:i]
			}
		}
	}
	m.at = len(m.src)
	return m.src[start:]
}

// peekCommand is the name of the command at m.at ("frac", or "," for "\,").
func (m *maths) peekCommand() string {
	i := m.at + 1
	if i >= len(m.src) {
		return ""
	}
	if !isASCIILetter(m.src[i]) {
		r, _ := utf8.DecodeRuneInString(m.src[i:])
		return string(r)
	}
	j := i
	for j < len(m.src) && isASCIILetter(m.src[j]) {
		j++
	}
	return m.src[i:j]
}

// command translates the command at m.at, with its arguments.
func (m *maths) command() string {
	name := m.peekCommand()
	m.at += 1 + len(name)
	if name == "" {
		// A backslash ending the formula.
		return typstString(`\`)
	}
	if macro, ok := m.defined[name]; ok {
		return m.expand(macro)
	}
	if typst, ok := mathSymbols[name]; ok {
		return typst
	}
	if s, ok := katexSymbols[name]; ok {
		return s.typst()
	}
	if typst, ok := mathOperators[name]; ok {
		return typst
	}
	if typst, ok := mathAccents[name]; ok {
		if mark, isChar := strings.CutPrefix(typst, "accent:"); isChar {
			return "accent(" + orEmpty(m.argument()) + ", " + typstString(mark) + ")"
		}
		return typst + "(" + orEmpty(m.argument()) + ")"
	}
	if under, ok := underAccents[name]; ok {
		return "limits(" + orEmpty(m.argument()) + ")_(" + under + ")"
	}
	if open, ok := mathStyles[name]; ok {
		return open + orEmpty(m.argument()) + closing(open)
	}
	if typst, ok := mathClasses[name]; ok {
		return `class("` + typst + `", ` + orEmpty(m.argument()) + ")"
	}
	if macro, ok := mathMacros[name]; ok {
		return m.expand(macro)
	}
	if arrow, ok := extensibleArrows[name]; ok {
		// The text below the arrow is the optional argument, the text
		// above it the required one; the arrow stretches to the longer.
		below, _ := m.optional()
		above := m.argument()
		out := "stretch(" + arrow + ", size: #(100% + 0.8em))"
		if strings.TrimSpace(above) != "" {
			out += "^(" + above + ")"
		}
		if strings.TrimSpace(below) != "" {
			out += "_(" + below + ")"
		}
		return out
	}
	if text, ok := textCommands[name]; ok {
		return m.text(m.rawArgument(), text)
	}
	if size, ok := sizedDelimiters[name]; ok {
		// A delimiter sized by hand, as TeX's four steps.
		d := m.delimiter()
		if d == "" {
			return ""
		}
		return "lr(" + d + ", size: #" + size + ")"
	}
	if space, ok := mathSpaces[name]; ok {
		return space
	}
	switch name {
	case "frac":
		num := orEmpty(m.argument())
		return "frac(" + num + ", " + orEmpty(m.argument()) + ")"
	case "dfrac", "cfrac":
		// Display size, as in a displayed formula, even inside a line.
		num := orEmpty(m.argument())
		return "display(frac(" + num + ", " + orEmpty(m.argument()) + "))"
	case "tfrac":
		num := orEmpty(m.argument())
		return "inline(frac(" + num + ", " + orEmpty(m.argument()) + "))"
	case "binom":
		top := orEmpty(m.argument())
		return "binom(" + top + ", " + orEmpty(m.argument()) + ")"
	case "dbinom":
		top := orEmpty(m.argument())
		return "display(binom(" + top + ", " + orEmpty(m.argument()) + "))"
	case "tbinom":
		top := orEmpty(m.argument())
		return "inline(binom(" + top + ", " + orEmpty(m.argument()) + "))"
	case "sqrt":
		if index, ok := m.optional(); ok && index != "" {
			return "root(" + index + ", " + orEmpty(m.argument()) + ")"
		}
		return "sqrt(" + orEmpty(m.argument()) + ")"
	case "ce", "pu":
		return m.chemistry(m.rawArgument(), name == "pu")
	case "operatorname", "operatornamewithlimits":
		limits := name == "operatornamewithlimits"
		if strings.HasPrefix(m.rest(), "*") {
			m.at++
			limits = true
		}
		// The name is maths, set upright: "arg\,max" keeps its space and
		// "SpO_2" its subscript.
		label := "upright(" + orEmpty(m.argument()) + ")"
		if limits {
			return "op(" + label + ", limits: #true)"
		}
		return "op(" + label + ")"
	case "mathop":
		return "op(" + orEmpty(m.argument()) + ")"
	case "left":
		return m.leftRight()
	case "middle":
		if d := m.delimiter(); d != "" {
			return "mid(" + d + ")"
		}
		return ""
	case "right":
		// A \right with no \left: its delimiter alone.
		return orEmpty(m.delimiter())
	case "begin":
		return m.environment(strings.TrimSpace(m.rawArgument()))
	case "end":
		// An \end with no \begin: drop it and its name.
		m.rawArgument()
		return ""
	case "overbrace", "underbrace", "overbracket", "underbracket":
		body := orEmpty(m.argument())
		m.skipSpace()
		script := "^"
		if strings.HasPrefix(name, "under") {
			script = "_"
		}
		if strings.HasPrefix(m.rest(), script) {
			m.at++
			return name + "(" + body + ", " + orEmpty(m.argument()) + ")"
		}
		return name + "(" + body + ")"
	case "overset", "stackrel":
		over := orEmpty(m.argument())
		return "limits(" + orEmpty(m.argument()) + ")^(" + over + ")"
	case "underset":
		under := orEmpty(m.argument())
		return "limits(" + orEmpty(m.argument()) + ")_(" + under + ")"
	case "cancel":
		return "cancel(" + orEmpty(m.argument()) + ")"
	case "bcancel":
		return "cancel(" + orEmpty(m.argument()) + ", inverted: #true)"
	case "xcancel":
		return "cancel(" + orEmpty(m.argument()) + ", cross: #true)"
	case "sout":
		return "cancel(" + orEmpty(m.argument()) + ", angle: #90deg)"
	case "boxed":
		// boxed is the template's (answer.typ): a framed formula.
		return "boxed(" + orEmpty(m.argument()) + ")"
	case "fbox":
		return "boxed(" + orEmpty(m.text(m.rawArgument(), "")) + ")"
	case "colorbox":
		colour, known := colourOf(m.rawArgument())
		body := orEmpty(m.text(m.rawArgument(), ""))
		if !known {
			return "boxed(" + body + ")"
		}
		return "shaded(" + colour + ", " + body + ")"
	case "fcolorbox":
		m.rawArgument()
		colour, known := colourOf(m.rawArgument())
		body := orEmpty(m.text(m.rawArgument(), ""))
		if !known {
			return "boxed(" + body + ")"
		}
		return "shaded(" + colour + ", " + body + ", framed: #true)"
	case "textcolor":
		colour, known := colourOf(m.rawArgument())
		body := orEmpty(m.argument())
		if !known {
			return body
		}
		return "mcolour(" + colour + ", " + body + ")"
	case "not":
		return m.negation()
	case "pmod":
		return "quad paren.l upright(\"mod\") thin " + orEmpty(m.argument()) + " paren.r"
	case "pod":
		return "quad paren.l " + orEmpty(m.argument()) + " paren.r"
	case "mod":
		return "quad upright(\"mod\") thin"
	case "tag":
		// The equation's own number, set after it, as KaTeX sets it at
		// the right.
		literal := strings.HasPrefix(m.rest(), "*")
		if literal {
			m.at++
		}
		tag := orEmpty(m.text(m.rawArgument(), ""))
		if literal {
			return "wide " + tag
		}
		return "wide paren.l " + tag + " paren.r"
	case "phantom", "hphantom", "vphantom":
		// phantom and its kind are the template's: the space of what is
		// in them, with nothing drawn.
		return name + "(" + orEmpty(m.argument()) + ")"
	case "smash", "mathclap", "mathllap", "mathrlap", "vcenter", "mathstrut":
		if name == "smash" {
			m.rawOptional()
		}
		if name == "mathstrut" {
			return ""
		}
		return m.argument()
	case "clap", "llap", "rlap", "raisebox":
		if name == "raisebox" {
			m.rawArgument()
		}
		return m.text(m.rawArgument(), "")
	case "href":
		// A link inside a formula: its words. A PDF of the answer is not
		// where a formula's link is followed.
		m.rawArgument()
		return m.argument()
	case "url":
		return m.text(m.rawArgument(), "mtexttt")
	case "htmlClass", "htmlId", "htmlStyle", "htmlData":
		m.rawArgument()
		return m.argument()
	case "includegraphics":
		// A picture by its address: named, never fetched.
		m.rawOptional()
		m.rawArgument()
		return `"[image]"`
	case "verb":
		return m.verbatim()
	case "hspace", "hskip", "kern", "mkern", "mskip":
		if strings.HasPrefix(m.rest(), "*") {
			m.at++
		}
		return horizontalSpace(m.length(name == "hspace"))
	case "label", "vspace":
		if strings.HasPrefix(m.rest(), "*") {
			m.at++
		}
		m.rawArgument()
		return ""
	case "substack":
		// The lines of a \substack under a sum: each on a line of its own.
		return m.sub(m.rawArgument()).sequence(stopEnd)
	case "TeX", "LaTeX", "KaTeX":
		return "mtext(" + typstString(name) + ")"
	case "newcommand", "renewcommand", "providecommand", "def", "gdef", "edef", "xdef", "let", "futurelet":
		m.define(name)
		return ""
	case "message", "errmessage":
		m.rawArgument()
		return ""
	case "show", "expandafter", "noexpand":
		// TeX's programming, which draws nothing.
		return ""
	case "c":
		// A cedilla goes under its letter, where Typst's accents do not:
		// on one letter it is that letter with the cedilla.
		base := m.rawArgument()
		if r, size := utf8.DecodeRuneInString(base); size == len(base) && unicode.IsLetter(r) {
			return typstString(norm.NFC.String(base + "\u0327"))
		}
		return m.sub(base).sequence(stopEnd)
	case "textcircled":
		return typstString(circled(m.rawArgument()))
	}
	// Not a command these files know: shown as typed, so the reader sees
	// it rather than a gap.
	return typstString(`\` + name)
}

// expand translates a macro: its body (this package's own LaTeX) with
// each #n replaced by the n-th argument as written.
func (m *maths) expand(macro mathMacro) string {
	args := make([]string, macro.args)
	for i := range args {
		args[i] = m.rawArgument()
	}
	if *m.expanded >= maxExpansions || m.depth >= mathsDepth {
		return typstString(strings.Join(args, " "))
	}
	*m.expanded++
	body := macro.body
	for i, arg := range args {
		if macro.set {
			// \set and \Set write their bar as \mid, so the set's
			// condition is spaced as a relation.
			arg = strings.ReplaceAll(arg, "|", `\mid `)
		}
		body = strings.ReplaceAll(body, "#"+strconv.Itoa(i+1), "{"+arg+"}")
	}
	return strings.TrimSpace(m.sub(body).sequence(stopEnd))
}

// negation is "\not" and what follows it: the negated character where
// Unicode has one, "\not\in" as ∉; or the next item struck through.
func (m *maths) negation() string {
	m.skipSpace()
	next := m.peekNegated()
	if negated, ok := mathNegations[next]; ok {
		m.at += len(next)
		return negated
	}
	var base rune
	if strings.HasPrefix(next, `\`) {
		if s, ok := katexSymbols[next[1:]]; ok {
			base = s.char
		}
	} else if r, _ := utf8.DecodeRuneInString(next); r >= utf8.RuneSelf {
		base = r
	}
	if base != 0 {
		if composed := []rune(norm.NFC.String(string(base) + "̸")); len(composed) == 1 {
			m.at += len(next)
			return `class("relation", ` + string(composed[0]) + ")"
		}
	}
	return "cancel(" + orEmpty(m.argument()) + ")"
}

// peekNegated is what follows "\not": "=", or a command such as "\in".
func (m *maths) peekNegated() string {
	if m.at >= len(m.src) {
		return ""
	}
	if m.src[m.at] == '\\' {
		return `\` + m.peekCommand()
	}
	_, size := utf8.DecodeRuneInString(m.src[m.at:])
	return m.src[m.at : m.at+size]
}

// verbatim is \verb|…|: its text, as code.
func (m *maths) verbatim() string {
	if strings.HasPrefix(m.rest(), "*") {
		m.at++
	}
	if m.at >= len(m.src) {
		return ""
	}
	delimiter, size := utf8.DecodeRuneInString(m.src[m.at:])
	m.at += size
	end := strings.IndexRune(m.rest(), delimiter)
	if end < 0 {
		end = len(m.rest())
	}
	text := m.rest()[:end]
	m.at = min(len(m.src), m.at+end+size)
	return "mtexttt(" + typstString(text) + ")"
}

// length reads the length of a spacing command: braced for \hspace,
// written straight after the others ("\kern-2mu").
func (m *maths) length(braced bool) string {
	if braced {
		return m.rawArgument()
	}
	m.skipSpace()
	start := m.at
	for m.at < len(m.src) && strings.IndexByte("+-.0123456789", m.src[m.at]) >= 0 {
		m.at++
	}
	m.skipSpace()
	for m.at < len(m.src) && isASCIILetter(m.src[m.at]) && m.at-start < 12 {
		m.at++
	}
	return m.src[start:m.at]
}

// horizontalSpace is a TeX length as Typst's h(), in em: "1em", "-3mu",
// "0.5cm". A length it cannot read, or one wider than a few words, is no
// space at all rather than a guess.
func horizontalSpace(length string) string {
	length = strings.ReplaceAll(strings.TrimSpace(length), " ", "")
	unit := strings.TrimLeft(length, "+-.0123456789")
	value, err := strconv.ParseFloat(strings.TrimSuffix(length, unit), 64)
	if err != nil {
		return ""
	}
	perEm := map[string]float64{"em": 1, "mu": 1.0 / 18, "ex": 0.431, "pt": 0.1, "mm": 0.2845, "cm": 2.845, "in": 7.227, "bp": 0.1004, "pc": 1.2}[unit]
	em := value * perEm
	if perEm == 0 || em == 0 || em > 10 || em < -10 {
		return ""
	}
	return "#h(" + strconv.FormatFloat(em, 'f', 4, 64) + "em)"
}

// leftRight is "\left( … \right)": Typst's lr, which sizes the pair to
// what is between them. A missing \right closes at the end of the group.
func (m *maths) leftRight() string {
	open := m.delimiter()
	inner := m.nested(func() string { return m.sequence(stopRight | stopBrace | stopEnvEnd) })
	closing := ""
	if m.peekCommand() == "right" && strings.HasPrefix(m.rest(), `\right`) {
		m.at += len(`\right`)
		closing = m.delimiter()
	}
	parts := strings.TrimSpace(strings.Join([]string{open, inner, closing}, " "))
	if parts == "" {
		return ""
	}
	return "lr(" + parts + ")"
}

// delimiter is the delimiter after \left, \right or \big: a symbol name,
// or "" for "." (no delimiter).
func (m *maths) delimiter() string {
	m.skipSpace()
	if m.at >= len(m.src) {
		return ""
	}
	if m.src[m.at] == '\\' {
		name := m.peekCommand()
		m.at += 1 + len(name)
		if d, ok := mathDelimiters[`\`+name]; ok {
			return d
		}
		if s, ok := mathSymbols[name]; ok {
			return s
		}
		if s, ok := katexSymbols[name]; ok {
			return string(s.char)
		}
		return ""
	}
	r, size := utf8.DecodeRuneInString(m.src[m.at:])
	m.at += size
	if d, ok := mathDelimiters[string(r)]; ok {
		return d
	}
	return character(r)
}

// environment translates "\begin{name} … \end{name}".
func (m *maths) environment(name string) string {
	base := strings.TrimSuffix(name, "*")
	align := ""
	var vlines []int
	switch base {
	case "array", "darray", "subarray":
		// The column specification: "|" draws a line between two
		// columns, and the letters say how each column is aligned.
		align, vlines = columnSpec(m.rawArgument())
	case "alignat", "alignedat":
		// The number of column pairs, which Typst works out itself.
		m.rawArgument()
	case "matrix", "pmatrix", "bmatrix", "Bmatrix", "vmatrix", "Vmatrix":
		if strings.HasSuffix(name, "*") {
			if spec, ok := m.rawOptional(); ok {
				align, _ = columnSpec(spec)
			}
		}
	case "CD":
		return m.commutativeDiagram()
	}
	rows, hlines := m.rows()
	switch base {
	case "matrix", "pmatrix", "bmatrix", "Bmatrix", "vmatrix", "Vmatrix", "smallmatrix", "array", "darray", "subarray":
		delim := map[string]string{
			"pmatrix": `"("`, "bmatrix": `"["`, "Bmatrix": `"{"`, "vmatrix": `"|"`, "Vmatrix": `"‖"`,
		}[base]
		if delim == "" {
			delim = "#none"
		}
		// KaTeX's gaps: a column apart by 1em, rows as in an array.
		options := "delim: " + delim + ", column-gap: #1em, row-gap: #0.4em"
		if align != "" {
			options += ", align: #" + align
		}
		if augment := augmentation(hlines, vlines, len(rows)); augment != "" {
			options += ", augment: #" + augment
		}
		matrix := "mat(" + options + ", " + matrixRows(rows) + ")"
		if base == "smallmatrix" || base == "subarray" {
			return "script(" + matrix + ")"
		}
		return matrix
	case "cases", "dcases", "rcases", "drcases":
		reverse := ""
		if base == "rcases" || base == "drcases" {
			reverse = "reverse: #true, "
		}
		display := base == "dcases" || base == "drcases"
		return "cases(" + reverse + strings.Join(nonEmpty(rows, func(cells []string) string {
			if display {
				for i, cell := range cells {
					if strings.TrimSpace(cell) != "" {
						cells[i] = "display(" + cell + ")"
					}
				}
			}
			// The condition starts 1em after the value, as KaTeX sets it.
			return strings.Join(cells, " & quad ")
		}), ", ") + ")"
	}
	// aligned, align, alignat, gathered, split, equation and the rest:
	// lines with their alignment points (none in gather), set as display
	// maths in a box of their own (maligned, answer.typ) so that they keep
	// their alignment inside brackets and beside other maths, centred on
	// the maths' axis as KaTeX centres them.
	separator := " & "
	if base == "gather" || base == "gathered" {
		separator = " "
	}
	// KaTeX numbers the lines of the environments that are not starred
	// and not the inner ones: (1), (2)… for each formula.
	numbered := !strings.HasSuffix(name, "*") && (base == "align" || base == "alignat" || base == "gather" || base == "equation")
	line := 0
	return "maligned(" + strings.Join(nonEmpty(rows, func(cells []string) string {
		text := strings.Join(cells, separator)
		if numbered && !strings.Contains(text, "wide paren.l") {
			line++
			text += " wide paren.l " + strconv.Itoa(line) + " paren.r"
		}
		return text
	}), " #linebreak() ") + ")"
}

// columnSpec reads an array's column specification ("cc|l", "@{}r|l@{}"):
// the alignment all its columns share (Typst's mat aligns all alike), or
// "" when they differ, and the columns a vertical line follows.
func columnSpec(spec string) (string, []int) {
	var aligns []byte
	var lines []int
	for i := 0; i < len(spec); i++ {
		switch c := spec[i]; c {
		case 'l', 'c', 'r':
			aligns = append(aligns, c)
		case 'p', 'm', 'b':
			aligns = append(aligns, 'l')
		case '|', ':':
			if len(aligns) > 0 && (len(lines) == 0 || lines[len(lines)-1] != len(aligns)) {
				lines = append(lines, len(aligns))
			}
		case '@', '!', '{':
			// "@{…}" and "!{…}" put something between columns, and "p{…}"
			// gives a width: skip the braces.
			if c != '{' {
				i++
			}
			if i < len(spec) && spec[i] == '{' {
				depth := 0
				for ; i < len(spec); i++ {
					if spec[i] == '{' {
						depth++
					} else if spec[i] == '}' {
						depth--
						if depth == 0 {
							break
						}
					}
				}
			}
		}
	}
	// A line after the last column is the array's edge, which a matrix
	// does not draw.
	if len(lines) > 0 && lines[len(lines)-1] == len(aligns) {
		lines = lines[:len(lines)-1]
	}
	align := ""
	for i, a := range aligns {
		if i > 0 && a != aligns[0] {
			return "", lines
		}
	}
	if len(aligns) > 0 {
		align = map[byte]string{'l': "left", 'c': "center", 'r': "right"}[aligns[0]]
	}
	return align, lines
}

// augmentation is a matrix's lines as Typst's augment: the rows a
// horizontal line follows and the columns a vertical one follows. Lines on
// the matrix's edge are left out.
func augmentation(hlines, vlines []int, rows int) string {
	var h []string
	for _, row := range hlines {
		if row > 0 && row < rows {
			h = append(h, strconv.Itoa(row))
		}
	}
	var v []string
	for _, column := range vlines {
		if column > 0 {
			v = append(v, strconv.Itoa(column))
		}
	}
	if len(h) == 0 && len(v) == 0 {
		return ""
	}
	var parts []string
	if len(h) > 0 {
		parts = append(parts, "hline: ("+strings.Join(h, ", ")+",)")
	}
	if len(v) > 0 {
		parts = append(parts, "vline: ("+strings.Join(v, ", ")+",)")
	}
	return "(" + strings.Join(parts, ", ") + ", stroke: 0.5pt)"
}

// commutativeDiagram is a CD environment, read as lines: its arrows
// ("@>a>>", "@VVV") as arrows with their labels, one line a row. Typst has
// no diagram of objects on a grid, so the objects and arrows of a row are
// set one after another; the meaning is kept, the grid is not.
func (m *maths) commutativeDiagram() string {
	end := strings.Index(m.rest(), `\end{CD}`)
	if end < 0 {
		end = len(m.rest())
	}
	body := m.rest()[:end]
	m.at = min(len(m.src), m.at+end+len(`\end{CD}`))
	var lines []string
	for _, row := range strings.Split(body, `\\`) {
		var b strings.Builder
		for i := 0; i < len(row); i++ {
			if row[i] != '@' || i+1 >= len(row) {
				b.WriteByte(row[i])
				continue
			}
			kind := row[i+1]
			switch kind {
			case '>', '<', 'V', 'A':
				// "@>above>below>": two labels between three marks.
				labels := strings.SplitN(row[i+2:], string(kind), 3)
				if len(labels) < 3 {
					b.WriteString(row[i:])
					i = len(row)
					continue
				}
				command := map[byte]string{'>': `\xrightarrow`, '<': `\xleftarrow`, 'V': `\Big\downarrow`, 'A': `\Big\uparrow`}[kind]
				if kind == '>' || kind == '<' {
					b.WriteString(command + "[" + labels[1] + "]{" + labels[0] + "}")
				} else {
					// A column's arrows stand apart, as the grid would set them.
					b.WriteString(`{\scriptstyle ` + labels[0] + `}` + command + `{\scriptstyle ` + labels[1] + `}\qquad `)
				}
				i += 2 + len(labels[0]) + 1 + len(labels[1])
			case '=':
				b.WriteString(` = `)
				i++
			case '|':
				b.WriteString(`\Vert `)
				i++
			case '.':
				i++
			default:
				b.WriteByte(row[i])
			}
		}
		if line := strings.TrimSpace(m.sub(b.String()).sequence(stopEnd)); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "maligned(" + strings.Join(lines, " #linebreak() ") + ")"
}

// rows reads an environment's body up to its \end, as rows of cells, and
// the rows a \hline comes before.
func (m *maths) rows() ([][]string, []int) {
	var rows [][]string
	var hlines []int
	var cells []string
	var cell []string
	flushCell := func() {
		cells = append(cells, strings.Join(cell, " "))
		cell = nil
	}
	flushRow := func() {
		flushCell()
		rows = append(rows, cells)
		cells = nil
	}
	m.depth++
	defer func() { m.depth-- }()
	for m.at < len(m.src) {
		if m.depth > mathsDepth {
			cell = append(cell, typstString(m.rest()))
			m.at = len(m.src)
			break
		}
		if len(cells) == 0 && len(cell) == 0 {
			// A rule between rows: \hline, \hdashline, \cline{2-3}.
			m.skipSpace()
			if name := m.peekCommand(); strings.HasPrefix(m.rest(), `\`) && (name == "hline" || name == "hdashline" || name == "cline") {
				m.at += 1 + len(name)
				if name == "cline" {
					m.rawArgument()
				}
				hlines = append(hlines, len(rows))
				continue
			}
		}
		// Each cell is a sequence, ended by "&", "\\" or "\end".
		item := m.cellSequence()
		if item != "" {
			cell = append(cell, item)
		}
		if m.at >= len(m.src) {
			break
		}
		switch {
		case m.src[m.at] == '&':
			m.at++
			flushCell()
		case strings.HasPrefix(m.rest(), `\\`):
			m.at += 2
			m.skipOptional()
			flushRow()
		case strings.HasPrefix(m.rest(), `\end`):
			m.at += len(`\end`)
			m.rawArgument()
			flushRow()
			return trimRows(rows), hlines
		case m.src[m.at] == '}':
			// The group around the environment closed first.
			flushRow()
			return trimRows(rows), hlines
		}
	}
	flushRow()
	return trimRows(rows), hlines
}

// cellSequence is sequence for one cell: it stops at "&", "\\" and "\end"
// rather than taking them as items.
func (m *maths) cellSequence() string {
	var parts []string
	for m.at < len(m.src) {
		c := m.src[m.at]
		if c == '&' || c == '}' || strings.HasPrefix(m.rest(), `\\`) || strings.HasPrefix(m.rest(), `\end`) {
			break
		}
		// One item at a time through sequence, by bounding it to the next
		// cell boundary.
		end := m.cellEnd()
		sub := &maths{src: m.src[m.at:end], depth: m.depth, expanded: m.expanded, defined: m.defined}
		parts = append(parts, sub.sequence(stopEnd))
		m.at = end
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// cellEnd is where the current cell ends: the next "&", "\\", "\end" or
// unmatched "}" at this level, skipping nested groups and environments.
func (m *maths) cellEnd() int {
	depth := 0
	envs := 0
	for i := m.at; i < len(m.src); i++ {
		switch c := m.src[i]; {
		case c == '\\':
			rest := m.src[i:]
			switch {
			case strings.HasPrefix(rest, `\begin`):
				envs++
			case strings.HasPrefix(rest, `\end`):
				if envs == 0 && depth == 0 {
					return i
				}
				envs--
			case strings.HasPrefix(rest, `\\`) && depth == 0 && envs == 0:
				return i
			}
			i++
		case c == '{':
			depth++
		case c == '}':
			if depth == 0 {
				return i
			}
			depth--
		case c == '&' && depth == 0 && envs == 0:
			return i
		}
	}
	return len(m.src)
}

// trimRows drops the empty last row a trailing "\\" leaves.
func trimRows(rows [][]string) [][]string {
	for len(rows) > 0 {
		last := rows[len(rows)-1]
		if strings.TrimSpace(strings.Join(last, "")) != "" {
			break
		}
		rows = rows[:len(rows)-1]
	}
	return rows
}

// matrixRows is rows as Typst's mat arguments: cells by commas, rows by
// semicolons, every row as long as the longest.
func matrixRows(rows [][]string) string {
	width := 0
	for _, row := range rows {
		width = max(width, len(row))
	}
	if width == 0 {
		return `""`
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		cells := make([]string, width)
		for i := range cells {
			cells[i] = `""`
			if i < len(row) && strings.TrimSpace(row[i]) != "" {
				cells[i] = row[i]
			}
		}
		out = append(out, strings.Join(cells, ", "))
	}
	return strings.Join(out, "; ")
}

func nonEmpty(rows [][]string, join func([]string) string) []string {
	var out []string
	for _, row := range rows {
		if line := strings.TrimSpace(join(row)); line != "" && line != "&" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return []string{`""`}
	}
	return out
}

func orEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return `""`
	}
	return s
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// character is one character of the formula that is not a letter, a digit
// or a command: a symbol from asciiMaths, the Typst name of a Unicode
// character a model typed directly ("α", "≤"), a symbol written as itself
// (barePlain), or else the character as a string. A string is upright,
// where a letter in maths is italic; a non-ASCII letter with no name is
// rare enough (a CJK word, an accented letter) that upright is right for
// it anyway.
func character(r rune) string {
	if r < utf8.RuneSelf {
		if name, ok := asciiMaths[byte(r)]; ok {
			return name
		}
	}
	if name, ok := unicodeMaths[r]; ok {
		return name
	}
	if r == utf8.RuneError || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
		return ""
	}
	if bareSymbol(r) {
		return string(r)
	}
	return typstString(string(r))
}

// bareSymbol says whether a character a model typed into a formula is
// written into the Typst as itself: a mathematical symbol, an arrow or a
// Greek letter, which Typst then spaces by its Unicode class (a relation
// as a relation) and sets in the maths face, as KaTeX does. Only
// characters outside ASCII, and not the few that Typst's maths reads as
// syntax: an opening bracket (it waits for its closing one, and a call's
// ")" cannot close it) or a root sign (√x is a root). TestBareSymbols
// compiles every character this lets through, inside a call.
func bareSymbol(r rune) bool {
	if r < utf8.RuneSelf || notBare[r] || unicode.Is(unicode.Ps, r) {
		return false
	}
	return unicode.Is(unicode.Sm, r) ||
		(r >= 0x2190 && r <= 0x21FF) || (r >= 0x27F0 && r <= 0x27FF) || (r >= 0x2900 && r <= 0x297F) ||
		(r >= 0x2A00 && r <= 0x2AFF) || (unicode.Is(unicode.Greek, r) && unicode.IsLetter(r))
}

// notBare are the characters Typst's maths parses as syntax that Unicode
// does not class as opening brackets (found by TestBareSymbols).
var notBare = map[rune]bool{'√': true, '∛': true, '∜': true, '⌈': true, '⌊': true, '⌜': true, '⌞': true, '⎰': true}

// define reads a definition (\newcommand{\name}[2]{body}, \def\name#1{body},
// \let\name\other) into the formula's macros. One it cannot read defines
// nothing, and its parts print as what they are.
func (m *maths) define(how string) {
	if strings.HasPrefix(m.rest(), "*") {
		m.at++
	}
	name := strings.TrimSpace(strings.Trim(m.rawArgument(), "{}"))
	if !strings.HasPrefix(name, `\`) || len(name) < 2 {
		return
	}
	name = name[1:]
	macro := mathMacro{}
	switch how {
	case "let", "futurelet":
		m.skipSpace()
		if strings.HasPrefix(m.rest(), "=") {
			m.at++
		}
		macro.body = m.rawArgument()
	case "def", "gdef", "edef", "xdef":
		// The parameters run to the body's brace: "#1#2".
		brace := strings.IndexByte(m.rest(), '{')
		if brace < 0 {
			return
		}
		macro.args = min(strings.Count(m.rest()[:brace], "#"), 9)
		m.at += brace
		macro.body = m.rawArgument()
	default:
		if count, ok := m.rawOptional(); ok {
			n, err := strconv.Atoi(strings.TrimSpace(count))
			if err != nil || n < 0 || n > 9 {
				return
			}
			macro.args = n
			// A default for the first argument is not read: the
			// argument is then always given.
			m.rawOptional()
		}
		macro.body = m.rawArgument()
	}
	m.defined[name] = macro
}

// circled is a letter or a digit in a circle (\textcircled{a} is ⓐ), or the
// text in brackets when Unicode has no circled form of it.
func circled(text string) string {
	r, size := utf8.DecodeRuneInString(text)
	if size == len(text) && size > 0 {
		switch {
		case r >= 'a' && r <= 'z':
			return string('ⓐ' + (r - 'a'))
		case r >= 'A' && r <= 'Z':
			return string('Ⓐ' + (r - 'A'))
		case r >= '1' && r <= '9':
			return string('①' + (r - '1'))
		case r == '0':
			return "⓪"
		}
	}
	return "(" + text + ")"
}

// closing is the ")" that close the calls an opening of a style or a
// switch leaves open ("upright(bold(", "mcolour(#rgb(\"#ff0000\"), ").
func closing(open string) string {
	return strings.Repeat(")", strings.Count(open, "(")-strings.Count(open, ")"))
}

// textSpaces are the spaces Typst's own space beside a word of text takes
// the place of.
var textSpaces = map[string]bool{"space": true, "thin": true, "med": true, "thick": true, "space.nobreak": true}

// isText says whether an item is a word of text (maths_text.go).
func isText(item string) bool {
	return strings.HasPrefix(item, "mtext")
}
