package nextcloud

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// PIM is one account's contacts and calendars over CardDAV and CalDAV
// (remote.php/dav), and its notes over the Notes app's API (notes.go): the
// transport the chat's contact, calendar and notes tools are built on
// (soloclef_assistant/nextcloudtools).
//
// It moves objects, not meaning. A calendar object comes back as the
// iCalendar text the server holds and a contact as its vCard text, and
// what goes back is text the caller made: reading and changing an event's
// fields is the caller's, which keeps this module free of anything outside
// the standard library.
//
// # What keeps the app password where it belongs
//
// The same rules as the file client's, because it is that client
// underneath: one server (the connection's, checked by Credentials), no
// redirect followed, and every address built here from checked names. An
// href a server sends back is never requested as it is: it is read for
// the collection and object names it holds, which must be under the
// account's own calendar or address book home, and the address is built
// again from those names.
//
// # Writes
//
// Every write is conditional. A new object is sent with If-None-Match: *,
// so it can never replace one; a change or a delete carries the ETag of
// the version the caller read (If-Match), so an object that changed in
// between is refused (ErrChanged) instead of being overwritten with an
// older copy. A write is retried only on the answers that say the server
// did nothing, as the file writer's are.
type PIM struct {
	client *Client
}

// NewPIM builds the contacts, calendars and notes transport for one
// account over the caller's transport, with the file client's timings.
func NewPIM(account Account, transport http.RoundTripper, timing Timing) *PIM {
	return &PIM{client: NewClient(account, transport, timing)}
}

// SetSleep replaces how the transport waits between attempts, for a test
// of retrying.
func (p *PIM) SetSleep(sleep func(context.Context, time.Duration) error) { p.client.sleep = sleep }

// The failures a PIM caller tells apart, besides the file client's.
var (
	// ErrChanged: a conditional write found the object changed (or gone)
	// since the version the caller read.
	ErrChanged = errors.New("it was changed in Nextcloud since it was read")
	// ErrNoNotesApp: the server has no Notes app, or it is switched off.
	ErrNoNotesApp = errors.New("the Notes app is not installed on this Nextcloud")
	// ErrReadOnly: the server refused a write to a collection the account
	// may only read.
	ErrReadOnly = errors.New("that calendar or address book is read-only")
)

// Home is a kind of PIM collection home under remote.php/dav.
type Home string

const (
	// Calendars is the CalDAV home: calendars/{user}/.
	Calendars Home = "calendars"
	// AddressBooks is the CardDAV home: addressbooks/users/{user}/.
	AddressBooks Home = "addressbooks/users"
)

// Collection is one calendar or address book of the account.
type Collection struct {
	// Name is the collection's URL segment: what an object's id starts with.
	Name        string
	DisplayName string
	// Color is the calendar's colour as the server keeps it (#RRGGBB[AA]),
	// or "".
	Color string
	// TimeZone is the TZID of the calendar's own time zone
	// (calendar-timezone), or "" when it has none.
	TimeZone string
	// Components is what a calendar holds (VEVENT, VTODO, ...); empty for an
	// address book, and for a calendar whose server did not say.
	Components []string
	// Writable is whether the account may change what is in it, from the
	// server's own privilege set. A subscription or a share given read-only
	// is not.
	Writable bool
}

// Object is one calendar object or vCard.
type Object struct {
	// Collection and Name are the object's two URL segments.
	Collection string
	Name       string
	// ETag is the version: the value a conditional write sends back. The
	// quotes are kept, since If-Match must carry the tag exactly.
	ETag string
	// Data is the iCalendar or vCard text.
	Data string
}

// davPrivileges is the current-user-privilege-set: each privilege holds
// one element, whose name is the privilege.
type davPrivileges struct {
	Privileges []struct {
		Named []struct {
			XMLName xml.Name
		} `xml:",any"`
	} `xml:"DAV: privilege"`
}

