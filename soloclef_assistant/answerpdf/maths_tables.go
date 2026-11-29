package answerpdf

import "strings"

// asciiMaths names the ASCII characters with a meaning in Typst's maths
// syntax, so none is ever written bare. Letters and digits are written
// as they are (sequence); everything else is here.
var asciiMaths = map[byte]string{
	'+': "plus", '-': "minus", '=': "eq", '<': "lt", '>': "gt", '*': "ast",
	'/': "slash", '(': "paren.l", ')': "paren.r", '[': "bracket.l", ']': "bracket.r",
	'|': `class("normal", bar.v)`, ',': "comma", ';': "semi", ':': "colon", '.': "dot.basic",
	'!': "excl", '?': "quest", '~': "space.nobreak", '"': `"\""`, '#': "hash",
	'$': "dollar", '%': "percent", '@': `"@"`, '`': "grave", '\\': "backslash",
}

// mathDelimiters are what \left, \right and \big may name.
var mathDelimiters = map[string]string{
	"(": "paren.l", ")": "paren.r", "[": "bracket.l", "]": "bracket.r",
	"|": "bar.v", "/": "slash", ".": "", "<": "chevron.l", ">": "chevron.r",
	`\{`: "brace.l", `\}`: "brace.r", `\|`: "bar.v.double", `\lbrace`: "brace.l", `\rbrace`: "brace.r",
	`\langle`: "chevron.l", `\rangle`: "chevron.r", `\lvert`: "bar.v", `\rvert`: "bar.v",
	`\lVert`: "bar.v.double", `\rVert`: "bar.v.double", `\vert`: "bar.v", `\Vert`: "bar.v.double",
	`\lfloor`: "floor.l", `\rfloor`: "floor.r", `\lceil`: "ceil.l", `\rceil`: "ceil.r",
	`\lbrack`: "bracket.l", `\rbrack`: "bracket.r", `\backslash`: "backslash",
	`\uparrow`: "arrow.t", `\downarrow`: "arrow.b",
}

// mathNegations are "\not" followed by a relation.
var mathNegations = map[string]string{
	"=": "eq.not", "<": "lt.not", ">": "gt.not", `\in`: "in.not", `\subset`: "subset.not",
	`\supset`: "supset.not", `\equiv`: "equiv.not", `\sim`: "tilde.not", `\approx`: "approx.not",
	`\le`: "lt.eq.not", `\leq`: "lt.eq.not", `\ge`: "gt.eq.not", `\geq`: "gt.eq.not",
	`\exists`: "exists.not", `\mid`: "divides.not", `\parallel`: "parallel.not",
}

// mathAccents take one argument and mark it: by Typst's accent of that
// name, or, as "accent:" and a character, by that character.
var mathAccents = map[string]string{
	"hat": "hat", "widehat": "hat", "tilde": "tilde", "widetilde": "tilde", "bar": "macron",
	"overline": "overline", "underline": "underline", "vec": "arrow", "overrightarrow": "arrow",
	"overleftarrow": "arrow.l", "overleftrightarrow": "arrow.l.r", "dot": "dot", "ddot": "dot.double", "dddot": "dot.triple",
	"acute": "acute", "grave": "grave", "breve": "breve", "check": "caron", "mathring": "circle",
	"widecheck": "caron", "overlinesegment": "overline", "underlinesegment": "underline", "underbar": "underline",
	// The accents of text, which KaTeX also draws in maths.
	"'": "acute", "`": "grave", "^": "hat", "\"": "dot.double", "~": "tilde", "=": "macron", ".": "dot",
	"u": "breve", "v": "caron", "r": "circle", "H": "accent:˝",
	"Overrightarrow": "accent:⇒", "overleftharpoon": "accent:↼", "overrightharpoon": "accent:⇀",
	"ddddot": "accent:⃜", "overgroup": "accent:⏠",
}

// underAccents are drawn under their argument, as a script set below it:
// Typst's accents go above.
var underAccents = map[string]string{
	"underleftarrow": "arrow.l", "underrightarrow": "arrow.r", "underleftrightarrow": "arrow.l.r",
	"utilde": "tilde.op", "undergroup": `"⏡"`,
}

// mathStyles set their argument in another style of type: each is the
// opening of the calls that set it, closed by as many ")". \mathbf is
// upright bold, as in TeX; Typst's bold alone is bold italic, which is
// \boldsymbol's.
var mathStyles = map[string]string{
	"mathrm": "upright(", "mathup": "upright(", "mathbf": "upright(bold(", "bold": "upright(bold(",
	"boldsymbol": "bold(", "bm": "bold(", "pmb": "bold(", "mathbfit": "bold(",
	"mathit": "italic(", "mathnormal": "italic(", "mathcal": "cal(", "mathscr": "scr(", "mathbb": "bb(", "Bbb": "bb(",
	"mathfrak": "frak(", "frak": "frak(", "mathsf": "upright(sans(", "mathsfit": "sans(italic(", "mathtt": "mono(",
}

