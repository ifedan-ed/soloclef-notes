package websearch

import (
	"context"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/keymode"
)

// accountKeys is the accounts' own keys: Ada has an Exa key and a Tavily key.
type accountKeys map[string]string

func (a accountKeys) Key(_ context.Context, userID string, provider Provider) (string, bool, error) {
	key, ok := a[userID+"/"+string(provider)]
	return key, ok, nil
}

func TestTheModeDecidesWhoseKeyAndNeverFallsBack(t *testing.T) {
	stored := accountKeys{"ada/exa": "ada-exa", "ada/tavily": "ada-tavily"}
	keys := ModeKeys{Settings: map[Provider]ProviderSetting{
		Exa:    {Mode: keymode.Server, ServerKey: "server-exa"},
		Tavily: {Mode: keymode.User},
	}, Stored: stored}
	if err := keys.Check(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// Server mode: the server's key for everyone; Ada's own is never read.
	for _, user := range []string{"ada", "ben"} {
		if key, found, err := keys.Key(ctx, user, Exa); err != nil || !found || key != "server-exa" {
			t.Errorf("%s's Exa = %q, %v, %v", user, key, found, err)
		}
	}
	// User mode: the account's own, and none for an account without one.
	if key, found, _ := keys.Key(ctx, "ada", Tavily); !found || key != "ada-tavily" {
		t.Errorf("Ada's Tavily = %q, %v", key, found)
	}
	if _, found, _ := keys.Key(ctx, "ben", Tavily); found {
		t.Error("Ben, with no Tavily key, was given one")
	}
}

func TestModeKeysRefusesAHalfSetting(t *testing.T) {
	for name, settings := range map[string]map[Provider]ProviderSetting{
		"a provider without a mode": {Exa: {Mode: keymode.User}},
		"server mode without a key": {Exa: {Mode: keymode.Server}, Tavily: {Mode: keymode.User}},
		"a key nobody would use":    {Exa: {Mode: keymode.User, ServerKey: "k"}, Tavily: {Mode: keymode.User}},
		"off, which search has not": {Exa: {Mode: keymode.Off}, Tavily: {Mode: keymode.User}},
		"a key with a line break":   {Exa: {Mode: keymode.Server, ServerKey: "k\n"}, Tavily: {Mode: keymode.User}},
	} {
		if err := (ModeKeys{Settings: settings, Stored: accountKeys{}}).Check(); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
}
