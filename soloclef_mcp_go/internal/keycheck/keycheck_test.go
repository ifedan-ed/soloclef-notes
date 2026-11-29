package keycheck_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/keycheck"
)

// api stands in for the API's gate: each key answers with a fixed status
// and, for a working key, its scope; every question is counted.
type api struct {
	statuses map[string]int
	scopes   map[string]string
	asked    atomic.Int32
}

func (a *api) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	a.asked.Add(1)
	if request.URL.Path != "/api/v1/pats/current" || request.Method != http.MethodGet {
		writer.WriteHeader(http.StatusNotFound)
		return
	}
	authorization := request.Header.Get("Authorization")
	status, known := a.statuses[authorization]
	if !known {
		status = http.StatusUnauthorized
	}
	writer.WriteHeader(status)
	if status == http.StatusOK {
		body, given := a.scopes[authorization]
		if !given {
			body = `{"id":1,"label":"k","expires_at":null,"access":"all","tools":[]}`
		}
		_, _ = writer.Write([]byte(body))
	}
}

// clock is a time that moves only when told.
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func setUp(t *testing.T) (*api, *clock, *keycheck.Checker) {
	t.Helper()
	backend := &api{statuses: map[string]int{
		"Bearer sc_pat_good":  http.StatusOK,
		"Bearer sc_pat_off":   http.StatusForbidden,
		"Bearer sc_pat_flaky": http.StatusBadGateway,
		"Bearer sc_pat_read":  http.StatusOK,
		"Bearer sc_pat_odd":   http.StatusOK,
	}, scopes: map[string]string{
		"Bearer sc_pat_read": `{"id":2,"label":"Open WebUI","expires_at":null,"access":"read","tools":["notes_search","pubmed"]}`,
		"Bearer sc_pat_odd":  `{"id":3}`,
	}}
	server := httptest.NewServer(backend)
	t.Cleanup(server.Close)
	clk := &clock{at: time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)}
	return backend, clk, keycheck.New(server.URL+"/api/v1", 2*time.Second, clk.now)
}

func TestTheAPIsThreeAnswersAreTheThreeVerdicts(t *testing.T) {
	_, _, checker := setUp(t)
	for key, want := range map[string]keycheck.Verdict{
		"sc_pat_good":    keycheck.Valid,
		"sc_pat_typo":    keycheck.Invalid, // unknown to the API: mistyped or revoked
		"sc_pat_revoked": keycheck.Invalid,
		"sc_pat_off":     keycheck.AccessOff,
	} {
		got, err := checker.Check(context.Background(), key)
		if err != nil || got.Verdict != want {
			t.Errorf("%s: %v, %v; want %v", key, got, err, want)
		}
	}
}

// A working key comes with what it may do; a 200 that names no access is
// the API unable to say, not a key with some default scope.
func TestAWorkingKeyComesWithItsScope(t *testing.T) {
	_, _, checker := setUp(t)
	got, err := checker.Check(context.Background(), "sc_pat_read")
	if err != nil || got.Scope.Access != "read" || strings.Join(got.Scope.Groups, ",") != "notes_search,pubmed" {
		t.Fatalf("a read-only key: %+v, %v", got, err)
	}
	if !got.Scope.Allows("soloclef_pubmed_search") || got.Scope.Allows("soloclef_delete_document") {
		t.Errorf("the read-only key's tools: %+v", got.Scope)
	}
	if _, err := checker.Check(context.Background(), "sc_pat_odd"); !errors.Is(err, keycheck.ErrUnavailable) {
		t.Errorf("a scope with no access gave %v, want ErrUnavailable", err)
	}
}

// A verdict is remembered, a working key for a minute and a refused one for
// seconds, so a busy agent costs the API one lookup a minute and a fixed key
// gets in soon.
func TestVerdictsAreRememberedBriefly(t *testing.T) {
	backend, clk, checker := setUp(t)
	ask := func(key string) {
		t.Helper()
		if _, err := checker.Check(context.Background(), key); err != nil {
			t.Fatal(err)
		}
	}
	ask("sc_pat_good")
	ask("sc_pat_good")
	ask("sc_pat_typo")
	ask("sc_pat_typo")
	if n := backend.asked.Load(); n != 2 {
		t.Fatalf("the API was asked %d times, want 2 (one per key)", n)
	}

	clk.at = clk.at.Add(keycheck.RefusedFor + 1)
	ask("sc_pat_good")
	ask("sc_pat_typo")
	if n := backend.asked.Load(); n != 3 {
		t.Fatalf("after the refusal window the API was asked %d times in all, want 3", n)
	}

	clk.at = clk.at.Add(keycheck.ValidFor)
	ask("sc_pat_good")
	if n := backend.asked.Load(); n != 4 {
		t.Fatalf("after the working window the API was asked %d times in all, want 4", n)
	}
}

// A revoked key stops passing once its remembered verdict runs out.
func TestARevokedKeyIsRefusedOnceItsVerdictRunsOut(t *testing.T) {
	backend, clk, checker := setUp(t)
	if got, _ := checker.Check(context.Background(), "sc_pat_good"); got.Verdict != keycheck.Valid {
		t.Fatalf("got %v", got)
	}
	backend.statuses["Bearer sc_pat_good"] = http.StatusUnauthorized
	clk.at = clk.at.Add(keycheck.ValidFor + 1)
	if got, _ := checker.Check(context.Background(), "sc_pat_good"); got.Verdict != keycheck.Invalid {
		t.Fatalf("a revoked key still passed: %v", got)
	}
}

// An API that cannot answer is no verdict, and is not remembered: the next
// request asks again.
func TestAnAPIThatCannotSayIsUnavailableAndNotRemembered(t *testing.T) {
	backend, _, checker := setUp(t)
	for range 2 {
		if _, err := checker.Check(context.Background(), "sc_pat_flaky"); !errors.Is(err, keycheck.ErrUnavailable) {
			t.Fatalf("a 502 gave %v, want ErrUnavailable", err)
		}
	}
	if n := backend.asked.Load(); n != 2 {
		t.Errorf("the API was asked %d times, want 2", n)
	}

	down := keycheck.New("http://127.0.0.1:1/api/v1", time.Second, time.Now)
	if _, err := down.Check(context.Background(), "sc_pat_good"); !errors.Is(err, keycheck.ErrUnavailable) {
		t.Errorf("an unreachable API gave %v, want ErrUnavailable", err)
	}
}