// mathSwitches set the rest of their group, as the old font switches and
// the style and size commands do ({\bf x}, \displaystyle, \large).
var mathSwitches = map[string]string{
	"rm": "upright(", "sf": "upright(sans(", "tt": "mono(", "bf": "upright(bold(", "it": "italic(", "cal": "cal(",
	"displaystyle": "display(", "textstyle": "inline(", "scriptstyle": "script(", "scriptscriptstyle": "sscript(",
	// KaTeX's sizes, as factors of the text's size (msize, answer.typ).
	"tiny": "msize(#0.5, ", "sixptsize": "msize(#0.6, ", "scriptsize": "msize(#0.7, ", "footnotesize": "msize(#0.8, ",
	"small": "msize(#0.9, ", "normalsize": "msize(#1, ", "large": "msize(#1.2, ", "Large": "msize(#1.44, ",
	"LARGE": "msize(#1.728, ", "huge": "msize(#2.074, ", "Huge": "msize(#2.488, ",
}

// mathClasses space their argument as one kind of atom.
var mathClasses = map[string]string{
	"mathbin": "binary", "mathrel": "relation", "mathord": "normal", "mathopen": "opening",
	"mathclose": "closing", "mathpunct": "punctuation", "mathinner": "normal",
}

// textCommands set their argument as words, by the template's function
// for its face ("" for upright roman, which is mtext).
var textCommands = map[string]string{
	"text": "", "textrm": "", "textnormal": "", "textup": "", "textmd": "", "mbox": "", "hbox": "",
	"textbf": "mtextbf", "textit": "mtextit", "emph": "mtextit", "textsf": "mtextsf", "texttt": "mtexttt",
}

// sizedDelimiters are \big and its kind: a delimiter at one of TeX's four
// sizes.
var sizedDelimiters = func() map[string]string {
	sizes := map[string]string{"big": "1.2em", "Big": "1.8em", "bigg": "2.4em", "Bigg": "3em"}
	out := map[string]string{}
	for name, size := range sizes {
		for _, suffix := range []string{"", "l", "r", "m"} {
			out[name+suffix] = size
		}
	}
	return out
}()

// mathSpaces are the spacing commands that are not a symbol of Typst's,
// and the commands that draw nothing at all ("").
var mathSpaces = map[string]string{
	"!": "#h(-0.1667em)", "negthinspace": "#h(-0.1667em)", "negmedspace": "#h(-0.2222em)", "negthickspace": "#h(-0.2778em)",
	"enskip": "space.en", "nobreakspace": "space.nobreak",
	"allowbreak": "", "nobreak": "", "relax": "", "nonumber": "", "notag": "", "DOTSB": "", "DOTSI": "", "DOTSX": "",
	"displaylimits": "",
}

// extensibleArrows are \xrightarrow and its kind: the arrow each draws,
// stretched to its labels.
var extensibleArrows = map[string]string{
	"xrightarrow": "arrow.r", "xleftarrow": "arrow.l", "xleftrightarrow": "arrow.l.r",
	"xRightarrow": "arrow.r.double", "xLeftarrow": "arrow.l.double", "xLeftrightarrow": "arrow.l.r.double",
	"xhookrightarrow": "arrow.r.hook", "xhookleftarrow": "arrow.l.hook", "xmapsto": "arrow.r.bar",
	"xtwoheadrightarrow": "arrow.r.twohead", "xtwoheadleftarrow": "arrow.l.twohead",
	"xrightharpoonup": "harpoon.rt", "xrightharpoondown": "harpoon.rb", "xleftharpoonup": "harpoon.lt",
	"xleftharpoondown": "harpoon.lb", "xrightleftharpoons": "harpoons.rtlb", "xleftrightharpoons": "harpoons.ltrb",
	"xrightequilibrium": "harpoons.rtlb", "xleftequilibrium": "harpoons.ltrb",
	"xrightleftarrows": "arrows.rl", "xtofrom": "arrows.rl", "xlongequal": "eq",
}

// mathMacro is a command KaTeX defines in terms of others: its body, in
// LaTeX this package translates, with #1… for its arguments.
type mathMacro struct {
	args int
	body string
	// set says the arguments' bars are the set's "such that" (\set).
	set bool
}