// collectionProp is what a collection listing reads.
type collectionProp struct {
	DisplayName  *string `xml:"DAV: displayname"`
	ResourceType *struct {
		Calendar     *struct{} `xml:"urn:ietf:params:xml:ns:caldav calendar"`
		AddressBook  *struct{} `xml:"urn:ietf:params:xml:ns:carddav addressbook"`
		Subscription *struct{} `xml:"http://calendarserver.org/ns/ subscribed"`
	} `xml:"DAV: resourcetype"`
	Components *struct {
		Comps []struct {
			Name string `xml:"name,attr"`
		} `xml:"urn:ietf:params:xml:ns:caldav comp"`
	} `xml:"urn:ietf:params:xml:ns:caldav supported-calendar-component-set"`
	TimeZone   *string        `xml:"urn:ietf:params:xml:ns:caldav calendar-timezone"`
	Color      *string        `xml:"http://apple.com/ns/ical/ calendar-color"`
	Privileges *davPrivileges `xml:"DAV: current-user-privilege-set"`
	ETag       *string        `xml:"DAV: getetag"`
	// CalendarData and AddressData are an object's text in a REPORT reply.
	CalendarData *string `xml:"urn:ietf:params:xml:ns:caldav calendar-data"`
	AddressData  *string `xml:"urn:ietf:params:xml:ns:carddav address-data"`
}

