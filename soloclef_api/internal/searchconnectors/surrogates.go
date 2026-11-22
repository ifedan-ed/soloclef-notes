package searchconnectors

// A JSON text can name a lone surrogate (`"\ud800"`) and a Go string of
// valid UTF-8 cannot hold one. The values this package reads out of a
// stored config can hold one (column.go), and such a value is refused in two
// places: it cannot be stored (cannotBeStored) and it cannot be answered
// (errUnrenderable).
//
// So a lone surrogate is kept in a Go string as the three bytes it would
// have if UTF-8 encoded surrogates: ED A0 80 for U+D800 through ED BF BF for
// U+DFFF. That is deliberately *not* valid UTF-8 -- in valid UTF-8 the byte
// ED is never followed by A0 or above -- so no decoded text can be mistaken
// for one, and the functions below are the only ones that need to know.

// surrogateBytes is those three bytes.
func surrogateBytes(surrogate rune) string {
	return string([]byte{
		0xed,
		0x80 | byte(surrogate>>6)&0x3f,
		0x80 | byte(surrogate)&0x3f,
	})
}

// hasLoneSurrogate reports whether text holds one.
func hasLoneSurrogate(text string) bool {
	for index := 0; index+1 < len(text); index++ {
		if text[index] == 0xed && text[index+1] >= 0xa0 {
			return true
		}
	}
	return false
}