// mathMacros are KaTeX's macros (its macros.js) that are not a symbol or
// a style of their own.
var mathMacros = map[string]mathMacro{
	// Capital Greek letters that look Latin are upright Latin letters.
	"Alpha": {0, `\mathrm{A}`, false}, "Beta": {0, `\mathrm{B}`, false}, "Epsilon": {0, `\mathrm{E}`, false},
	"Zeta": {0, `\mathrm{Z}`, false}, "Eta": {0, `\mathrm{H}`, false}, "Iota": {0, `\mathrm{I}`, false},
	"Kappa": {0, `\mathrm{K}`, false}, "Mu": {0, `\mathrm{M}`, false}, "Nu": {0, `\mathrm{N}`, false},
	"Omicron": {0, `\mathrm{O}`, false}, "Rho": {0, `\mathrm{P}`, false}, "Tau": {0, `\mathrm{T}`, false},
	"Chi":      {0, `\mathrm{X}`, false},
	"varGamma": {0, `\mathit{\Gamma}`, false}, "varDelta": {0, `\mathit{\Delta}`, false},
	"varTheta": {0, `\mathit{\Theta}`, false}, "varLambda": {0, `\mathit{\Lambda}`, false},
	"varXi": {0, `\mathit{\Xi}`, false}, "varPi": {0, `\mathit{\Pi}`, false}, "varSigma": {0, `\mathit{\Sigma}`, false},
	"varUpsilon": {0, `\mathit{\Upsilon}`, false}, "varPhi": {0, `\mathit{\Phi}`, false},
	"varPsi": {0, `\mathit{\Psi}`, false}, "varOmega": {0, `\mathit{\Omega}`, false},
	"thetasym": {0, `\vartheta`, false},
	// Number sets.
	"N": {0, `\mathbb{N}`, false}, "natnums": {0, `\mathbb{N}`, false}, "Z": {0, `\mathbb{Z}`, false},
	"R": {0, `\mathbb{R}`, false}, "Reals": {0, `\mathbb{R}`, false}, "reals": {0, `\mathbb{R}`, false},
	"Complex": {0, `\mathbb{C}`, false}, "cnums": {0, `\mathbb{C}`, false}, "Bbbk": {0, `\mathbb{k}`, false},
	// Other names for symbols.
	"alef": {0, `\aleph`, false}, "alefsym": {0, `\aleph`, false}, "bull": {0, `\bullet`, false},
	"clubs": {0, `\clubsuit`, false}, "diamonds": {0, `\diamondsuit`, false}, "hearts": {0, `\heartsuit`, false},
	"spades": {0, `\spadesuit`, false}, "empty": {0, `\emptyset`, false}, "exist": {0, `\exists`, false},
	"infin": {0, `\infty`, false}, "isin": {0, `\in`, false}, "image": {0, `\Im`, false}, "real": {0, `\Re`, false},
	"plusmn": {0, `\pm`, false}, "sdot": {0, `\cdot`, false}, "sect": {0, `\S`, false},
	"sub": {0, `\subset`, false}, "sube": {0, `\subseteq`, false}, "supe": {0, `\supseteq`, false},
	"weierp": {0, `\wp`, false}, "lang": {0, `\langle`, false}, "rang": {0, `\rangle`, false},
	"Dagger": {0, `\ddagger`, false}, "ddag": {0, `\ddagger`, false},
	"darr": {0, `\downarrow`, false}, "dArr": {0, `\Downarrow`, false}, "Darr": {0, `\Downarrow`, false},
	"uarr": {0, `\uparrow`, false}, "uArr": {0, `\Uparrow`, false}, "Uarr": {0, `\Uparrow`, false},
	"larr": {0, `\leftarrow`, false}, "lArr": {0, `\Leftarrow`, false}, "Larr": {0, `\Leftarrow`, false},
	"rarr": {0, `\rightarrow`, false}, "rArr": {0, `\Rightarrow`, false}, "Rarr": {0, `\Rightarrow`, false},
	"harr": {0, `\leftrightarrow`, false}, "lrarr": {0, `\leftrightarrow`, false},
	"hArr": {0, `\Leftrightarrow`, false}, "Harr": {0, `\Leftrightarrow`, false}, "lrArr": {0, `\Leftrightarrow`, false},
	"Lrarr":         {0, `\Leftrightarrow`, false},
	"textcopyright": {0, `\copyright`, false}, "textregistered": {0, `\circledR`, false},
	"dotsb": {0, `\cdots`, false}, "dotsi": {0, `\cdots`, false}, "dotsm": {0, `\cdots`, false},
	"dotsc": {0, `\ldots`, false}, "dotso": {0, `\ldots`, false}, "dotsx": {0, `\ldots`, false},
	"mathellipsis": {0, `\ldots`, false}, "angln": {0, `\angl n`, false},
	"phase": {1, `\angle #1`, false}, "TextOrMath": {2, `#2`, false},
	// Named operators.
	"injlim": {0, `\operatorname*{inj\,lim}`, false}, "projlim": {0, `\operatorname*{proj\,lim}`, false},
	"plim":      {0, `\operatorname*{plim}`, false},
	"varliminf": {0, `\operatorname*{\underline{lim}}`, false}, "varlimsup": {0, `\operatorname*{\overline{lim}}`, false},
	"varinjlim": {0, `\operatorname*{\underrightarrow{lim}}`, false}, "varprojlim": {0, `\operatorname*{\underleftarrow{lim}}`, false},
	// The colon relations: a colon and the relation beside it, as one.
	"colonapprox": {0, `\mathrel{:\approx}`, false}, "Colonapprox": {0, `\mathrel{::\approx}`, false},
	"colonsim": {0, `\mathrel{:\sim}`, false}, "Colonsim": {0, `\mathrel{::\sim}`, false},
	"coloneq": {0, `\mathrel{:-}`, false}, "Coloneq": {0, `\mathrel{::-}`, false},
	"Coloneqq": {0, `\mathrel{::=}`, false}, "Eqcolon": {0, `\mathrel{-::}`, false},
	"eqcolon": {0, `\mathrel{-:}`, false}, "Eqqcolon": {0, `\mathrel{=::}`, false},
	"approxcolon": {0, `\mathrel{\approx:}`, false}, "approxcoloncolon": {0, `\mathrel{\approx::}`, false},
	"simcolon": {0, `\mathrel{\sim:}`, false}, "simcoloncolon": {0, `\mathrel{\sim::}`, false},
	"dblcolon": {0, `\mathrel{::}`, false}, "coloncolon": {0, `\mathrel{::}`, false},
	"coloncolonapprox": {0, `\Colonapprox`, false}, "coloncolonequals": {0, `\Coloneqq`, false},
	"coloncolonminus": {0, `\Coloneq`, false}, "coloncolonsim": {0, `\Colonsim`, false},
	"colonequals": {0, `\coloneqq`, false}, "colonminus": {0, `\coloneq`, false},
	"equalscolon": {0, `\eqqcolon`, false}, "eqqcolon": {0, `\mathrel{=:}`, false}, "equalscoloncolon": {0, `\Eqqcolon`, false},
	"minuscolon": {0, `\eqcolon`, false}, "minuscoloncolon": {0, `\Eqcolon`, false},
	"ratio": {0, `\mathrel{:}`, false}, "vcentcolon": {0, `\mathrel{:}`, false}, "ordinarycolon": {0, `\mathord{:}`, false},
	// Quantum mechanics' brackets (KaTeX's braket macros), and sets.
	"bra": {1, `\langle #1 \vert`, false}, "ket": {1, `\vert #1 \rangle`, false},
	"braket": {1, `\langle #1 \rangle`, false},
	"Bra":    {1, `\left\langle #1 \right\vert`, false}, "Ket": {1, `\left\vert #1 \right\rangle`, false},
	"Braket": {1, `\left\langle #1 \right\rangle`, false},
	"set":    {1, `\{\, #1 \,\}`, true}, "Set": {1, `\left\{\, #1 \,\right\}`, true},
	// KaTeX's named colours, each a \textcolor.
	"red": {1, `\textcolor{#df0030}{#1}`, false}, "blue": {1, `\textcolor{#6495ed}{#1}`, false},
	"green": {1, `\textcolor{#28ae7b}{#1}`, false}, "gray": {1, `\textcolor{gray}{#1}`, false},
	"orange": {1, `\textcolor{#ffa500}{#1}`, false}, "pink": {1, `\textcolor{#ff00af}{#1}`, false},
	"purple": {1, `\textcolor{#9d38bd}{#1}`, false},
	"blueA":  {1, `\textcolor{#ccfaff}{#1}`, false}, "blueB": {1, `\textcolor{#80f6ff}{#1}`, false},
	"blueC": {1, `\textcolor{#63d9ea}{#1}`, false}, "blueD": {1, `\textcolor{#11accd}{#1}`, false},
	"blueE": {1, `\textcolor{#0c7f99}{#1}`, false}, "tealA": {1, `\textcolor{#94fff5}{#1}`, false},
	"tealB": {1, `\textcolor{#26edd5}{#1}`, false}, "tealC": {1, `\textcolor{#01d1c1}{#1}`, false},
	"tealD": {1, `\textcolor{#01a995}{#1}`, false}, "tealE": {1, `\textcolor{#208170}{#1}`, false},
	"greenA": {1, `\textcolor{#b6ffb0}{#1}`, false}, "greenB": {1, `\textcolor{#8af281}{#1}`, false},
	"greenC": {1, `\textcolor{#74cf70}{#1}`, false}, "greenD": {1, `\textcolor{#1fab54}{#1}`, false},
	"greenE": {1, `\textcolor{#0d923f}{#1}`, false}, "goldA": {1, `\textcolor{#ffd0a9}{#1}`, false},
	"goldB": {1, `\textcolor{#ffbb71}{#1}`, false}, "goldC": {1, `\textcolor{#ff9c39}{#1}`, false},
	"goldD": {1, `\textcolor{#e07d10}{#1}`, false}, "goldE": {1, `\textcolor{#a75a05}{#1}`, false},
	"redA": {1, `\textcolor{#fca9a9}{#1}`, false}, "redB": {1, `\textcolor{#ff8482}{#1}`, false},
	"redC": {1, `\textcolor{#f9685d}{#1}`, false}, "redD": {1, `\textcolor{#e84d39}{#1}`, false},
	"redE": {1, `\textcolor{#bc2612}{#1}`, false}, "maroonA": {1, `\textcolor{#ffbde0}{#1}`, false},
	"maroonB": {1, `\textcolor{#ff92c6}{#1}`, false}, "maroonC": {1, `\textcolor{#ed5fa6}{#1}`, false},
	"maroonD": {1, `\textcolor{#ca337c}{#1}`, false}, "maroonE": {1, `\textcolor{#9e034e}{#1}`, false},
	"purpleA": {1, `\textcolor{#ddd7ff}{#1}`, false}, "purpleB": {1, `\textcolor{#c6b9fc}{#1}`, false},
	"purpleC": {1, `\textcolor{#aa87ff}{#1}`, false}, "purpleD": {1, `\textcolor{#7854ab}{#1}`, false},
	"purpleE": {1, `\textcolor{#543b78}{#1}`, false}, "mintA": {1, `\textcolor{#f5f9e8}{#1}`, false},
	"mintB": {1, `\textcolor{#edf2df}{#1}`, false}, "mintC": {1, `\textcolor{#e0e5cc}{#1}`, false},
	"grayA": {1, `\textcolor{#f6f7f7}{#1}`, false}, "grayB": {1, `\textcolor{#f0f1f2}{#1}`, false},
	"grayC": {1, `\textcolor{#e3e5e6}{#1}`, false}, "grayD": {1, `\textcolor{#d6d8da}{#1}`, false},
	"grayE": {1, `\textcolor{#babec2}{#1}`, false}, "grayF": {1, `\textcolor{#888d93}{#1}`, false},
	"grayG": {1, `\textcolor{#626569}{#1}`, false}, "grayH": {1, `\textcolor{#3b3e40}{#1}`, false},
	"grayI": {1, `\textcolor{#21242c}{#1}`, false}, "kaBlue": {1, `\textcolor{#314453}{#1}`, false},
	"kaGreen": {1, `\textcolor{#71B307}{#1}`, false},
}

