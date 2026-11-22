package websearch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader/browserbase"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/sealedsecret"
)

// StoredKeys reads a provider's key from the account's web search
// connection (web_search_connections) and opens it.
//
// The key is the one the person entered when they connected Exa or Tavily
// in their connections; the API tier checked it against the provider and
// sealed it before storing it (internal/websearchconnect). It is read and
// opened at each search, and kept nowhere, so a key removed in settings is
// gone from the next search in every process.
type StoredKeys struct {
	Pool *pgxpool.Pool
	// Seal opens the key: sealedsecret under the web search key purpose,
	// from the deployment's secret.
	Seal sealedsecret.Seal
}

func (s StoredKeys) Key(ctx context.Context, userID string, provider Provider) (string, bool, error) {
	if !s.Seal.Ready() {
		return "", false, errors.New("websearch: the key seal is not set")
	}
	sealed, err := New(s.Pool).SealedKey(ctx, SealedKeyParams{UserID: userID, Provider: string(provider)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	// Bound to the owner's id in lower case, the one spelling the API
	// tier seals under, whatever case this request's token used.
	key, err := s.Seal.Open(strings.ToLower(userID), sealed)
	if err != nil {
		// Not this deployment's secret, or a damaged row: the person must
		// enter the key again, and nothing else will do.
		return "", false, fmt.Errorf("websearch: the stored %s key cannot be opened: %w", provider.label(), err)
	}
	return key, true, nil
}

// BrowserbaseProvider is the row name of an account's own Browserbase
// account in the same table (it is not a search provider: no tool here
// searches with it).
const BrowserbaseProvider = "browserbase"

// StoredBrowserbase is an account's own Browserbase account, for a
// deployment whose Browserbase key mode is user (browserbase.Accounts). The
// key is sealed as an Exa or Tavily key is and opened at each use.
type StoredBrowserbase struct {
	Pool *pgxpool.Pool
	Seal sealedsecret.Seal
}

func (s StoredBrowserbase) Account(ctx context.Context, userID string) (browserbase.Account, bool, error) {
	if !s.Seal.Ready() {
		return browserbase.Account{}, false, errors.New("websearch: the key seal is not set")
	}
	row, err := New(s.Pool).SealedBrowserbase(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return browserbase.Account{}, false, nil
	}
	if err != nil {
		return browserbase.Account{}, false, err
	}
	key, err := s.Seal.Open(strings.ToLower(userID), row.ApiKey)
	if err != nil {
		return browserbase.Account{}, false, fmt.Errorf("websearch: the stored Browserbase key cannot be opened: %w", err)
	}
	project := ""
	if row.ProjectID != nil {
		project = *row.ProjectID
	}
	return browserbase.Account{APIKey: key, ProjectID: project, Own: true}, true, nil
}
