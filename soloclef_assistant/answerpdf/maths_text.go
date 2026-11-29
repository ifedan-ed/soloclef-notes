package answerpdf

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Words inside a formula: \text{…} and its kind. TeX reads them in text
// mode, where a backslash still starts a command: "50\%", "caf\'e",
// "if $x>0$", "\textbf{Step 1}". They are read here the same way, so the
// reader sees "50%" and "café", not the backslashes; the words are written
// as strings and the maths inside them as maths.

// text translates the argument of a text command: its words in the face
// style names (textCommands; "" for upright roman), with its maths.
func (m *maths) text(raw, style string) string {
	var pieces []string
	var run strings.Builder
	flush := func() {
		if run.Len() > 0 {
			pieces = append(pieces, textPiece(run.String(), style))
			run.Reset()
		}
	}
	for i := 0; i < len(raw); {
		c := raw[i]
		switch {
		case c == '$':
			// Maths inside the words: "if $x > 0$".
			end := strings.IndexByte(raw[i+1:], '$')
			if end < 0 {
				run.WriteByte('$')
				i++
				continue
			}
			flush()
			if m.depth < mathsDepth {
				if formula := strings.TrimSpace(m.sub(raw[i+1 : i+1+end]).sequence(stopEnd)); formula != "" {
					pieces = append(pieces, formula)
				}
			} else {
				pieces = append(pieces, typstString(raw[i+1:i+1+end]))
			}
			i += end + 2
		case c == '{' || c == '}':
			i++
		case c == '~':
			run.WriteRune(' ')
			i++
		case strings.HasPrefix(raw[i:], "---"):
			run.WriteRune('—')
			i += 3
		case strings.HasPrefix(raw[i:], "--"):
			run.WriteRune('–')
			i += 2
		case strings.HasPrefix(raw[i:], "``"):
			run.WriteRune('“')
			i += 2
		case strings.HasPrefix(raw[i:], "''"):
			run.WriteRune('”')
			i += 2
		case c == '`':
			run.WriteRune('‘')
			i++
		case c == '\\':
			name, size := textCommandAt(raw[i:])
			i += size
			if words, ok := textSymbols[name]; ok {
				run.WriteString(words)
				continue
			}
			if mark, ok := textAccents[name]; ok {
				base, used := textAccentBase(raw[i:])
				i += used
				run.WriteString(norm.NFC.String(base + mark))
				continue
			}
			if inner, ok := textCommands[name]; ok {
				arg, used := braced(raw[i:])
				i += used
				flush()
				if m.depth < mathsDepth {
					m.depth++
					if words := m.text(arg, combinedStyle(style, inner)); words != "" {
						pieces = append(pieces, words)
					}
					m.depth--
				}
				continue
			}
			// A command text mode does not know is shown as typed.
			run.WriteString(`\` + name)
		default:
			r, size := utf8.DecodeRuneInString(raw[i:])
			if r == utf8.RuneError && size <= 1 {
				r = '�'
			}
			run.WriteRune(r)
			i += size
		}
	}
	flush()
	return strings.Join(pieces, " ")
}

// textPiece is one run of words as a string in its face (mtext for upright
// roman: Latin Modern Roman, whose spaces are a text face's, where the maths
// face's are wider). The spaces at its ends are not written: Typst sets a
// word of text in a formula a space apart from the maths beside it, as
// "\text{if } x" is in KaTeX, and a written space would double that.
func textPiece(text, style string) string {
	if style == "" {
		style = "mtext"
	}
	words := strings.Trim(text, " ")
	if words == "" {
		return "space"
	}
	return style + "(" + typstString(words) + ")"
}

// combinedStyle is the face of words styled inside words already styled:
// bold inside italic is bold italic; otherwise the inner face wins, and
// upright roman ("") keeps the outer.
func combinedStyle(outer, inner string) string {
	switch {
	case inner == "":
		return outer
	case (outer == "mtextbf" && inner == "mtextit") || (outer == "mtextit" && inner == "mtextbf"):
		return "mtextbfit"
	}
	return inner
}

// textCommandAt is the command at the start of s (which starts with a
// backslash): its name and how many bytes it takes, with the spaces after
// a named one, which TeX drops.
func textCommandAt(s string) (string, int) {
	if len(s) < 2 {
		return "", len(s)
	}
	if !isASCIILetter(s[1]) {
		_, size := utf8.DecodeRuneInString(s[1:])
		return s[1 : 1+size], 1 + size
	}
	j := 1
	for j < len(s) && isASCIILetter(s[j]) {
		j++
	}
	name := s[1:j]
	for j < len(s) && s[j] == ' ' {
		j++
	}
	return name, j
}

// braced is the group at the start of s without its braces, or its first
// character, and how many bytes it takes.
func braced(s string) (string, int) {
	trimmed := strings.TrimLeft(s, " ")
	skipped := len(s) - len(trimmed)
	if trimmed == "" {
		return "", skipped
	}
	if trimmed[0] != '{' {
		_, size := utf8.DecodeRuneInString(trimmed)
		return trimmed[:size], skipped + size
	}
	depth := 0
	for i := 0; i < len(trimmed); i++ {
		switch trimmed[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return trimmed[1:i], skipped + i + 1
			}
		}
	}
	return trimmed[1:], len(s)
}

// textAccentBase is the letter an accent marks ("e", "{e}", "\i"), and
// how many bytes it takes.
func textAccentBase(s string) (string, int) {
	arg, used := braced(s)
	if strings.HasPrefix(arg, `\`) {
		if name, _ := textCommandAt(arg); textSymbols[name] != "" {
			return textSymbols[name], used
		}
	}
	return arg, used
}

// textAccents are TeX's accents in text, by the combining character each
// adds to its letter: "\'e" is "é" once composed.
var textAccents = map[string]string{
	"'": "́", "`": "̀", "^": "̂", "\"": "̈", "~": "̃", "=": "̄", ".": "̇",
	"u": "̆", "v": "̌", "H": "̋", "r": "̊", "c": "̧", "k": "̨", "b": "̱", "d": "̣",
}

// textSymbols are the commands of text mode that stand for characters,
// and the spaces.
var textSymbols = map[string]string{
	"%": "%", "$": "$", "&": "&", "#": "#", "_": "_", "{": "{", "}": "}", " ": " ", "\\": " ",
	",": " ", ";": " ", ":": " ", ">": " ", "!": "", "/": "",
	"quad": " ", "qquad": "  ", "enspace": " ", "thinspace": " ", "space": " ",
	"textbackslash": "\\", "textasciitilde": "~", "textasciicircum": "^", "textbar": "|", "textless": "<",
	"textgreater": ">", "textendash": "–", "textemdash": "—", "textbullet": "•", "textdegree": "°", "degree": "°",
	"textellipsis": "…", "dots": "…", "ldots": "…", "textquoteleft": "‘", "textquoteright": "’",
	"textquotedblleft": "“", "textquotedblright": "”", "copyright": "©", "textcopyright": "©",
	"textregistered": "®", "texttrademark": "™", "pounds": "£", "textsterling": "£", "yen": "¥", "textyen": "¥",
	"euro": "€", "texteuro": "€", "S": "§", "P": "¶", "dag": "†", "ddag": "‡", "textdagger": "†",
	"textdaggerdbl": "‡", "ss": "ß", "o": "ø", "O": "Ø", "ae": "æ", "AE": "Æ", "oe": "œ", "OE": "Œ",
	"aa": "å", "AA": "Å", "i": "ı", "j": "ȷ", "l": "ł", "L": "Ł", "textunderscore": "_", "textdollar": "$",
	"textperthousand": "‰", "textmu": "µ", "checkmark": "✓", "textcircled": "", "TeX": "TeX", "LaTeX": "LaTeX",
	"KaTeX": "KaTeX",
}