// colours are the CSS colour names a formula most often uses, by their
// value: \color{red}, \textcolor{teal}{…}.
var colours = map[string]string{
	"black": "000000", "white": "ffffff", "red": "ff0000", "green": "008000", "blue": "0000ff",
	"cyan": "00ffff", "magenta": "ff00ff", "yellow": "ffff00", "orange": "ffa500", "purple": "800080",
	"violet": "ee82ee", "pink": "ffc0cb", "brown": "a52a2a", "gray": "808080", "grey": "808080",
	"lightgray": "d3d3d3", "lightgrey": "d3d3d3", "darkgray": "a9a9a9", "darkgrey": "a9a9a9",
	"teal": "008080", "olive": "808000", "navy": "000080", "maroon": "800000", "lime": "00ff00",
	"gold": "ffd700", "indigo": "4b0082", "crimson": "dc143c", "darkred": "8b0000", "darkgreen": "006400",
	"darkblue": "00008b", "darkorange": "ff8c00", "forestgreen": "228b22", "royalblue": "4169e1",
	"steelblue": "4682b4", "skyblue": "87ceeb", "tomato": "ff6347", "salmon": "fa8072", "coral": "ff7f50",
	"firebrick": "b22222", "seagreen": "2e8b57", "slategray": "708090", "goldenrod": "daa520",
}