type pimMultistatus struct {
	XMLName   xml.Name `xml:"DAV: multistatus"`
	Responses []struct {
		Href      string        `xml:"DAV: href"`
		Propstats []pimPropstat `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

type pimPropstat struct {
	Status string         `xml:"DAV: status"`
	Prop   collectionProp `xml:"DAV: prop"`
}

// collectionsBody asks for what a Collection holds.
const collectionsBody = `<?xml version="1.0" encoding="UTF-8"?>` +
	`<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:cs="http://calendarserver.org/ns/" xmlns:x1="http://apple.com/ns/ical/">` +
	`<d:prop><d:resourcetype/><d:displayname/><c:supported-calendar-component-set/><c:calendar-timezone/>` +
	`<x1:calendar-color/><d:current-user-privilege-set/></d:prop></d:propfind>`

// homePath is the URL path of the account's home of a kind, with its
// trailing slash and the server's sub-path, unescaped.
func (p *PIM) homePath(home Home) string {
	base, _ := url.Parse(p.client.account.BaseURL)
	prefix := ""
	if base != nil {
		prefix = strings.TrimRight(base.Path, "/")
	}
	return prefix + "/remote.php/dav/" + string(home) + "/" + p.client.account.Username + "/"
}

// address is the absolute URL of a home, a collection in it, or an object
// in a collection. Every name is checked (ValidName) and escaped on its
// own, so no name can climb out of the home or become a query.
func (p *PIM) address(home Home, names ...string) (string, error) {
	escaped := make([]string, 0, len(names))
	for _, name := range names {
		if !ValidName(name) {
			return "", fmt.Errorf("%w: %q is not a calendar, address book or object name", ErrInvalidPath, name)
		}
		escaped = append(escaped, url.PathEscape(name))
	}
	address := strings.TrimRight(p.client.account.BaseURL, "/") + "/remote.php/dav/" + string(home) + "/" +
		url.PathEscape(p.client.account.Username) + "/"
	if len(escaped) > 0 {
		address += strings.Join(escaped, "/")
	}
	if len(names) == 1 {
		// A collection is addressed as one: a server answers a collection's
		// address without the slash with a redirect, which is not followed.
		address += "/"
	}
	return address, nil
}

// namesIn is the names an href holds below the account's home of a kind:
// none for the home itself, one for a collection, two for an object. false
// when the href is anywhere else, or holds a name a write could not use.
func (p *PIM) namesIn(home Home, href string) ([]string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return nil, false
	}
	// The decoded path: a name with an escaped character is compared, and
	// later escaped again, as the name it is.
	rest, inside := strings.CutPrefix(parsed.Path, p.homePath(home))
	if !inside {
		// The home itself, sent without its trailing slash.
		if parsed.Path == strings.TrimSuffix(p.homePath(home), "/") {
			return nil, true
		}
		return nil, false
	}
	rest = strings.TrimSuffix(rest, "/")
	if rest == "" {
		return nil, true
	}
	names := strings.Split(rest, "/")
	if len(names) > 2 {
		return nil, false
	}
	for _, name := range names {
		if !ValidName(name) {
			return nil, false
		}
	}
	return names, true
}

// multistatus sends a PROPFIND or REPORT and reads the bounded reply.
func (p *PIM) multistatus(ctx context.Context, method, address string, depth, body string) (pimMultistatus, error) {
	ctx, done := context.WithTimeout(ctx, p.client.timing.Listing)
	defer done()
	response, err := p.client.sendTo(ctx, method, address, "the calendar or address book",
		http.Header{"Depth": {depth}, "Content-Type": {"application/xml; charset=utf-8"}}, body)
	if err != nil {
		return pimMultistatus{}, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, listingLimit+1))
	if err != nil {
		return pimMultistatus{}, fmt.Errorf("%w: reading the reply: %v", ErrUnavailable, err)
	}
	if len(raw) > listingLimit {
		return pimMultistatus{}, fmt.Errorf("%w: the reply is larger than %d bytes", ErrUnavailable, listingLimit)
	}
	var reply pimMultistatus
	if err := xml.Unmarshal(raw, &reply); err != nil {
		return pimMultistatus{}, fmt.Errorf("%w: the reply is not a WebDAV multistatus: %v", ErrUnavailable, err)
	}
	return reply, nil
}

// found is a response's properties that came back 200, merged.
func found(propstats []pimPropstat) (collectionProp, bool) {
	var props collectionProp
	ok := false
	for _, propstat := range propstats {
		if !strings.Contains(propstat.Status+" ", " 200 ") {
			continue
		}
		ok = true
		merged := propstat.Prop
		for _, pair := range []struct{ to, from **string }{
			{&props.DisplayName, &merged.DisplayName}, {&props.TimeZone, &merged.TimeZone}, {&props.Color, &merged.Color},
			{&props.ETag, &merged.ETag}, {&props.CalendarData, &merged.CalendarData}, {&props.AddressData, &merged.AddressData},
		} {
			if *pair.from != nil {
				*pair.to = *pair.from
			}
		}
		if merged.ResourceType != nil {
			props.ResourceType = merged.ResourceType
		}
		if merged.Components != nil {
			props.Components = merged.Components
		}
		if merged.Privileges != nil {
			props.Privileges = merged.Privileges
		}
	}
	return props, ok
}

// writable reads the privilege set: write, write-content or all.
// write-properties alone (a birthdays calendar's) changes the collection's
// name and colour, not what is in it. A server that sent none is taken as read-only, since a
// write it then refuses is a worse answer than one not offered.
func writable(privileges *davPrivileges) bool {
	if privileges == nil {
		return false
	}
	for _, privilege := range privileges.Privileges {
		for _, named := range privilege.Named {
			if named.XMLName.Space != "DAV:" {
				continue
			}
			switch named.XMLName.Local {
			case "write", "write-content", "all":
				return true
			}
		}
	}
	return false
}

// tzidOf is the TZID a calendar-timezone property's VTIMEZONE names.
func tzidOf(vtimezone string) string {
	for _, line := range strings.Split(strings.ReplaceAll(vtimezone, "\r\n", "\n"), "\n") {
		if value, isTZID := strings.CutPrefix(strings.TrimSpace(line), "TZID:"); isTZID {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// Collections is the account's calendars or address books, in the
// server's order. The home itself, an inbox, an outbox, a trash bin and
// anything else that is not a calendar or an address book are left out.
// A calendar subscription is listed, read-only.
func (p *PIM) Collections(ctx context.Context, home Home) ([]Collection, error) {
	address, err := p.address(home)
	if err != nil {
		return nil, err
	}
	reply, err := p.multistatus(ctx, "PROPFIND", address, "1", collectionsBody)
	if err != nil {
		return nil, err
	}
	collections := []Collection{}
	for _, response := range reply.Responses {
		names, inside := p.namesIn(home, response.Href)
		if !inside || len(names) != 1 {
			continue
		}
		props, ok := found(response.Propstats)
		if !ok || props.ResourceType == nil {
			continue
		}
		kind := props.ResourceType
		isCalendar := kind.Calendar != nil || kind.Subscription != nil
		if (home == Calendars && !isCalendar) || (home == AddressBooks && kind.AddressBook == nil) {
			continue
		}
		collection := Collection{Name: names[0], DisplayName: text(props.DisplayName), Color: text(props.Color),
			Writable: kind.Subscription == nil && writable(props.Privileges)}
		if collection.DisplayName == "" {
			collection.DisplayName = collection.Name
		}
		if props.TimeZone != nil {
			collection.TimeZone = tzidOf(*props.TimeZone)
		}
		if props.Components != nil {
			for _, comp := range props.Components.Comps {
				collection.Components = append(collection.Components, strings.ToUpper(comp.Name))
			}
		}
		collections = append(collections, collection)
	}
	return collections, nil
}

// objects reads a REPORT reply's objects, each with its text and ETag. A
// response outside the collection, or without its text, is dropped.
func (p *PIM) objects(home Home, collection string, reply pimMultistatus) []Object {
	out := []Object{}
	for _, response := range reply.Responses {
		names, inside := p.namesIn(home, response.Href)
		if !inside || len(names) != 2 || names[0] != collection {
			continue
		}
		props, ok := found(response.Propstats)
		if !ok {
			continue
		}
		data := props.CalendarData
		if home == AddressBooks {
			data = props.AddressData
		}
		if data == nil || strings.TrimSpace(*data) == "" {
			continue
		}
		out = append(out, Object{Collection: collection, Name: names[1], ETag: text(props.ETag), Data: *data})
	}
	return out
}

// EventQuery is a calendar-query for events.
type EventQuery struct {
	// Start and End bound the events to those that overlap the range;
	// both zero for no bound. Either both or neither is set.
	Start, End time.Time
	// Text, when set, keeps the events whose title contains it, without
	// regard to case.
	Text string
	// Expand asks the server to write out a repeating event's occurrences
	// in the range, each as an event of its own with its RECURRENCE-ID and
	// its times in UTC (RFC 4791, 9.6.5), so an occurrence moved or
	// cancelled on its own reads as it is. It needs a range.
	Expand bool
}

// davTime is a time as CalDAV's time-range and expand take it: UTC.
func davTime(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// QueryEvents is the events of one calendar that match the query.
func (p *PIM) QueryEvents(ctx context.Context, calendar string, query EventQuery) ([]Object, error) {
	if query.Start.IsZero() != query.End.IsZero() || (query.Expand && query.Start.IsZero()) {
		return nil, errors.New("nextcloud: an event query has a start and an end or neither, and expanding needs both")
	}
	address, err := p.address(Calendars, calendar)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<c:calendar-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop><d:getetag/>`)
	if query.Expand {
		b.WriteString(`<c:calendar-data><c:expand start="` + davTime(query.Start) + `" end="` + davTime(query.End) + `"/></c:calendar-data>`)
	} else {
		b.WriteString(`<c:calendar-data/>`)
	}
	b.WriteString(`</d:prop><c:filter><c:comp-filter name="VCALENDAR"><c:comp-filter name="VEVENT">`)
	if !query.Start.IsZero() {
		b.WriteString(`<c:time-range start="` + davTime(query.Start) + `" end="` + davTime(query.End) + `"/>`)
	}
	if text := strings.TrimSpace(query.Text); text != "" {
		b.WriteString(`<c:prop-filter name="SUMMARY"><c:text-match collation="i;unicode-casemap">` + xmlText(text) + `</c:text-match></c:prop-filter>`)
	}
	b.WriteString(`</c:comp-filter></c:comp-filter></c:filter></c:calendar-query>`)
	reply, err := p.multistatus(ctx, "REPORT", address, "1", b.String())
	if err != nil {
		return nil, err
	}
	return p.objects(Calendars, calendar, reply), nil
}

