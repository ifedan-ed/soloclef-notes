package nextcloud

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// An href is read for the names it holds under the account's own home,
// and nothing else: another user's home, a path that climbs, and a name a
// write could not use are all dropped.
func TestAnHrefIsOnlyTheNamesUnderTheAccountsHome(t *testing.T) {
	p := NewPIM(Account{BaseURL: "https://cloud.example/nc", Username: "ada b"}, http.DefaultTransport, Timing{})
	for href, want := range map[string][]string{
		"/nc/remote.php/dav/calendars/ada%20b/":                        {},
		"/nc/remote.php/dav/calendars/ada b":                           {},
		"https://cloud.example/nc/remote.php/dav/calendars/ada%20b/p/": {"p"},
		"/nc/remote.php/dav/calendars/ada%20b/p/a%3Fb%23c.ics":         {"p", "a?b#c.ics"},
		"/nc/remote.php/dav/calendars/ben/p/":                          nil,
		"/remote.php/dav/calendars/ada%20b/p/":                         nil,
		"/nc/remote.php/dav/calendars/ada%20b/p/../../ben/x.ics":       nil,
		"/nc/remote.php/dav/calendars/ada%20b/p/x/y.ics":               nil,
		"/nc/remote.php/dav/addressbooks/users/ada%20b/contacts/x.vcf": nil,
	} {
		names, inside := p.namesIn(Calendars, href)
		if want == nil {
			if inside {
				t.Errorf("%s was read as %v", href, names)
			}
			continue
		}
		if !inside || !slices.Equal(names, want) && !(len(want) == 0 && len(names) == 0) {
			t.Errorf("%s: %v %v, want %v", href, names, inside, want)
		}
	}
	// An address is built from checked names only.
	if _, err := p.address(Calendars, "p", ".."); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("err %v", err)
	}
	address, err := p.address(Calendars, "p", "a?b#c.ics")
	if err != nil || address != "https://cloud.example/nc/remote.php/dav/calendars/ada%20b/p/a%3Fb%23c.ics" {
		t.Errorf("%s %v", address, err)
	}
}

// Every write is conditional, and each refusal is told apart.
func TestWritesAreConditionalAndRefusalsNamed(t *testing.T) {
	var seen []string
	status := http.StatusCreated
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.Header.Get("If-None-Match")+r.Header.Get("If-Match"))
		w.WriteHeader(status)
	}))
	defer server.Close()
	p := NewPIM(Account{BaseURL: server.URL, Username: "ada", LoginName: "ada", AppPassword: "x"}, server.Client().Transport,
		Timing{Listing: time.Second, Stall: time.Second, MaxRetryWait: time.Millisecond})
	ctx := context.Background()
	if _, err := p.Put(ctx, Calendars, "p", "e.ics", "BEGIN:VCALENDAR", ""); err != nil {
		t.Fatal(err)
	}
	status = http.StatusPreconditionFailed
	if _, err := p.Put(ctx, Calendars, "p", "e.ics", "x", ""); !errors.Is(err, ErrExists) {
		t.Errorf("new over old: %v", err)
	}
	if _, err := p.Put(ctx, Calendars, "p", "e.ics", "x", `"v1"`); !errors.Is(err, ErrChanged) {
		t.Errorf("changed: %v", err)
	}
	if err := p.Delete(ctx, Calendars, "p", "e.ics", `"v1"`); !errors.Is(err, ErrChanged) {
		t.Errorf("delete changed: %v", err)
	}
	status = http.StatusForbidden
	if _, err := p.Put(ctx, AddressBooks, "b", "c.vcf", "x", `"v1"`); !errors.Is(err, ErrReadOnly) {
		t.Errorf("read-only: %v", err)
	}
	if err := p.Delete(ctx, Calendars, "p", "e.ics", ""); err == nil {
		t.Error("an unconditional delete was sent")
	}
	if want := []string{"PUT *", "PUT *", `PUT "v1"`, `DELETE "v1"`, `PUT "v1"`}; !slices.Equal(seen, want) {
		t.Errorf("sent %v", seen)
	}
	status = http.StatusNotFound
	if _, err := p.Notes(ctx, false); !errors.Is(err, ErrNoNotesApp) {
		t.Errorf("notes: %v", err)
	}
	if !strings.HasSuffix(NoteURL(server.URL+"/", 9), "/index.php/apps/notes/note/9") {
		t.Error(NoteURL(server.URL, 9))
	}
}
