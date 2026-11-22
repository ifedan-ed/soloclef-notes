package nextcloudtools

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// A vCard is read and changed here line by line, not decoded into a
// structure and written out again.
//
// Contacts are written by every phone and mail client there is, each with
// its own extensions (grouped Apple labels, photos, X- properties) and its
// own idea of escaping. A decode-and-encode round trip changes lines a
// change never meant to touch: a list of categories becomes one category,
// an escaped semicolon gains a backslash. So a change removes the lines of
// the properties it sets and adds new ones, and every other line goes back
// to the server exactly as it came.

// vline is one content line of a vCard, unfolded.
type vline struct {
	// group is the prefix before a dot ("item1"), name the property's name
	// in upper case, params the raw text between the name and the colon,
	// value the raw (escaped) value.
	group, name, params, value string
	// raw is the line as it came, for writing it back unchanged.
	raw string
}

// vcard is a contact's lines, BEGIN and END included.
type vcard struct {
	lines []vline
}

// parseVCard reads one vCard. Lines are unfolded (a line that starts with
// a space or a tab continues the one before, RFC 6350 3.2).
func parseVCard(data string) (*vcard, error) {
	text := strings.ReplaceAll(data, "\r\n", "\n")
	var unfolded []string
	for _, line := range strings.Split(text, "\n") {
		if (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) && len(unfolded) > 0 {
			unfolded[len(unfolded)-1] += line[1:]
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		unfolded = append(unfolded, line)
	}
	card := &vcard{}
	for _, line := range unfolded {
		parsed, ok := parseVLine(line)
		if !ok {
			return nil, errUnreadable
		}
		card.lines = append(card.lines, parsed)
	}
	if len(card.lines) < 2 || card.lines[0].name != "BEGIN" || card.lines[len(card.lines)-1].name != "END" {
		return nil, errUnreadable
	}
	return card, nil
}

// parseVLine splits a content line at its name, parameters and value. The
// colon that ends the parameters is the first one outside double quotes.
func parseVLine(line string) (vline, bool) {
	inQuotes := false
	colon := -1
	for index, r := range line {
		switch {
		case r == '"':
			inQuotes = !inQuotes
		case r == ':' && !inQuotes:
			colon = index
		}
		if colon >= 0 {
			break
		}
	}
	if colon <= 0 {
		return vline{}, false
	}
	head, value := line[:colon], line[colon+1:]
	name, params, _ := strings.Cut(head, ";")
	group := ""
	if dot := strings.Index(name, "."); dot >= 0 {
		group, name = name[:dot], name[dot+1:]
	}
	return vline{group: group, name: strings.ToUpper(name), params: params, value: value, raw: line}, true
}

// all is the lines of a property.
func (c *vcard) all(name string) []vline {
	var out []vline
	for _, line := range c.lines {
		if line.name == name {
			out = append(out, line)
		}
	}
	return out
}

// first is the first line of a property, and whether there is one.
func (c *vcard) first(name string) (vline, bool) {
	for _, line := range c.lines {
		if line.name == name {
			return line, true
		}
	}
	return vline{}, false
}

// text is a property's first value unescaped, "" when it has none.
func (c *vcard) text(name string) string {
	line, ok := c.first(name)
	if !ok {
		return ""
	}
	return unescapeV(line.value)
}

// remove takes out every line of a property, and the lines grouped with
// one (an Apple label, item1.X-ABLabel, beside item1.EMAIL), which would
// otherwise label nothing.
func (c *vcard) remove(name string) {
	groups := map[string]bool{}
	for _, line := range c.lines {
		if line.name == name && line.group != "" {
			groups[line.group] = true
		}
	}
	kept := c.lines[:0]
	for _, line := range c.lines {
		if line.name == name || (line.group != "" && groups[line.group]) {
			continue
		}
		kept = append(kept, line)
	}
	c.lines = kept
}

// add puts a new line before END.
func (c *vcard) add(name, params, value string) {
	line := vline{name: name, params: params, value: value}
	end := c.lines[len(c.lines)-1]
	c.lines = append(c.lines[:len(c.lines)-1], line, end)
}

// set replaces a property with one value, or removes it for "".
func (c *vcard) set(name, value string) {
	c.remove(name)
	if value != "" {
		c.add(name, "", escapeV(value))
	}
}

// encode writes the card. A line that came in is written as it came; a
// new one is folded at 75 octets, as RFC 6350 asks, never inside a UTF-8
// sequence.
func (c *vcard) encode() string {
	var b strings.Builder
	for _, line := range c.lines {
		if line.raw != "" {
			b.WriteString(fold(line.raw) + "\r\n")
			continue
		}
		head := line.name
		if line.group != "" {
			head = line.group + "." + head
		}
		if line.params != "" {
			head += ";" + line.params
		}
		b.WriteString(fold(head+":"+line.value) + "\r\n")
	}
	return b.String()
}

// fold breaks a line into pieces of at most 75 octets.
func fold(line string) string {
	if len(line) <= 75 {
		return line
	}
	var b strings.Builder
	width := 75
	for len(line) > width {
		cut := width
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		b.WriteString(line[:cut] + "\r\n ")
		line = line[cut:]
		// A continuation starts with the space, which counts.
		width = 74
	}
	b.WriteString(line)
	return b.String()
}

// unescapeV reads a text value: \n is a line break, and \, \; \\ stand for
// themselves.
func unescapeV(value string) string {
	var out strings.Builder
	escaped := false
	for _, r := range value {
		switch {
		case escaped:
			if r == 'n' || r == 'N' {
				out.WriteRune('\n')
			} else {
				out.WriteRune(r)
			}
			escaped = false
		case r == '\\':
			escaped = true
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// escapeV writes a text value.
func escapeV(value string) string {
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, ",", `\,`, ";", `\;`).Replace(value)
}

// components splits a structured value (N, ADR, ORG) at its unescaped
// semicolons, each part unescaped.
func components(value string) []string {
	var parts []string
	var current strings.Builder
	escaped := false
	for _, r := range value {
		switch {
		case escaped:
			current.WriteRune('\\')
			current.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case r == ';':
			parts = append(parts, unescapeV(current.String()))
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}
	return append(parts, unescapeV(current.String()))
}

// structured writes a structured value from its parts.
func structured(parts ...string) string {
	escaped := make([]string, len(parts))
	for index, part := range parts {
		escaped[index] = escapeV(part)
	}
	return strings.Join(escaped, ";")
}

// types is a line's TYPE values in lower case, in either version's form:
// TYPE=work,voice, TYPE=WORK;TYPE=VOICE, type="work,voice", or a bare
// WORK of vCard 2.1.
func types(params string) []string {
	var out []string
	for _, param := range strings.Split(params, ";") {
		key, value, has := strings.Cut(param, "=")
		if !has {
			if param != "" && !strings.EqualFold(param, "pref") {
				out = append(out, strings.ToLower(param))
			}
			continue
		}
		if !strings.EqualFold(key, "type") {
			continue
		}
		for _, one := range strings.Split(strings.Trim(value, `"`), ",") {
			if one = strings.ToLower(strings.TrimSpace(one)); one != "" && one != "pref" && one != "internet" && one != "voice" {
				out = append(out, one)
			}
		}
	}
	return out
}

// labelled is a value with its type, "work: ada@example.org".
func labelled(line vline, value string) string {
	if kinds := types(line.params); len(kinds) > 0 {
		return strings.Join(kinds, ",") + ": " + value
	}
	return value
}

// typeParam is the TYPE parameter for a kind the model named, or "" for
// none. Only plain words are written: a parameter is not a place for text
// the model made up.
func typeParam(kind string) (string, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		return "", nil
	}
	for _, r := range kind {
		if !(r >= 'a' && r <= 'z' || r == '-') {
			return "", errors.New("a type is one plain word, such as work, home or cell")
		}
	}
	return "TYPE=" + kind, nil
}
