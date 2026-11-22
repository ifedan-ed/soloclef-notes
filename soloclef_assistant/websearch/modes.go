package websearch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/keymode"
)

// Providers is every provider, in the order screens list them.
var Providers = []Provider{Exa, Tavily}

// ProviderSetting is one provider's deployment setting: whose key it uses,
// and in server mode the key itself (the contents of its secret file).
type ProviderSetting struct {
	Mode keymode.Mode
	// ServerKey is set exactly when Mode is keymode.Server.
	ServerKey string
}

// ModeKeys is Keys as the deployment decides it, provider by provider: a
// server-mode provider answers the server's key for every account and
// never reads an account's; a user-mode one reads the account's own
// (Stored) and nothing else. There is no path from one to the other.
type ModeKeys struct {
	Settings map[Provider]ProviderSetting
	// Stored is the accounts' own keys (StoredKeys in a deployment).
	Stored Keys
}

// Check reports a provider with no setting, a server mode with no key, or
// a key given to a user mode (which would be a key nobody uses). Called at
// start-up.
func (m ModeKeys) Check() error {
	for _, provider := range Providers {
		setting, ok := m.Settings[provider]
		switch {
		case !ok:
			return fmt.Errorf("websearch: no key mode for %s", provider.label())
		case setting.Mode == keymode.Server && strings.TrimSpace(setting.ServerKey) == "":
			return fmt.Errorf("websearch: %s is in server mode without a key", provider.label())
		case setting.Mode == keymode.Server && strings.ContainsAny(setting.ServerKey, " \t\r\n"):
			return fmt.Errorf("websearch: %s's server key holds whitespace", provider.label())
		case setting.Mode == keymode.User && setting.ServerKey != "":
			return fmt.Errorf("websearch: %s is in user mode but was given a server key", provider.label())
		case setting.Mode != keymode.Server && setting.Mode != keymode.User:
			return fmt.Errorf("websearch: %s's key mode must be server or user", provider.label())
		}
	}
	if m.Stored == nil {
		return errors.New("websearch: the accounts' stored keys are not set")
	}
	return nil
}

// Mode is a provider's mode (User for one not set up, which Check refuses
// at start-up).
func (m ModeKeys) Mode(provider Provider) keymode.Mode {
	if setting, ok := m.Settings[provider]; ok {
		return setting.Mode
	}
	return keymode.User
}

func (m ModeKeys) Key(ctx context.Context, userID string, provider Provider) (string, bool, error) {
	setting, ok := m.Settings[provider]
	if !ok {
		return "", false, fmt.Errorf("websearch: no key mode for %s", provider.label())
	}
	if setting.Mode == keymode.Server {
		return setting.ServerKey, true, nil
	}
	return m.Stored.Key(ctx, userID, provider)
}

// ProviderNamed is the provider a name is, or false.
func ProviderNamed(name string) (Provider, bool) {
	for _, provider := range Providers {
		if string(provider) == name {
			return provider, true
		}
	}
	return "", false
}
