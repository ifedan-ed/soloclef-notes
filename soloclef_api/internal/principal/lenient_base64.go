package principal

import (
	"encoding/base64"
	"errors"
	"strings"
)

// alphabet is base64url's.
const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

// errUnreadableSegment is every way a segment is refused.
var errUnreadableSegment = errors.New("the segment is not readable base64")

// decodeLenientBase64URL decodes a JWT segment leniently, as many JWT
// libraries do. That is not what a strict decoder does, and it is not a
// detail: it decides whether a token is read as naming an issuer (refused
// outright) or as a session token (tried, then refused or let in), so a
// token padded out with junk cannot slip past the issuer check.
//
// The input is padded to a multiple of four and read with three behaviours
// a strict decoder does not have:
//
//   - characters outside the alphabet are discarded, so junk inside a segment
//     is read straight through;
//   - a padding run ends the input, so anything after it is ignored;
//   - the padding has to finish the group it ends, and the padding count comes
//     from the *unstripped* length — which is why a segment with one trailing
//     space is refused and one with three is read.
//
// The cases are in lenient_base64_test.go.
func decodeLenientBase64URL(segment string) ([]byte, error) {
	padded := []rune(segment + strings.Repeat("=", (4-len(segment)%4)%4))

	var data []rune
	pending := 0
	for index := 0; index < len(padded); index++ {
		character := padded[index]
		if character == '=' {
			if pending == 0 {
				break
			}
			if pending == 1 {
				return nil, errUnreadableSegment
			}
			needed := 4 - pending
			if index+needed > len(padded) {
				return nil, errUnreadableSegment
			}
			for cursor := index; cursor < index+needed; cursor++ {
				if padded[cursor] != '=' {
					return nil, errUnreadableSegment
				}
			}
			pending = 0
			break
		}
		if strings.ContainsRune(alphabet, character) {
			data = append(data, character)
			if pending++; pending == 4 {
				pending = 0
			}
		}
	}
	if pending != 0 {
		return nil, errUnreadableSegment
	}

	decoded, err := base64.RawURLEncoding.DecodeString(string(data))
	if err != nil {
		return nil, errUnreadableSegment
	}
	return decoded, nil
}