// colourOf is a colour of the formula as Typst code: a name from colours
// or a hex value ("#c00", "##ff0000", "ff0000"), checked character by
// character before it is written. False for anything else.
func colourOf(name string) (string, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if hex, ok := colours[name]; ok {
		return `#rgb("#` + hex + `")`, true
	}
	hex := strings.TrimLeft(name, "#")
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 || strings.Trim(hex, "0123456789abcdef") != "" {
		return "", false
	}
	return `#rgb("#` + hex + `")`, true
}

// typst is a KaTeX symbol as Typst: its character in its class. A large
// operator is left as itself, which Typst already sizes and scripts as
// one.
func (s katexSymbol) typst() string {
	char := string(s.char)
	if !bareSymbol(s.char) {
		// A bracket Typst would wait to see closed, or a character that is
		// not a mathematical symbol, is a string.
		char = typstString(char)
	}
	if s.class == "large" {
		return char
	}
	return `class("` + s.class + `", ` + char + ")"
}

// mathOperators are the named functions, set upright as Typst sets them.
var mathOperators = map[string]string{
	"sin": "sin", "cos": "cos", "tan": "tan", "cot": "cot", "sec": "sec", "csc": "csc",
	"arcsin": "arcsin", "arccos": "arccos", "arctan": "arctan", "sinh": "sinh", "cosh": "cosh",
	"tanh": "tanh", "coth": "coth", "log": "log", "ln": "ln", "lg": "lg", "exp": "exp",
	"lim": "lim", "liminf": "liminf", "limsup": "limsup", "max": "max", "min": "min",
	"sup": "sup", "inf": "inf", "det": "det", "gcd": "gcd", "lcm": "lcm", "arg": "arg",
	"deg": "deg", "dim": "dim", "ker": "ker", "hom": "hom", "Pr": "Pr", "tr": "tr",
	"bmod": `class("binary", upright("mod"))`, "argmax": `op("arg max", limits: #true)`, "argmin": `op("arg min", limits: #true)`,
	"Tr": `op("Tr")`, "sgn": `op("sgn")`, "erf": `op("erf")`, "Var": `op("Var")`, "Cov": `op("Cov")`, "E": `op("E")`,
	// KaTeX's other names, from the Russian and older traditions.
	"arcctg": `op("arcctg")`, "arctg": `op("arctg")`, "ch": `op("ch")`, "cosec": `op("cosec")`, "cotg": `op("cotg")`,
	"ctg": `op("ctg")`, "cth": `op("cth")`, "sh": `op("sh")`, "tg": `op("tg")`, "th": `op("th")`,
}

