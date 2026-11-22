package errorrelay

import (
	"context"
	"testing"

	"github.com/valkey-io/valkey-go"
)

// flushValkey empties the throwaway Valkey's database, so the budgets start
// from nothing.
func flushValkey(t *testing.T, address string) {
	t.Helper()
	option, err := valkey.ParseURL(address)
	if err != nil {
		t.Fatal(err)
	}
	option.DisableCache = true
	client, err := valkey.NewClient(option)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.Do(context.Background(), client.B().Flushdb().Build()).Error(); err != nil {
		t.Fatal(err)
	}
}
