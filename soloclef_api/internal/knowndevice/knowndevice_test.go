package knowndevice

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func keys(t *testing.T, secret string) Keys {
	t.Helper()
	k, err := NewKeys(secret)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestNoKeyWithoutASecret(t *testing.T) {
	if _, err := NewKeys(""); err == nil {
		t.Fatal("keys from an empty secret")
	}
}

// A token proves the account it was made for, keeps its device id as more
// accounts are added, and proves nothing for an account never added.
func TestKnownForTheAccountsAdded(t *testing.T) {
	k := keys(t, "session-secret")
	first, err := k.Add("", "alice", now)
	if err != nil {
		t.Fatal(err)
	}
	device, ok := k.KnownFor(first, "alice", now)
	if !ok || len(device) != 32 {
		t.Fatalf("alice's own token: %q %v", device, ok)
	}
	if _, ok := k.KnownFor(first, "bob", now); ok {
		t.Fatal("alice's token proved bob")
	}
	both, err := k.Add(first, "bob", now)
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range []string{"alice", "bob"} {
		if got, ok := k.KnownFor(both, account, now); !ok || got != device {
			t.Fatalf("%s after adding bob: %q %v, want device %q", account, got, ok, device)
		}
	}
	// A bad presented token starts a new device rather than failing.
	fresh, err := k.Add("garbage", "alice", now)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := k.KnownFor(fresh, "alice", now); got == device {
		t.Fatal("a garbage token kept the old device id")
	}
}

// Every way a token can be wrong makes the device unknown, never an error.
func TestBadTokensAreUnknown(t *testing.T) {
	k := keys(t, "session-secret")
	token, err := k.Add("", "alice", now)
	if err != nil {
		t.Fatal(err)
	}
	body, mac, _ := strings.Cut(token, ".")
	raw, _ := base64.RawURLEncoding.DecodeString(body)
	tampered := append([]byte(nil), raw...)
	tampered[len(tampered)-5] ^= 1 // a bit of the account tag
	cases := map[string]string{
		"empty":            "",
		"no dot":           body,
		"tampered body":    base64.RawURLEncoding.EncodeToString(tampered) + "." + mac,
		"cut signature":    body + "." + mac[:10],
		"another server's": mustAdd(t, keys(t, "other-secret"), "alice"),
		"too long":         strings.Repeat("a", 600) + "." + mac,
	}
	for name, bad := range cases {
		if _, ok := k.KnownFor(bad, "alice", now); ok {
			t.Errorf("%s: proved alice", name)
		}
	}
	if _, ok := k.KnownFor(token, "alice", now.Add(Lifetime+48*time.Hour)); ok {
		t.Error("an entry past its lifetime proved alice")
	}
}

func mustAdd(t *testing.T, k Keys, account string) string {
	t.Helper()
	token, err := k.Add("", account, now)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// A shared laptop keeps the newest MaxAccounts accounts.
func TestAtMostMaxAccounts(t *testing.T) {
	k := keys(t, "session-secret")
	token := ""
	accounts := []string{"a1", "a2", "a3", "a4", "a5", "a6"}
	for _, a := range accounts {
		var err error
		if token, err = k.Add(token, a, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := k.KnownFor(token, "a1", now); ok {
		t.Fatal("the oldest of six accounts was kept")
	}
	for _, a := range accounts[1:] {
		if _, ok := k.KnownFor(token, a, now); !ok {
			t.Fatalf("%s was dropped", a)
		}
	}
	// Signing in again moves an account to the front without duplicating it.
	if token, _ = k.Add(token, "a2", now); true {
		d, _ := k.Read(token)
		if len(d.entries) != MaxAccounts {
			t.Fatalf("%d entries after a repeat sign-in, want %d", len(d.entries), MaxAccounts)
		}
	}
}

// The token names no one: neither the account id nor any address appears in
// it, and an address's tag is stable over case and spaces.
func TestNothingThatNamesAPerson(t *testing.T) {
	k := keys(t, "session-secret")
	id := "11111111-1111-4111-8111-111111111111"
	token := mustAdd(t, k, id)
	body, _, _ := strings.Cut(token, ".")
	raw, _ := base64.RawURLEncoding.DecodeString(body)
	if strings.Contains(token, id) || strings.Contains(string(raw), id) || strings.Contains(string(raw), "1111") {
		t.Fatal("the token carries the account id")
	}
	if k.AddressTag(" Alice@Example.com ") != k.AddressTag("alice@example.com") {
		t.Fatal("an address's tag differs by case or spaces")
	}
	if strings.Contains(k.AddressTag("alice@example.com"), "alice") {
		t.Fatal("an address's tag carries the address")
	}
}