// mathSymbols are the commands that stand for one symbol, by LaTeX name.
// mathsSymbolsCompile (maths_test.go) compiles every one with Typst.
var mathSymbols = map[string]string{
	// Greek.
	"alpha": "alpha", "beta": "beta", "gamma": "gamma", "delta": "delta", "epsilon": "epsilon.alt",
	"varepsilon": "epsilon", "zeta": "zeta", "eta": "eta", "theta": "theta", "vartheta": "theta.alt",
	"iota": "iota", "kappa": "kappa", "lambda": "lambda", "mu": "mu", "nu": "nu", "xi": "xi",
	"omicron": "omicron", "pi": "pi", "varpi": "pi.alt", "rho": "rho", "varrho": "rho.alt", "sigma": "sigma",
	"varsigma": "sigma.alt", "tau": "tau", "upsilon": "upsilon", "phi": "phi.alt", "varphi": "phi",
	"chi": "chi", "psi": "psi", "omega": "omega", "Gamma": "Gamma", "Delta": "Delta", "Theta": "Theta",
	"Lambda": "Lambda", "Xi": "Xi", "Pi": "Pi", "Sigma": "Sigma", "Upsilon": "Upsilon", "Phi": "Phi",
	"Psi": "Psi", "Omega": "Omega", "digamma": "digamma",
	// Relations.
	"le": "lt.eq", "leq": "lt.eq", "ge": "gt.eq", "geq": "gt.eq", "leqslant": "lt.eq.slant", "geqslant": "gt.eq.slant",
	"ne": "eq.not", "neq": "eq.not", "ll": "lt.double", "gg": "gt.double", "approx": "approx", "sim": "tilde.op",
	"simeq": "tilde.eq", "cong": "tilde.equiv", "equiv": "equiv", "propto": "prop", "doteq": "eq.dot",
	"prec": "prec", "succ": "succ", "preceq": "prec.eq", "succeq": "succ.eq", "lesssim": "lt.tilde", "gtrsim": "gt.tilde",
	"in": "in", "notin": "in.not", "ni": "in.rev", "subset": "subset", "supset": "supset", "subseteq": "subset.eq",
	"supseteq": "supset.eq", "subsetneq": "subset.neq", "supsetneq": "supset.neq", "mid": "divides", "nmid": "divides.not",
	"parallel": "parallel", "perp": "perp", "models": `class("relation", ⊨)`, "vdash": "tack.r", "dashv": "tack.l", "coloneqq": "colon.eq",
	"triangleq": "eq.delta", "asymp": "asymp",
	// Operators.
	"pm": "plus.minus", "mp": "minus.plus", "times": "times", "div": "div", "cdot": "dot.op", "ast": "ast.op",
	"star": "star.op", "circ": "compose", "bullet": "bullet", "oplus": "plus.o", "ominus": "minus.o", "otimes": "times.o",
	"odot": "dot.o", "cup": "union", "cap": "inter", "setminus": "without", "smallsetminus": "without", "wedge": "and", "land": "and",
	"vee": "or", "lor": "or", "lnot": "not", "neg": "not", "uplus": "union.plus", "sqcup": "union.sq", "sqcap": "inter.sq",
	"dagger": "dagger", "ddagger": "dagger.double", "wr": "wreath", "amalg": "product.co",
	// Big operators.
	"sum": "sum", "prod": "product", "coprod": "product.co", "int": "integral", "iint": "integral.double",
	"iiint": "integral.triple", "oint": "integral.cont", "bigcup": "union.big", "bigcap": "inter.big",
	"bigoplus": "plus.o.big", "bigotimes": "times.o.big", "bigvee": "or.big", "bigwedge": "and.big", "bigsqcup": "union.sq.big",
	"oiint": "integral.surf", "oiiint": "integral.vol", "intop": "integral", "smallint": "inline(integral)",
	// Arrows.
	"to": "arrow.r", "rightarrow": "arrow.r", "leftarrow": "arrow.l", "gets": "arrow.l", "leftrightarrow": "arrow.l.r",
	"Rightarrow": "arrow.r.double", "Leftarrow": "arrow.l.double", "Leftrightarrow": "arrow.l.r.double",
	"implies": "thick arrow.r.double.long thick", "impliedby": "thick arrow.l.double.long thick", "iff": "thick arrow.l.r.double.long thick",
	"longrightarrow": "arrow.r.long", "longleftarrow": "arrow.l.long", "longleftrightarrow": "arrow.l.r.long",
	"Longrightarrow": "arrow.r.double.long", "Longleftarrow": "arrow.l.double.long", "Longleftrightarrow": "arrow.l.r.double.long",
	"mapsto": "arrow.r.bar", "longmapsto": "arrow.r.long.bar", "uparrow": "arrow.t", "downarrow": "arrow.b",
	"updownarrow": "arrow.t.b", "Uparrow": "arrow.t.double", "Downarrow": "arrow.b.double", "nearrow": "arrow.tr",
	"searrow": "arrow.br", "nwarrow": "arrow.tl", "swarrow": "arrow.bl", "hookrightarrow": "arrow.r.hook",
	"hookleftarrow": "arrow.l.hook", "rightleftharpoons": "harpoons.rtlb", "leftrightharpoons": "harpoons.ltrb",
	"rightharpoonup": "harpoon.rt", "rightharpoondown": "harpoon.rb", "leftharpoonup": "harpoon.lt", "leftharpoondown": "harpoon.lb",
	"rightleftarrows": "arrows.rl", "leftrightarrows": "arrows.lr", "leadsto": "arrow.r.squiggly",
	// Logic and sets.
	"forall": "forall", "exists": "exists", "nexists": "exists.not", "emptyset": "nothing", "varnothing": "nothing",
	"therefore": "therefore", "because": "because", "top": "top", "bot": "bot",
	// Miscellaneous.
	"infty": "infinity", "partial": "partial", "nabla": "nabla", "hbar": "planck", "hslash": "planck", "ell": "ell",
	"aleph": "aleph", "beth": "beth", "Re": "Re", "Im": "Im", "wp": `"℘"`, "prime": "prime", "angle": "angle",
	"measuredangle": "angle.arc", "triangle": `class("normal", triangle.stroked.t)`, "square": "square.stroked", "Box": "square.stroked",
	"degree": "degree", "circledR": "trademark.registered", "checkmark": "checkmark", "dag": "dagger",
	"dots": "dots.h", "ldots": "dots.h", "cdots": "dots.h.c", "vdots": "dots.v", "ddots": "dots.down",
	"imath": "dotless.i", "jmath": "dotless.j", "S": "section", "P": "pilcrow", "copyright": "copyright",
	"clubsuit": "suit.club", "diamondsuit": "suit.diamond.stroked", "heartsuit": "suit.heart.stroked", "spadesuit": "suit.spade",
	"flat": "flat", "sharp": "sharp", "natural": "natural", "lozenge": "lozenge.stroked",
	"surd": `"√"`, "complement": "complement", "Finv": `"Ⅎ"`, "mho": `"℧"`,
	// Delimiters written bare.
	"langle": "chevron.l", "rangle": "chevron.r", "lfloor": "floor.l", "rfloor": "floor.r", "lceil": "ceil.l",
	"rceil": "ceil.r", "lvert": `class("opening", bar.v)`, "rvert": `class("closing", bar.v)`,
	"lVert": `class("opening", bar.v.double)`, "rVert": `class("closing", bar.v.double)`,
	"vert": `class("normal", bar.v)`, "Vert": `class("normal", bar.v.double)`, "lbrace": "brace.l", "rbrace": "brace.r", "lbrack": "bracket.l",
	"rbrack": "bracket.r", "backslash": "backslash",
	// Escaped characters.
	"{": "brace.l", "}": "brace.r", "|": `class("normal", bar.v.double)`, "%": "percent", "$": "dollar", "#": "hash",
	"&": "amp", "_": "underscore",
	// Names KaTeX gives the plain characters, and the relations it draws as
	// one character with no command of its own.
	"lt": "lt", "gt": "gt", "lparen": "paren.l", "rparen": "paren.r", "colon": `class("punctuation", colon)`,
	"ldotp": `class("punctuation", dot.basic)`, "cdotp": `class("punctuation", dot.op)`, "lq": `"‘"`, "rq": `"’"`,
	"pounds": `"£"`, "mathsterling": `"£"`, "yen": `"¥"`, "maltese": `"✠"`,
	"gvertneqq": `class("relation", ≩)`, "lvertneqq": `class("relation", ≨)`, "ngeqq": `class("relation", ≱)`,
	"ngeqslant": `class("relation", ≱)`, "nleqq": `class("relation", ≰)`, "nleqslant": `class("relation", ≰)`,
	"notni": `class("relation", ∌)`, "nshortmid": `class("relation", ∤)`, "nshortparallel": `class("relation", ∦)`,
	"nsubseteqq": `class("relation", ⊈)`, "nsupseteqq": `class("relation", ⊉)`, "varsubsetneq": `class("relation", ⊊)`,
	"varsupsetneq": `class("relation", ⊋)`,
	"ulcorner":     `class("opening", "⌜")`, "urcorner": `class("closing", ⌝)`, "llcorner": `class("opening", "⌞")`,
	"lrcorner": `class("closing", ⌟)`, "AA": `"Å"`, "aa": `"å"`, "And": `class("binary", amp)`,
	"lBrace": `class("opening", "⦃")`, "rBrace": `class("closing", ⦄)`, "llbracket": `class("opening", "⟦")`,
	"rrbracket": `class("closing", ⟧)`, "angl": `"⌝"`,
	// Relations none of the faces has a glyph for, as the nearest that
	// draws: ⫅ as ⊆, ⫋ as ⊊, ⩞ as ⊼, ⦵ as ⊖.
	"subseteqq": "subset.eq", "supseteqq": "supset.eq", "subsetneqq": "subset.neq", "supsetneqq": "supset.neq",
	"varsubsetneqq": "subset.neq", "varsupsetneqq": "supset.neq", "doublebarwedge": `class("binary", ⊼)`,
	"minuso": `class("binary", ⊖)`,
	// Spaces.
	",": "thin", ":": "med", ">": "med", ";": "thick", " ": "space", "quad": "quad", "qquad": "wide",
	"enspace": "space.en", "thinspace": "thin", "medspace": "med", "thickspace": "thick", "space": "space",
}

