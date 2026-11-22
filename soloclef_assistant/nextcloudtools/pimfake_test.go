package nextcloudtools

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_connectors/nextcloud"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/storedtoken"
)

// fakeDAV is a stand-in Nextcloud for the contact, calendar and notes
// tools: CalDAV and CardDAV homes with their collections and objects, ETags
// that change on every write and are checked on every conditional one, and
// the Notes app's API. A calendar-query that asks for expansion is answered
// from expanded, which a test fills with what a real server sends for the
// range (the occurrences in UTC, each with its RECURRENCE-ID), since the
// fake does not implement RRULE: that is the server's job, and the
// end-to-end run checks the real one.
type fakeDAV struct {
	t      *testing.T
	server *httptest.Server
	mu     sync.Mutex
	// collections are "calendars/<name>" and "addressbooks/<name>".
	collections map[string]fakeCollection
	// objects are by "calendars/<cal>/<name>" or "addressbooks/<book>/<name>".
	objects map[string]fakeObject
	// expanded answers an expanding query of a calendar.
	expanded map[string][]fakeObject
	notes    map[int64]nextcloud.Note
	noNotes  bool
	nextTag  int
	// writes is every PUT and DELETE, "METHOD path If-Match/If-None-Match".
	writes []string
	// reports is the body of every REPORT.
	reports []string
}

type fakeCollection struct {
	display, zone string
	writable      bool
	components    []string
}

type fakeObject struct {
	name, etag, data string
}

const (
	davUser     = "ada"
	davPassword = "app-password"
)

func newFakeDAV(t *testing.T) *fakeDAV {
	f := &fakeDAV{t: t, collections: map[string]fakeCollection{}, objects: map[string]fakeObject{}, expanded: map[string][]fakeObject{}, notes: map[int64]nextcloud.Note{}}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeDAV) tag() string {
	f.nextTag++
	return `"tag-` + strconv.Itoa(f.nextTag) + `"`
}

func (f *fakeDAV) addObject(collection, name, data string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	etag := f.tag()
	f.objects[collection+"/"+name] = fakeObject{name: name, etag: etag, data: data}
	return etag
}

func (f *fakeDAV) object(key string) fakeObject {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.objects[key]
}

