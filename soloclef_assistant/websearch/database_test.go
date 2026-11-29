package websearch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader/browserbase"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/sealedsecret"
)

// databaseVariable names a throwaway Postgres brought to the schema by
// soloclef_schema's `migrate up`. The test empties the accounts table, so
// it must never name a database anybody uses.
const databaseVariable = "SOLOCLEF_API_TEST_WEBSEARCH_DATABASE"

const (
	ada = "aaaaaaaa-0000-4000-8000-000000000001"
	ben = "bbbbbbbb-0000-4000-8000-000000000002"
	cal = "cccccccc-0000-4000-8000-000000000003"
	dee = "dddddddd-0000-4000-8000-000000000004"
)

// keysDatabase is the throwaway database with four accounts and the seal,
// or a skip.
func keysDatabase(t *testing.T) (*pgxpool.Pool, sealedsecret.Seal) {
	t.Helper()
	address := os.Getenv(databaseVariable)
	if address == "" {
		t.Skipf("%s is not set; this test needs a throwaway Postgres", databaseVariable)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	seal, err := sealedsecret.New("fake-deployment-secret", sealedsecret.WebSearchKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE "user" CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO "user" (id, email) VALUES
		($1, 'ada@example.org'), ($2, 'ben@example.org'), ($3, 'cal@example.org'), ($4, 'dee@example.org')`, ada, ben, cal, dee); err != nil {
		t.Fatal(err)
	}
	return pool, seal
}

// own stores userID's own key for provider with its choice, sealed as the
// API seals it.
func own(t *testing.T, pool *pgxpool.Pool, seal sealedsecret.Seal, userID, provider, key, uses string, project *string) {
	t.Helper()
	sealed, err := seal.Seal(userID, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO web_search_connections (user_id, provider, api_key, key_mask, project_id, uses)
		VALUES ($1, $2, $3, '••••', $4, $5)`, userID, provider, sealed, project, uses); err != nil {
		t.Fatal(err)
	}
}

// Every combination, over the real table: the account's choice decides,
// an account without a key of its own uses the server's when there is one,
// and nothing ever moves from one key to the other.
//
//	Ada: own Exa key, chose it.        Ben: own Exa key, chose the server's.
//	Cal: no key of her own.            Dee: own Exa key that cannot be opened.
func TestChosenKeysOverARealDatabase(t *testing.T) {
	pool, seal := keysDatabase(t)
	ctx := context.Background()
	own(t, pool, seal, ada, "exa", "ada-exa", "own", nil)
	own(t, pool, seal, ben, "exa", "ben-exa", "server", nil)
	// Sealed for Ada and copied onto Dee's row: it does not open for Dee.
	sealed, _ := seal.Seal(ada, "ada-exa")
	if _, err := pool.Exec(ctx, `INSERT INTO web_search_connections (user_id, provider, api_key, key_mask, uses)
		VALUES ($1, 'exa', $2, '••••', 'own')`, dee, sealed); err != nil {
		t.Fatal(err)
	}

	withServer := ChosenKeys{Server: map[Provider]string{Exa: "server-exa"}, Pool: pool, Seal: seal}
	without := ChosenKeys{Server: map[Provider]string{}, Pool: pool, Seal: seal}
	for _, keys := range []ChosenKeys{withServer, without} {
		if err := keys.Check(); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name   string
		keys   ChosenKeys
		user   string
		want   Key
		found  bool
		failed bool
	}{
		{"own chosen, server has one", withServer, ada, Key{Value: "ada-exa", Own: true}, true, false},
		{"own chosen, server has none", without, ada, Key{Value: "ada-exa", Own: true}, true, false},
		{"server chosen, server has one", withServer, ben, Key{Value: "server-exa"}, true, false},
		{"server chosen, server has none: not her own instead", without, ben, Key{}, false, false},
		{"no own key, server has one", withServer, cal, Key{Value: "server-exa"}, true, false},
		{"no own key, server has none", without, cal, Key{}, false, false},
		{"own key cannot be opened: an error, not the server's", withServer, dee, Key{}, false, true},
	} {
		key, found, err := c.keys.Key(ctx, c.user, Exa)
		if key != c.want || found != c.found || (err != nil) != c.failed {
			t.Errorf("%s: %+v, %v, %v", c.name, key, found, err)
		}
		if err != nil && strings.Contains(err.Error(), "ada-exa") {
			t.Errorf("%s: the key is in the error", c.name)
		}
	}
	// Another provider is its own choice: Ada has no Tavily key.
	if key, found, err := withServer.Key(ctx, ada, Tavily); err != nil || found || key != (Key{}) {
		t.Errorf("Ada's Tavily = %+v, %v, %v", key, found, err)
	}
	if connected, err := (Search{Keys: withServer}).Connected(ctx, ben, Exa); err != nil || !connected {
		t.Errorf("Ben on the server's key: connected = %v, %v", connected, err)
	}
}

// The case the rule exists for: a person's own key is refused by the
// provider. The search fails with a sentence about their key, and exactly
// one request was made, with their key: the server's key, which the
// deployment has, is never tried.
func TestARefusedOwnKeyFailsAndIsNotRetriedOnTheServers(t *testing.T) {
	pool, seal := keysDatabase(t)
	own(t, pool, seal, ada, "exa", "ada-exa-refused", "own", nil)
	var mu sync.Mutex
	var sent []string
	exa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		sent = append(sent, r.Header.Get("x-api-key"))
		mu.Unlock()
		if r.Header.Get("x-api-key") != "server-exa" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"results":[{"url":"https://a.example/x","title":"A"}]}`))
	}))
	defer exa.Close()
	keys := ChosenKeys{Server: map[Provider]string{Exa: "server-exa"}, Pool: pool, Seal: seal}
	s := Search{Keys: keys, HTTP: exa.Client(), endpoints: map[Provider]string{Exa: exa.URL}}

	_, err := s.Find(context.Background(), ada, Exa, "tides", 3)
	if !errors.Is(err, ErrKeyRejected) || !strings.Contains(err.Error(), "the user's own key") {
		t.Fatalf("err = %v", err)
	}
	if len(sent) != 1 || sent[0] != "ada-exa-refused" {
		t.Errorf("keys sent: %q; want Ada's alone, once", sent)
	}
}

// Browserbase follows the same rule, with the project: the server's
// account, the person's own (marked Own, so a refusal names their key), or
// none, and a choice of the server's account the deployment no longer has
// is none.
func TestChosenBrowserbaseOverARealDatabase(t *testing.T) {
	pool, seal := keysDatabase(t)
	ctx := context.Background()
	project := "ada-project"
	own(t, pool, seal, ada, "browserbase", "ada-bb", "own", &project)
	other := "ben-project"
	own(t, pool, seal, ben, "browserbase", "ben-bb", "server", &other)
	server := browserbase.Account{APIKey: "server-bb", ProjectID: "server-project"}
	withServer := ChosenBrowserbase{Server: server, Pool: pool, Seal: seal}
	without := ChosenBrowserbase{Pool: pool, Seal: seal}
	for _, accounts := range []ChosenBrowserbase{withServer, without} {
		if err := accounts.Check(); err != nil {
			t.Fatal(err)
		}
	}
	adaOwn := browserbase.Account{APIKey: "ada-bb", ProjectID: "ada-project", Own: true}
	for _, c := range []struct {
		name     string
		accounts ChosenBrowserbase
		user     string
		want     browserbase.Account
		found    bool
	}{
		{"own chosen, server has one", withServer, ada, adaOwn, true},
		{"own chosen, server has none", without, ada, adaOwn, true},
		{"server chosen, server has one", withServer, ben, server, true},
		{"server chosen, server has none", without, ben, browserbase.Account{}, false},
		{"no own account, server has one", withServer, cal, server, true},
		{"no own account, server has none", without, cal, browserbase.Account{}, false},
	} {
		account, found, err := c.accounts.Account(ctx, c.user)
		if err != nil || account != c.want || found != c.found {
			t.Errorf("%s: %+v, %v, %v", c.name, account, found, err)
		}
	}
	if err := (ChosenBrowserbase{Server: browserbase.Account{APIKey: "k"}, Pool: pool, Seal: seal}).Check(); err == nil {
		t.Error("a server account without its project was accepted")
	}
}
