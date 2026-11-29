package websearch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/keychoice"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader/browserbase"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/sealedsecret"
)

// ChosenKeys is Keys for a deployment: the key each account chose for a
// provider (keychoice.Decide), the server's own or the account's.
//
// The account's key is the one the person entered in their Connectors
// settings; the API tier checked it against the provider and sealed it
// before storing it with their choice (internal/websearchconnect). Both are
// read and the key opened at each call, and kept nowhere, so a key removed
// or a choice changed in settings applies from the next call in every
// process.
type ChosenKeys struct {
	// Server is the deployment's own key for each provider that has one
	// (the contents of its secret file); a provider absent from it has
	// none.
	Server map[Provider]string
	Pool   *pgxpool.Pool
	// Seal opens the account's key: sealedsecret under the web search key
	// purpose, from the deployment's secret.
	Seal sealedsecret.Seal
}

// Check reports a server key for a provider that is not one, a server key
// that is blank or holds whitespace (a secret file pasted wrong), or a
// missing pool or seal. Called at start-up.
func (c ChosenKeys) Check() error {
	for provider, key := range c.Server {
		if _, known := ProviderNamed(string(provider)); !known {
			return fmt.Errorf("websearch: a server key for %q, which is not a provider", provider)
		}
		if strings.TrimSpace(key) == "" || strings.ContainsAny(key, " \t\r\n") {
			return fmt.Errorf("websearch: the server's %s key is blank or holds whitespace", provider.label())
		}
	}
	if c.Pool == nil || !c.Seal.Ready() {
		return errors.New("websearch: the pool and the key seal are both required")
	}
	return nil
}

func (c ChosenKeys) Key(ctx context.Context, userID string, provider Provider) (Key, bool, error) {
	server, hasServer := c.Server[provider]
	row, err := New(c.Pool).OwnKey(ctx, OwnKeyParams{UserID: userID, Provider: string(provider)})
	var stored *keychoice.Uses
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return Key{}, false, err
	default:
		uses, err := keychoice.Parse(row.Uses)
		if err != nil {
			return Key{}, false, err
		}
		stored = &uses
	}
	uses, ok := keychoice.Decide(hasServer, stored)
	switch {
	case !ok:
		return Key{}, false, nil
	case uses == keychoice.Server:
		return Key{Value: server}, true, nil
	}
	// Bound to the owner's id in lower case, the one spelling the API
	// tier seals under, whatever case this request's token used.
	key, err := c.Seal.Open(strings.ToLower(userID), row.ApiKey)
	if err != nil {
		// Not this deployment's secret, or a damaged row: the person must
		// enter the key again. The server's key is not used instead: they
		// chose their own.
		return Key{}, false, fmt.Errorf("websearch: the user's own %s key cannot be opened: %w", provider.label(), err)
	}
	return Key{Value: key, Own: true}, true, nil
}

// BrowserbaseProvider is the row name of an account's own Browserbase
// account in the same table (it is not a search provider: no tool here
// searches with it).
const BrowserbaseProvider = "browserbase"

// ChosenBrowserbase is browserbase.Accounts for a deployment: the account
// each person chose, the server's own or theirs, by the same rule and
// with the same sealing as an Exa or Tavily key.
type ChosenBrowserbase struct {
	// Server is the deployment's own account; the zero Account when it has
	// none.
	Server browserbase.Account
	Pool   *pgxpool.Pool
	Seal   sealedsecret.Seal
}

// Check reports a server account given in part, or a missing pool or
// seal. Called at start-up, so a bad server key is found then and not at
// the first page.
func (c ChosenBrowserbase) Check() error {
	if c.Server != (browserbase.Account{}) {
		if c.Server.Own {
			return errors.New("websearch: the server's Browserbase account is marked as a person's own")
		}
		if err := browserbase.CheckAccount(c.Server); err != nil {
			return err
		}
	}
	if c.Pool == nil || !c.Seal.Ready() {
		return errors.New("websearch: the pool and the key seal are both required")
	}
	return nil
}

func (c ChosenBrowserbase) Account(ctx context.Context, userID string) (browserbase.Account, bool, error) {
	hasServer := c.Server != (browserbase.Account{})
	row, err := New(c.Pool).OwnBrowserbase(ctx, userID)
	var stored *keychoice.Uses
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return browserbase.Account{}, false, err
	default:
		uses, err := keychoice.Parse(row.Uses)
		if err != nil {
			return browserbase.Account{}, false, err
		}
		stored = &uses
	}
	uses, ok := keychoice.Decide(hasServer, stored)
	switch {
	case !ok:
		return browserbase.Account{}, false, nil
	case uses == keychoice.Server:
		return c.Server, true, nil
	}
	key, err := c.Seal.Open(strings.ToLower(userID), row.ApiKey)
	if err != nil {
		return browserbase.Account{}, false, fmt.Errorf("websearch: the user's own Browserbase key cannot be opened: %w", err)
	}
	project := ""
	if row.ProjectID != nil {
		project = *row.ProjectID
	}
	return browserbase.Account{APIKey: key, ProjectID: project, Own: true}, true, nil
}