// tools is the package's tools over this fake, for Ada.
func (f *fakeDAV) tools(t *testing.T) *Tools {
	sealed, err := storedtoken.Seal(secretKey, davPassword, time.Unix(0, 0), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	config, _ := json.Marshal(map[string]any{"server_url": f.server.URL, "username": davUser, "app_password": sealed, "_token_encrypted": true})
	credentials, err := nextcloud.NewCredentials(secretKey, f.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	tools := &Tools{
		Rows: rows{configs: map[string]string{ada: string(config)}}, Files: &files{}, Credentials: credentials,
		Transport: f.server.Client().Transport,
		Timing:    nextcloud.Timing{Listing: 5 * time.Second, Stall: 2 * time.Second, MaxRetryWait: 10 * time.Millisecond},
		Now:       func() time.Time { return time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC) },
		Logger:    slog.New(slog.DiscardHandler),
	}
	if err := tools.Check(); err != nil {
		t.Fatal(err)
	}
	return tools
}

var (
	calendarHome = "/remote.php/dav/calendars/" + davUser + "/"
	bookHome     = "/remote.php/dav/addressbooks/users/" + davUser + "/"
	notesPath    = "/index.php/apps/notes/api/v1/notes"
)

func (f *fakeDAV) serve(w http.ResponseWriter, r *http.Request) {
	user, password, ok := r.BasicAuth()
	if !ok || user != davUser || password != davPassword {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case strings.HasPrefix(r.URL.Path, notesPath):
		f.serveNotes(w, r, body)
	case strings.HasPrefix(r.URL.Path, calendarHome):
		f.serveDAV(w, r, body, "calendars", strings.TrimPrefix(r.URL.Path, calendarHome))
	case strings.HasPrefix(r.URL.Path, bookHome):
		f.serveDAV(w, r, body, "addressbooks", strings.TrimPrefix(r.URL.Path, bookHome))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeDAV) home(kind string) string {
	if kind == "calendars" {
		return calendarHome
	}
	return bookHome
}

func (f *fakeDAV) serveDAV(w http.ResponseWriter, r *http.Request, body []byte, kind, rest string) {
	parts := strings.Split(strings.TrimSuffix(rest, "/"), "/")
	if rest == "" {
		parts = nil
	}
	switch {
	case r.Method == "PROPFIND" && len(parts) == 0:
		f.listCollections(w, kind)
	case r.Method == "REPORT" && len(parts) == 1:
		f.reports = append(f.reports, string(body))
		f.report(w, kind, parts[0], string(body))
	case len(parts) == 2:
		f.serveObject(w, r, body, kind+"/"+parts[0]+"/"+parts[1])
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeDAV) listCollections(w http.ResponseWriter, kind string) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:cal="urn:ietf:params:xml:ns:caldav" xmlns:card="urn:ietf:params:xml:ns:carddav" xmlns:cs="http://calendarserver.org/ns/" xmlns:x1="http://apple.com/ns/ical/">`)
	b.WriteString(`<d:response><d:href>` + f.home(kind) + `</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
	names := make([]string, 0, len(f.collections))
	for key := range f.collections {
		if strings.HasPrefix(key, kind+"/") {
			names = append(names, strings.TrimPrefix(key, kind+"/"))
		}
	}
	sort.Strings(names)
	for _, name := range names {
		c := f.collections[kind+"/"+name]
		kindXML := `<cal:calendar/>`
		if kind == "addressbooks" {
			kindXML = `<card:addressbook/>`
		}
		privileges := `<d:privilege><d:read/></d:privilege>`
		if c.writable {
			privileges += `<d:privilege><d:write/></d:privilege>`
		}
		comps := ""
		for _, comp := range c.components {
			comps += `<cal:comp name="` + comp + `"/>`
		}
		zone := ""
		if c.zone != "" {
			zone = `<cal:calendar-timezone>` + html.EscapeString("BEGIN:VCALENDAR\r\nBEGIN:VTIMEZONE\r\nTZID:"+c.zone+"\r\nEND:VTIMEZONE\r\nEND:VCALENDAR") + `</cal:calendar-timezone>`
		}
		b.WriteString(`<d:response><d:href>` + f.home(kind) + name + `/</d:href><d:propstat><d:prop>` +
			`<d:resourcetype><d:collection/>` + kindXML + `</d:resourcetype><d:displayname>` + html.EscapeString(c.display) + `</d:displayname>` +
			`<cal:supported-calendar-component-set>` + comps + `</cal:supported-calendar-component-set>` + zone +
			`<d:current-user-privilege-set>` + privileges + `</d:current-user-privilege-set></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
	}
	// A trash bin, which is not a calendar, and an href outside the home.
	b.WriteString(`<d:response><d:href>` + f.home(kind) + `trashbin/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
	b.WriteString(`<d:response><d:href>/remote.php/dav/calendars/someone-else/theirs/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/><cal:calendar/></d:resourcetype><d:current-user-privilege-set><d:privilege><d:write/></d:privilege></d:current-user-privilege-set></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
	b.WriteString(`</d:multistatus>`)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = io.WriteString(w, b.String())
}

var textMatch = regexp.MustCompile(`<[a-z]+:text-match[^>]*>([^<]*)</`)

func (f *fakeDAV) report(w http.ResponseWriter, kind, collection, body string) {
	if _, known := f.collections[kind+"/"+collection]; !known {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var found []fakeObject
	if strings.Contains(body, "expand") {
		found = f.expanded[collection]
	} else {
		for key, object := range f.objects {
			if strings.HasPrefix(key, kind+"/"+collection+"/") {
				found = append(found, object)
			}
		}
		sort.Slice(found, func(i, j int) bool { return found[i].name < found[j].name })
	}
	if match := textMatch.FindStringSubmatch(body); match != nil {
		needle := strings.ToLower(html.UnescapeString(match[1]))
		kept := found[:0:0]
		for _, object := range found {
			if strings.Contains(strings.ToLower(object.data), needle) {
				kept = append(kept, object)
			}
		}
		found = kept
	}
	dataTag := "cal:calendar-data"
	if kind == "addressbooks" {
		dataTag = "card:address-data"
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:cal="urn:ietf:params:xml:ns:caldav" xmlns:card="urn:ietf:params:xml:ns:carddav">`)
	for _, object := range found {
		b.WriteString(`<d:response><d:href>` + f.home(kind) + collection + "/" + object.name + `</d:href><d:propstat><d:prop><d:getetag>` +
			html.EscapeString(object.etag) + `</d:getetag><` + dataTag + `>` + html.EscapeString(object.data) + `</` + dataTag + `></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
	}
	b.WriteString(`</d:multistatus>`)
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = io.WriteString(w, b.String())
}

func (f *fakeDAV) serveObject(w http.ResponseWriter, r *http.Request, body []byte, key string) {
	collection := key[:strings.LastIndex(key, "/")]
	current, exists := f.objects[key]
	switch r.Method {
	case http.MethodGet:
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", current.etag)
		_, _ = io.WriteString(w, current.data)
	case http.MethodPut, http.MethodDelete:
		f.writes = append(f.writes, r.Method+" "+key+" "+r.Header.Get("If-Match")+r.Header.Get("If-None-Match"))
		if !f.collections[collection].writable {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if match := r.Header.Get("If-Match"); match != "" && (!exists || match != current.etag) {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		if r.Header.Get("If-None-Match") == "*" && exists {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		if r.Method == http.MethodDelete {
			delete(f.objects, key)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		etag := f.tag()
		f.objects[key] = fakeObject{name: key[strings.LastIndex(key, "/")+1:], etag: etag, data: string(body)}
		w.Header().Set("ETag", etag)
		if exists {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusCreated)
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakeDAV) serveNotes(w http.ResponseWriter, r *http.Request, body []byte) {
	if f.noNotes {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	idText := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, notesPath), "/")
	write := func(value any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
	if idText == "" {
		switch r.Method {
		case http.MethodGet:
			list := []nextcloud.Note{}
			for _, note := range f.notes {
				if r.URL.Query().Get("exclude") == "content" {
					note.Content = ""
				}
				list = append(list, note)
			}
			sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
			write(list)
		case http.MethodPost:
			var in map[string]string
			_ = json.Unmarshal(body, &in)
			id := int64(len(f.notes) + 100)
			note := nextcloud.Note{ID: id, ETag: fmt.Sprintf("n%d", f.nextTag), Title: in["title"], Category: in["category"], Content: in["content"], Modified: 1}
			f.nextTag++
			f.notes[id] = note
			write(note)
		}
		return
	}
	id, _ := strconv.ParseInt(idText, 10, 64)
	note, exists := f.notes[id]
	if !exists {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch r.Method {
	case http.MethodGet:
		write(note)
	case http.MethodPut:
		f.writes = append(f.writes, "PUT note/"+idText+" "+r.Header.Get("If-Match"))
		if r.Header.Get("If-Match") != `"`+note.ETag+`"` {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		var in nextcloud.NoteChange
		_ = json.Unmarshal(body, &in)
		if in.Title != nil {
			note.Title = *in.Title
		}
		if in.Category != nil {
			note.Category = *in.Category
		}
		if in.Content != nil {
			note.Content = *in.Content
		}
		f.nextTag++
		note.ETag = fmt.Sprintf("n%d", f.nextTag)
		f.notes[id] = note
		write(note)
	}
}
