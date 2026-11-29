package answerpdf

import (
	"strings"
	"unicode/utf8"
)

// Chemistry: mhchem's \ce{…} and \pu{…}, as models write them for
// equations ("\ce{2H2 + O2 -> 2H2O}"). The chat's KaTeX does not load
// mhchem, so the chat shows these as an error in red; the PDF reads the
// common part of mhchem's notation so that the equation prints as one:
//
//   - a formula's element symbols upright, its digits as subscripts
//     ("H2O"), a leading number as the coefficient ("2H2O");
//   - charges: "^{2+}", "^2-", or a sign at a formula's end ("Na+", "Cl-");
//   - states "(aq)", "(s)", "(l)", "(g)" upright;
//   - arrows "->", "<-", "<->", "<=>", "<=>>", "<<=>", with text above and
//     below ("->[heat][cat.]"), and "^" and "v" on their own for a gas
//     given off and a precipitate;
//   - "+" between species, "*" or "." in a hydrate ("CuSO4*5H2O"), "-",
//     "=" and "#" between atoms as bonds;
//   - maths in "$…$" and commands ("\Delta", "\alpha") as maths.

// chemArrows are mhchem's arrows, longest first, by the Typst arrow each
// draws.
var chemArrows = []struct{ mark, arrow string }{
	{"<=>>", "harpoons.rtlb"}, {"<<=>", "harpoons.rtlb"}, {"<-->", "arrows.rl"}, {"<=>", "harpoons.rtlb"},
	{"<->", "arrow.l.r"}, {"->", "arrow.r"}, {"<-", "arrow.l"},
}

// chemistry translates the argument of \ce (or, units, of \pu).
func (m *maths) chemistry(raw string, units bool) string {
	if m.depth >= mathsDepth {
		return typstString(raw)
	}
	m.depth++
	defer func() { m.depth-- }()
	c := &chem{m: m, src: raw, units: units}
	c.read()
	return strings.Join(c.items, " ")
}

// chem is one \ce being read.
type chem struct {
	m     *maths
	src   string
	at    int
	units bool
	items []string
	// word holds the letters read since the last item, written as one
	// upright string when something else comes.
	word strings.Builder
	// inFormula says the item before is part of a formula (an element, a
	// group): a digit after it is a subscript, a sign at its end a charge.
	inFormula bool
	// preSup and preSub hold the scripts written before an element, for
	// flushWord; a second one of a kind replaces the first.
	preSup, preSub string
}

// flushWord writes the letters read as upright maths letters, one item
// a formula: as a string, Typst would set each piece of text a space apart
// from the next ("H₂ O").
func (c *chem) flushWord() {
	if c.word.Len() == 0 {
		return
	}
	item := uprightLetters(c.word.String())
	if pre := c.prescripts(); pre != "" {
		// Scripts written before the element (an isotope's mass and
		// number) go on its left.
		item = "attach(" + item + pre + ")"
	}
	c.items = append(c.items, item)
	c.word.Reset()
	c.inFormula = true
}

// uprightLetters is ASCII letters as upright maths letters. Anything else
// in word (which read never puts there) is left out, so that nothing but
// letters is ever written bare.
func uprightLetters(word string) string {
	var letters []string
	for i := 0; i < len(word); i++ {
		if isASCIILetter(word[i]) {
			letters = append(letters, word[i:i+1])
		}
	}
	return "upright(" + orEmpty(strings.Join(letters, " ")) + ")"
}

// attach puts a script on the item before, or, at the start of a species,
// keeps it for the element that follows ("^{14}_{6}C").
func (c *chem) attach(kind byte, script string) {
	if c.word.Len() == 0 && (!c.inFormula || len(c.items) == 0) {
		if kind == '^' {
			c.preSup = script
		} else {
			c.preSub = script
		}
		return
	}
	c.flushWord()
	c.items[len(c.items)-1] += string(kind) + "(" + script + ")"
}

