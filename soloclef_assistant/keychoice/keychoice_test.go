package keychoice

import "testing"

// Every combination of the server's key, the account's own key and its
// choice, and what is used. The account's key is never used on the
// server's choice, nor the server's on the account's.
func TestDecideCoversEveryCombination(t *testing.T) {
	own, server, unknown := Own, Server, Uses("both")
	for _, c := range []struct {
		name      string
		serverKey bool
		stored    *Uses
		want      Uses
		ok        bool
	}{
		{"no key anywhere", false, nil, "", false},
		{"only the server's", true, nil, Server, true},
		{"own key chosen, server has one", true, &own, Own, true},
		{"own key chosen, server has none", false, &own, Own, true},
		{"server chosen, server has one", true, &server, Server, true},
		{"server chosen, server has none: not the account's own", false, &server, "", false},
		{"a value that is neither", true, &unknown, "", false},
	} {
		uses, ok := Decide(c.serverKey, c.stored)
		if uses != c.want || ok != c.ok {
			t.Errorf("%s: Decide = %q, %v; want %q, %v", c.name, uses, ok, c.want, c.ok)
		}
	}
}

func TestParseTakesOnlyTheExactValues(t *testing.T) {
	for _, value := range []string{"server", "own"} {
		if _, err := Parse(value); err != nil {
			t.Errorf("%q refused: %v", value, err)
		}
	}
	for _, value := range []string{"", "Server", " own", "user", "off"} {
		if _, err := Parse(value); err == nil {
			t.Errorf("%q taken", value)
		}
	}
}
