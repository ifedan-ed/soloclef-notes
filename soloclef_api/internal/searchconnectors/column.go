package searchconnectors

import (
	"bytes"
	"errors"
	"math"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// This file reads a `json` column into a value, and writes a value of any
// JSON type into an answer.
//
// `search_source_connectors.config` is `jsonb`, but readColumn reads any JSON
// text, so it settles the things a text can hold that a reader could get
// wrong: a key written twice, `1.50`, an integer of any length, nesting past
// any sane depth -- and an escape that names half of a surrogate pair. The
// limits and refusals below are the API's rules; each is pinned by
// testdata/connections_seed.sql, testdata/value_tables.json and the tests
// over them.

// errIntegerTooLong is a stored integer of more than maxIntegerDigits
// digits. It fails the *statement* that read the row, whatever the route
// would have done with it.
var errIntegerTooLong = errors.New("searchconnectors: an integer in a json column is longer than the API reads")

// errUnrenderable is a text value holding a lone surrogate, which no answer
// can carry. It is raised after the route's own work is done, as the answer
// is written, so it is not the route's 500 but the one with no CORS headers.
var errUnrenderable = errors.New("searchconnectors: a value holding a lone surrogate cannot be rendered")

// maxIntegerDigits is the longest stored integer read.
const maxIntegerDigits = 4300

// errTooDeepToLoad is a stored value nested deeper than maxLoadedDepth. Like
// the integer above it fails the statement that read the row.
var errTooDeepToLoad = errors.New("searchconnectors: a json column is nested deeper than the API reads")

// maxLoadedDepth is how many containers, one inside the next, are read
// before a row is refused -- the outermost counted.
//
// Nothing in the app writes a value this deep: the writes refuse far
// shallower values sooner (trust_route.go). So only a row written by direct
// SQL can be near the line. The rows that pin it (testdata/connections_seed.sql, 820 and 821)
// sit either side of it with room to spare.
const maxLoadedDepth = 9992

// readColumn reads a column's text into nil, bool, string,
// wirejson.RawInt, float64, []any or *wirejson.Object.
//
// wirejson.Decode is that already, for everything but three things a
// `json` column can hold, and each of them is a different status somewhere:
//
//   - An integer of more than maxIntegerDigits digits fails the read.
//   - `-0` is the integer zero, and is written back as `0`.
//   - An escape naming a lone surrogate (`"\ud800"`) is a string holding that
//     surrogate. encoding/json quietly reads it as U+FFFD, which would answer
//     a 200 with a replacement character in it where the row cannot be
//     answered at all. Here the surrogate survives the decoding
//     (carryLoneSurrogates) and is held in the string as the three bytes it
//     would be if UTF-8 encoded surrogates -- which is not valid UTF-8, so
//     nothing else in a decoded value can be mistaken for one, and every
//     place that treats such a string differently can ask (surrogates.go).
func readColumn(raw []byte) (any, error) {
	text, carried := carryLoneSurrogates(raw)
	value, err := wirejson.Decode(text)
	if err != nil {
		return nil, err
	}
	return asLoaded(value, carried, 1)
}

// asLoaded applies the rules above to a decoded value. `level` is how
// many containers deep a container met here would be.
func asLoaded(value any, carried bool, level int) (any, error) {
	switch value.(type) {
	case []any, *wirejson.Object:
		if level > maxLoadedDepth {
			return nil, errTooDeepToLoad
		}
	}
	switch held := value.(type) {
	case wirejson.RawInt:
		digits := strings.TrimPrefix(string(held), "-")
		if len(digits) > maxIntegerDigits {
			return nil, errIntegerTooLong
		}
		if held == "-0" {
			return wirejson.RawInt("0"), nil
		}
		return held, nil
	case string:
		if carried {
			return uncarry(held), nil
		}
		return held, nil
	case []any:
		for index, item := range held {
			read, err := asLoaded(item, carried, level+1)
			if err != nil {
				return nil, err
			}
			held[index] = read
		}
		return held, nil
	case *wirejson.Object:
		// Rebuilt rather than edited, because a key can carry a surrogate
		// too. The carrying is one-to-one, so two keys that differed before
		// it differ after it and none is lost.
		read := wirejson.NewObject()
		for _, key := range held.Keys() {
			item, _ := held.Get(key)
			converted, err := asLoaded(item, carried, level+1)
			if err != nil {
				return nil, err
			}
			if carried {
				key = uncarry(key)
			}
			read.Set(key, converted)
		}
		return read, nil
	}
	return value, nil
}

// The carrying. A lone surrogate cannot pass through a JSON decoder, so each
// one is rewritten, in the column's text, as an escape character followed by
// a character that names it; the escape character itself, wherever the text
// already had one, is doubled. After decoding, uncarry turns each pair back:
// a doubled escape into one, and an escape with a name into the surrogate's
// three bytes. Every text has exactly one carried form and every carried form
// one text, so there is no stored value this cannot hold.
const (
	// carryEscape is U+10FFFF, the last code point: a noncharacter, valid in
	// UTF-8 and in JSON, and chosen only for being unlikely -- the scheme
	// does not depend on its being absent.
	carryEscape = '\U0010ffff'
	// carryNames is where the 2,048 surrogates are named: U+E000..U+E7FF.
	carryNames = 0xe000
)

// carryLoneSurrogates rewrites every `\uXXXX` escape that names a lone
// surrogate, and says whether the text went through the rewriting at all.
//
// A surrogate is paired exactly when a high one is followed at once by the
// escape of a low one: a high surrogate, the same high surrogate again and
// then a low one is a lone high surrogate followed by a pair.
func carryLoneSurrogates(raw []byte) ([]byte, bool) {
	if !bytes.Contains(raw, []byte(`\ud`)) && !bytes.Contains(raw, []byte(`\uD`)) {
		// The common case, and the cheap one: no escape names a surrogate of
		// either kind, so there is nothing to carry and nothing to double.
		return raw, false
	}
	escape := string(carryEscape)
	out := make([]byte, 0, len(raw)+16)
	inString := false
	for index := 0; index < len(raw); {
		character := raw[index]
		if !inString {
			inString = character == '"'
			out = append(out, character)
			index++
			continue
		}
		switch {
		case character == '"':
			inString = false
			out = append(out, character)
			index++
		case character != '\\':
			if bytes.HasPrefix(raw[index:], []byte(escape)) {
				// The escape character written as itself: doubled.
				out = append(out, escape+escape...)
				index += len(escape)
				continue
			}
			out = append(out, character)
			index++
		default:
			unit, isUnit := escapedUnit(raw[index:])
			if !isUnit {
				// `\"`, `\\`, `\n` and the rest: two bytes, copied.
				out = append(out, raw[index:min(index+2, len(raw))]...)
				index += 2
				continue
			}
			switch {
			case unit >= 0xd800 && unit <= 0xdbff:
				if low, isLow := escapedUnit(raw[min(index+6, len(raw)):]); isLow &&
					low >= 0xdc00 && low <= 0xdfff {
					if 0x10000+(unit-0xd800)<<10+(low-0xdc00) == carryEscape {
						// The escape character written as a pair: doubled.
						out = append(out, escape+escape...)
					} else {
						out = append(out, raw[index:index+12]...)
					}
					index += 12
					continue
				}
				out = append(out, escape+string(carryNames+(unit-0xd800))...)
				index += 6
			case unit >= 0xdc00 && unit <= 0xdfff:
				out = append(out, escape+string(carryNames+(unit-0xd800))...)
				index += 6
			default:
				out = append(out, raw[index:index+6]...)
				index += 6
			}
		}
	}
	return out, true
}

// escapedUnit reads a `\uXXXX` escape at the start of text.
func escapedUnit(text []byte) (rune, bool) {
	if len(text) < 6 || text[0] != '\\' || text[1] != 'u' {
		return 0, false
	}
	var unit rune
	for _, digit := range text[2:6] {
		if !isHexDigit(digit) {
			return 0, false
		}
		unit = unit<<4 | rune(hexValue(digit))
	}
	return unit, true
}

// uncarry is the other half: a decoded string back to the text it holds.
func uncarry(text string) string {
	if !strings.ContainsRune(text, carryEscape) {
		return text
	}
	var out strings.Builder
	escaped := false
	for _, character := range text {
		switch {
		case escaped && character == carryEscape:
			out.WriteRune(carryEscape)
			escaped = false
		case escaped:
			out.WriteString(surrogateBytes(0xd800 + (character - carryNames)))
			escaped = false
		case character == carryEscape:
			escaped = true
		default:
			out.WriteRune(character)
		}
	}
	return out.String()
}

// errTooDeep is a value nested deeper than maxSerialisedDepth, counted from
// the values of the outermost mapping and counting a scalar as a level like
// any other. A `json` column holds deeper values than that without
// complaint. It is refused in the same place and so in the same way as a
// lone surrogate: as the answer is written.
var errTooDeep = errors.New("searchconnectors: a value is nested deeper than an answer carries")

// maxSerialisedDepth is the deepest value an answer carries.
const maxSerialisedDepth = 255

// asAnswered turns a stored value into what an answer carries, ready for
// wirejson.Marshal. `level` is how deep the value is: 1 for a value of the
// outermost mapping.
//
// Four things differ from wirejson.Marshal of the stored value as it is:
//
//   - a float is written in the answered form (`1e16`, `0.00001`), as
//     wirejson.DecimalFloat does;
//   - a float that is not finite -- what `1e400` decodes to -- is written as
//     `null`;
//   - a string holding a lone surrogate is refused, whether it is a value or
//     the key of an object (errUnrenderable);
//   - a value more than maxSerialisedDepth levels down is refused (errTooDeep).
func asAnswered(value any, level int) (any, error) {
	if level > maxSerialisedDepth {
		return nil, errTooDeep
	}
	switch held := value.(type) {
	case float64:
		if math.IsInf(held, 0) || math.IsNaN(held) {
			return nil, nil
		}
		return wirejson.DecimalFloat(held), nil
	case string:
		if hasLoneSurrogate(held) {
			return nil, errUnrenderable
		}
		return held, nil
	case []any:
		written := make([]any, 0, len(held))
		for _, item := range held {
			rendered, err := asAnswered(item, level+1)
			if err != nil {
				return nil, err
			}
			written = append(written, rendered)
		}
		return written, nil
	case *wirejson.Object:
		written := wirejson.NewObject()
		for _, key := range held.Keys() {
			if hasLoneSurrogate(key) {
				return nil, errUnrenderable
			}
			item, _ := held.Get(key)
			rendered, err := asAnswered(item, level+1)
			if err != nil {
				return nil, err
			}
			written.Set(key, rendered)
		}
		return written, nil
	}
	return value, nil
}

// writeMapping is a mapping field of an answer: the JSON text of the object.
//
// The outermost keys are written as they are: the only mappings written here
// are a connection's public config, whose outermost keys are names from
// public_config.go, and an MCP server's three fields, so no outermost key
// can hold a surrogate.
func writeMapping(mapping *wirejson.Object) ([]byte, error) {
	out := []byte{'{'}
	for index, key := range mapping.Keys() {
		if index > 0 {
			out = append(out, ',')
		}
		name, err := wirejson.Marshal(key)
		if err != nil {
			return nil, err
		}
		item, _ := mapping.Get(key)
		written, err := asAnswered(item, 1)
		if err != nil {
			return nil, err
		}
		value, err := wirejson.Marshal(written)
		if err != nil {
			return nil, err
		}
		out = append(out, name...)
		out = append(out, ':')
		out = append(out, value...)
	}
	return append(out, '}'), nil
}

// fields is a JSON object written one field at a time, in order, with each
// value either rendered here or handed in as text. A response model is a
// fixed list of ASCII field names, so nothing about the names needs escaping.
type fields struct {
	text []byte
}

func (f *fields) raw(name string, value []byte) {
	if len(f.text) == 0 {
		f.text = append(f.text, '{')
	} else {
		f.text = append(f.text, ',')
	}
	f.text = append(f.text, '"')
	f.text = append(f.text, name...)
	f.text = append(f.text, '"', ':')
	f.text = append(f.text, value...)
}

func (f *fields) set(name string, value any) error {
	rendered, err := wirejson.Marshal(value)
	if err != nil {
		return err
	}
	f.raw(name, rendered)
	return nil
}

func (f *fields) close() []byte {
	if len(f.text) == 0 {
		return []byte("{}")
	}
	return append(f.text, '}')
}

// joinList is a JSON array of already rendered items.
func joinList(items [][]byte) []byte {
	return append(append([]byte{'['}, bytes.Join(items, []byte{','})...), ']')
}

func isHexDigit(character byte) bool {
	return (character >= '0' && character <= '9') ||
		(character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')
}

func hexValue(character byte) byte {
	switch {
	case character >= 'a':
		return character - 'a' + 10
	case character >= 'A':
		return character - 'A' + 10
	}
	return character - '0'
}