func (c *chem) read() {
	for c.at < len(c.src) {
		rest := c.src[c.at:]
		ch := c.src[c.at]
		if arrow, mark, ok := chemArrowAt(rest); ok {
			c.flushWord()
			c.at += len(mark)
			c.arrow(arrow)
			continue
		}
		switch {
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '~':
			c.flushWord()
			c.at++
			// A quantity's number and unit ("300 K", "123 kJ") keep a thin
			// space; between species the plus and the arrows space them.
			if n := len(c.items); n > 0 && (c.units || strings.Trim(c.items[n-1], "0123456789.") == "") && c.at < len(c.src) && c.src[c.at] != ' ' {
				c.items = append(c.items, "thin")
			}
			c.inFormula = false
		case ch == '$':
			c.flushWord()
			end := strings.IndexByte(rest[1:], '$')
			if end < 0 {
				// A dollar with no closing one is a dollar. The word holds
				// only letters: it is written as maths letters.
				c.items = append(c.items, "dollar")
				c.at++
				continue
			}
			if formula := strings.TrimSpace(c.m.sub(rest[1 : 1+end]).sequence(stopEnd)); formula != "" {
				c.items = append(c.items, formula)
			}
			c.at += end + 2
		case ch == '\\':
			// A command (\alpha, \Delta, \pm…) is maths.
			c.flushWord()
			sub := c.m.sub(rest)
			if item := sub.command(); item != "" {
				c.items = append(c.items, item)
			}
			c.at += max(sub.at, 1)
			c.inFormula = false
		case ch == '{':
			// A group: read as part of the same species.
			c.flushWord()
			inner, used := braced(rest)
			c.at += used
			if inner != "" {
				c.items = append(c.items, c.m.chemistry(inner, c.units))
				c.inFormula = true
			}
		case ch == '}':
			c.at++
		case ch == '^' || ch == '_':
			alone := ch == '^' && c.standsAlone(c.at)
			c.at++
			if alone {
				// "^" on its own: a gas given off.
				c.flushWord()
				c.items = append(c.items, "arrow.t")
				continue
			}
			c.attach(ch, c.script())
		case ch == 'v' && c.word.Len() == 0 && c.standsAlone(c.at):
			// "v" on its own: a precipitate.
			c.at++
			c.items = append(c.items, "arrow.b")
		case ch == '+' || ch == '-':
			c.sign(ch)
		case ch >= '0' && ch <= '9':
			c.number()
		case ch == '(' || ch == '[':
			c.group()
		case ch == ')' || ch == ']':
			c.flushWord()
			c.items = append(c.items, asciiMaths[ch])
			c.at++
			c.inFormula = true
		case (ch == '*' || ch == '.') && c.inFormula && !c.units:
			// The dot of a hydrate (CuSO4*5H2O).
			c.flushWord()
			c.items = append(c.items, "dot.op")
			c.at++
			c.inFormula = false
		case (ch == '*' || ch == '.') && c.units:
			c.flushWord()
			c.items = append(c.items, "dot.op")
			c.at++
		case ch == '=' || ch == '#':
			// A double or triple bond.
			c.flushWord()
			bond := map[byte]string{'=': `class("normal", eq)`, '#': `class("normal", equiv)`}[ch]
			c.items = append(c.items, bond)
			c.at++
		case ch < utf8.RuneSelf && isASCIILetter(ch):
			c.word.WriteByte(ch)
			c.at++
		default:
			c.flushWord()
			r, size := utf8.DecodeRuneInString(rest)
			c.at += size
			if item := character(r); item != "" {
				c.items = append(c.items, item)
			}
			c.inFormula = false
		}
	}
	c.flushWord()
	if pre := c.prescripts(); pre != "" {
		// Scripts with nothing after them stay on an invisible base.
		c.items = append(c.items, `attach(""`+pre+")")
	}
}

// chemArrowAt is the arrow at the start of s, if one is.
func chemArrowAt(s string) (string, string, bool) {
	for _, a := range chemArrows {
		if strings.HasPrefix(s, a.mark) {
			return a.arrow, a.mark, true
		}
	}
	return "", "", false
}

// arrow writes a reaction arrow with what is written above and below it
// ("->[heat][cat.]"), stretched to fit them.
func (c *chem) arrow(arrow string) {
	above, below := c.bracket(), ""
	if above != "" {
		below = c.bracket()
	}
	out := "stretch(" + arrow + ", size: #(100% + 1.2em))"
	if above != "" {
		out += "^(" + above + ")"
	}
	if below != "" {
		out += "_(" + below + ")"
	}
	c.items = append(c.items, out)
	c.inFormula = false
}

// bracket reads "[…]" after an arrow: its text as chemistry, or "".
func (c *chem) bracket() string {
	if !strings.HasPrefix(c.src[c.at:], "[") {
		return ""
	}
	end := strings.IndexByte(c.src[c.at:], ']')
	if end < 0 {
		return ""
	}
	inner := c.src[c.at+1 : c.at+end]
	c.at += end + 1
	return orEmpty(c.m.chemistry(inner, c.units))
}

// standsAlone says whether the character at at stands on its own: a space
// or the end on both sides.
func (c *chem) standsAlone(at int) bool {
	before := at == 0 || c.src[at-1] == ' '
	after := at+1 >= len(c.src) || c.src[at+1] == ' '
	return before && after
}

