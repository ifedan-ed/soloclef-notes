package keymode

import "testing"

func TestParseTakesOnlyTheExactValues(t *testing.T) {
	for _, value := range []string{"server", "user", " user "} {
		if _, err := Parse("X", value, false); err != nil {
			t.Errorf("%q refused: %v", value, err)
		}
	}
	for _, value := range []string{"", "Server", "own", "off", "true"} {
		if _, err := Parse("X", value, false); err == nil {
			t.Errorf("%q taken without off allowed", value)
		}
	}
	if mode, err := Parse("X", "off", true); err != nil || mode != Off {
		t.Errorf("off with off allowed: %q, %v", mode, err)
	}
}