// contactFields are the vCard properties a contact search looks in.
var contactFields = []string{"FN", "NICKNAME", "EMAIL", "TEL", "ORG"}

// QueryContacts is the contacts of one address book whose name, nickname,
// email address, phone number or organisation contains the text, without
// regard to case; every contact when text is empty. At most limit come
// back (the server is asked to stop there, and the reply is cut there
// too, for a server that does not).
func (p *PIM) QueryContacts(ctx context.Context, book, text string, limit int) ([]Object, error) {
	address, err := p.address(AddressBooks, book)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<card:addressbook-query xmlns:d="DAV:" xmlns:card="urn:ietf:params:xml:ns:carddav">`)
	b.WriteString(`<d:prop><d:getetag/><card:address-data/></d:prop>`)
	if text = strings.TrimSpace(text); text != "" {
		b.WriteString(`<card:filter test="anyof">`)
		for _, field := range contactFields {
			b.WriteString(`<card:prop-filter name="` + field + `"><card:text-match collation="i;unicode-casemap" match-type="contains">` +
				xmlText(text) + `</card:text-match></card:prop-filter>`)
		}
		b.WriteString(`</card:filter>`)
	} else {
		b.WriteString(`<card:filter/>`)
	}
	b.WriteString(`<card:limit><card:nresults>` + strconv.Itoa(max(limit, 1)) + `</card:nresults></card:limit></card:addressbook-query>`)
	reply, err := p.multistatus(ctx, "REPORT", address, "1", b.String())
	if err != nil {
		return nil, err
	}
	found := p.objects(AddressBooks, book, reply)
	if len(found) > limit {
		found = found[:limit]
	}
	return found, nil
}

// objectLimit bounds one object read whole: a vCard with a photo is the
// largest common one, well under this.
const objectLimit = 4 << 20

// Object reads one calendar object or vCard, with its ETag.
func (p *PIM) Object(ctx context.Context, home Home, collection, name string) (Object, error) {
	address, err := p.address(home, collection, name)
	if err != nil {
		return Object{}, err
	}
	ctx, done := context.WithTimeout(ctx, p.client.timing.Listing)
	defer done()
	response, err := p.client.sendTo(ctx, http.MethodGet, address, collection+"/"+name, nil, "")
	if err != nil {
		return Object{}, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, objectLimit+1))
	if err != nil {
		return Object{}, fmt.Errorf("%w: reading it: %v", ErrUnavailable, err)
	}
	if len(raw) > objectLimit {
		return Object{}, fmt.Errorf("%w: it is larger than %d bytes", ErrUnavailable, objectLimit)
	}
	if !utf8.Valid(raw) {
		return Object{}, fmt.Errorf("%w: it is not UTF-8 text", ErrUnavailable)
	}
	return Object{Collection: collection, Name: name, ETag: response.Header.Get("ETag"), Data: string(raw)}, nil
}

// contentTypes is what each home's objects are sent as.
var contentTypes = map[Home]string{
	Calendars:    "text/calendar; charset=utf-8",
	AddressBooks: "text/vcard; charset=utf-8",
}

// Put writes an object. With etag "" it is a new object, and an object of
// that name already there is ErrExists; with the ETag of the version read,
// it replaces that version only, and anything else there is ErrChanged.
// The new ETag is returned when the server sent one (a server that changed
// the text on the way in sends none, which is RFC 4791's rule).
func (p *PIM) Put(ctx context.Context, home Home, collection, name, data, etag string) (string, error) {
	address, err := p.address(home, collection, name)
	if err != nil {
		return "", err
	}
	header := http.Header{"Content-Type": {contentTypes[home]}}
	if etag == "" {
		header.Set("If-None-Match", "*")
	} else {
		header.Set("If-Match", etag)
	}
	ctx, done := context.WithTimeout(ctx, p.client.timing.Listing)
	defer done()
	response, err := p.client.exchange(ctx, exchange{
		method: http.MethodPut, address: address, named: collection + "/" + name, header: header, body: data,
		succeeded: func(status int) bool { return status == http.StatusCreated || status == http.StatusNoContent },
		later:     writeLater,
		refused:   p.writeRefusal(etag),
	})
	if err != nil {
		return "", err
	}
	drain(response)
	return response.Header.Get("ETag"), nil
}

// Delete removes an object, only in the version read (If-Match): an
// object changed since is ErrChanged and stays as it is.
func (p *PIM) Delete(ctx context.Context, home Home, collection, name, etag string) error {
	if etag == "" {
		return errors.New("nextcloud: a delete names the version it removes")
	}
	address, err := p.address(home, collection, name)
	if err != nil {
		return err
	}
	ctx, done := context.WithTimeout(ctx, p.client.timing.Listing)
	defer done()
	response, err := p.client.exchange(ctx, exchange{
		method: http.MethodDelete, address: address, named: collection + "/" + name, header: http.Header{"If-Match": {etag}},
		succeeded: func(status int) bool { return status == http.StatusNoContent || status == http.StatusOK },
		later:     writeLater,
		refused:   p.writeRefusal(etag),
	})
	if err != nil {
		return err
	}
	drain(response)
	return nil
}

// writeRefusal words the statuses a conditional write tells apart.
func (p *PIM) writeRefusal(etag string) func(int) error {
	return func(status int) error {
		switch status {
		case http.StatusPreconditionFailed:
			if etag == "" {
				return ErrExists
			}
			return ErrChanged
		case http.StatusForbidden:
			// A 403 on a write is the collection's rights, not the app
			// password: that one is refused on the read before it with 401.
			return ErrReadOnly
		}
		return nil
	}
}