// script reads a script's text: a group, or the characters up to a space
// ("^2+", "^{3-}"), with its signs as charges.
func (c *chem) script() string {
	rest := c.src[c.at:]
	var text string
	if strings.HasPrefix(rest, "{") {
		inner, used := braced(rest)
		c.at += used
		text = inner
	} else {
		end := strings.IndexAny(rest, " ()[]{}")
		if end < 0 {
			end = len(rest)
		}
		text = rest[:end]
		c.at += end
	}
	return orEmpty(charge(text))
}

// charge is a charge or a script as a string: its digits and signs, with
// a true minus sign.
func charge(text string) string {
	if text == "" {
		return ""
	}
	if strings.Trim(text, "0123456789+-.") == "" {
		return typstString(strings.ReplaceAll(text, "-", "−"))
	}
	return typstString(text)
}

// sign reads "+" or "-": a charge at the end of a formula ("Na+", "SO4 2-"
// is not one, "Cl-" is), a bond between atoms, or else a plus between two
// species.
func (c *chem) sign(ch byte) {
	end := c.at + 1
	nextIsWordEnd := end >= len(c.src) || strings.IndexByte(" )]}", c.src[end]) >= 0 || c.src[end] == ch
	if c.inFormula || c.word.Len() > 0 {
		if nextIsWordEnd {
			// A run of signs ("Fe+++") is one charge.
			run := c.at
			for run < len(c.src) && c.src[run] == ch {
				run++
			}
			c.attach('^', charge(c.src[c.at:run]))
			c.at = run
			return
		}
		if ch == '-' {
			// A single bond between atoms.
			c.flushWord()
			c.items = append(c.items, `class("normal", minus)`)
			c.at++
			c.inFormula = false
			return
		}
	}
	c.flushWord()
	c.items = append(c.items, map[byte]string{'+': "plus", '-': "minus"}[ch])
	c.at++
	c.inFormula = false
}

// number reads digits: a subscript after a formula ("H2"), else a
// coefficient or a quantity, with a decimal point or a fraction ("1/2").
func (c *chem) number() {
	start := c.at
	for c.at < len(c.src) && (c.src[c.at] >= '0' && c.src[c.at] <= '9' || (c.src[c.at] == '.' && c.at+1 < len(c.src) && c.src[c.at+1] >= '0' && c.src[c.at+1] <= '9')) {
		c.at++
	}
	digits := c.src[start:c.at]
	if (c.inFormula || c.word.Len() > 0) && !c.units {
		// Digits then a sign ("SO4^2-" written "SO42-") stay a subscript:
		// a charge is written with "^".
		c.attach('_', digits)
		return
	}
	c.flushWord()
	if c.at < len(c.src) && c.src[c.at] == '/' && c.at+1 < len(c.src) && c.src[c.at+1] >= '0' && c.src[c.at+1] <= '9' {
		c.at++
		denominator := c.at
		for c.at < len(c.src) && c.src[c.at] >= '0' && c.src[c.at] <= '9' {
			c.at++
		}
		c.items = append(c.items, "inline(frac("+digits+", "+c.src[denominator:c.at]+"))")
	} else {
		c.items = append(c.items, digits)
	}
	c.inFormula = false
}

// group reads "(…)" or "[…]": a state such as "(aq)" as upright words, or
// a part of a formula ("(OH)2", "[Fe(CN)6]").
func (c *chem) group() {
	rest := c.src[c.at:]
	if state, ok := chemState(rest); ok {
		c.flushWord()
		c.items = append(c.items, "upright(paren.l "+strings.Join(strings.Split(strings.Trim(state, "()"), ""), " ")+" paren.r)")
		c.at += len(state)
		c.inFormula = false
		return
	}
	c.flushWord()
	c.items = append(c.items, asciiMaths[rest[0]])
	c.at++
	c.inFormula = false
}

// chemState is a state of matter at the start of s, written in brackets.
func chemState(s string) (string, bool) {
	for _, state := range []string{"(aq)", "(s)", "(l)", "(g)", "(sol)", "(conc.)", "(dil.)", "(conc)", "(dil)"} {
		if strings.HasPrefix(s, state) {
			return state, true
		}
	}
	return "", false
}

// prescripts are the scripts kept for the next element as attach's
// arguments, and forgets them.
func (c *chem) prescripts() string {
	out := ""
	if c.preSup != "" {
		out += ", tl: " + c.preSup
	}
	if c.preSub != "" {
		out += ", bl: " + c.preSub
	}
	c.preSup, c.preSub = "", ""
	return out
}