// unicodeMaths names the characters a model types into a formula directly,
// so they keep the shape TeX gives the command (an italic α, a spaced ≤).
var unicodeMaths = func() map[rune]string {
	named := map[rune]string{}
	for _, pair := range []struct {
		r    rune
		name string
	}{
		{'α', "alpha"}, {'β', "beta"}, {'γ', "gamma"}, {'δ', "delta"}, {'ε', "epsilon"}, {'ϵ', "epsilon.alt"},
		{'ζ', "zeta"}, {'η', "eta"}, {'θ', "theta"}, {'ϑ', "theta.alt"}, {'ι', "iota"}, {'κ', "kappa"},
		{'λ', "lambda"}, {'μ', "mu"}, {'ν', "nu"}, {'ξ', "xi"}, {'π', "pi"}, {'ρ', "rho"}, {'σ', "sigma"},
		{'ς', "sigma.alt"}, {'τ', "tau"}, {'υ', "upsilon"}, {'φ', "phi"}, {'ϕ', "phi.alt"}, {'χ', "chi"},
		{'ψ', "psi"}, {'ω', "omega"}, {'Γ', "Gamma"}, {'Δ', "Delta"}, {'Θ', "Theta"}, {'Λ', "Lambda"},
		{'Ξ', "Xi"}, {'Π', "Pi"}, {'Σ', "Sigma"}, {'Φ', "Phi"}, {'Ψ', "Psi"}, {'Ω', "Omega"},
		{'≤', "lt.eq"}, {'≥', "gt.eq"}, {'≠', "eq.not"}, {'≈', "approx"}, {'≡', "equiv"}, {'∝', "prop"},
		{'±', "plus.minus"}, {'∓', "minus.plus"}, {'×', "times"}, {'÷', "div"}, {'·', "dot.op"}, {'⋅', "dot.op"},
		{'−', "minus"}, {'∞', "infinity"}, {'∂', "partial"}, {'∇', "nabla"}, {'∑', "sum"}, {'∏', "product"},
		{'∫', "integral"}, {'√', `"√"`}, {'∈', "in"}, {'∉', "in.not"}, {'⊂', "subset"}, {'⊆', "subset.eq"},
		{'∪', "union"}, {'∩', "inter"}, {'∀', "forall"}, {'∃', "exists"}, {'∅', "nothing"}, {'→', "arrow.r"},
		{'←', "arrow.l"}, {'↔', "arrow.l.r"}, {'⇒', "arrow.r.double"}, {'⇔', "arrow.l.r.double"}, {'°', "degree"},
		{'′', "prime"}, {'…', "dots.h"}, {'⋯', "dots.h.c"}, {'ℏ', "planck"}, {'ℓ', "ell"},
	} {
		named[pair.r] = pair.name
	}
	return named
}()
