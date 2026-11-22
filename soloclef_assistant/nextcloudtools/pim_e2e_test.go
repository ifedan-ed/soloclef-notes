package nextcloudtools

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_connectors/nextcloud"
)

// The contact, calendar and notes tools against a real Nextcloud: a
// throwaway one, never a person's. Opt-in:
//
//	docker run -d --name pim-e2e-nextcloud -p 127.0.0.1:38917:80 -e SQLITE_DATABASE=nc \
//	  -e NEXTCLOUD_ADMIN_USER=ada -e NEXTCLOUD_ADMIN_PASSWORD=… nextcloud:stable
//	docker exec -u www-data pim-e2e-nextcloud php occ app:install notes
//	docker exec -u www-data -e NC_PASS=… pim-e2e-nextcloud php occ user:auth-tokens:add --password-from-env ada
//	SOLOCLEF_NEXTCLOUD_PIM_TEST_URL=http://127.0.0.1:38917 SOLOCLEF_NEXTCLOUD_PIM_TEST_USER=ada \
//	  SOLOCLEF_NEXTCLOUD_PIM_TEST_APP_PASSWORD=… go test ./nextcloudtools/ -run AgainstARealNextcloud -count=1 -v
//
// What it proves that the stand-in cannot: the server's own expansion of
// a series (with an occurrence moved and one cancelled by these tools),
// its privilege sets, its ETags on conditional writes, and the Notes API.
func TestTheContactCalendarAndNotesToolsAgainstARealNextcloud(t *testing.T) {
	server, user, password := os.Getenv("SOLOCLEF_NEXTCLOUD_PIM_TEST_URL"), os.Getenv("SOLOCLEF_NEXTCLOUD_PIM_TEST_USER"), os.Getenv("SOLOCLEF_NEXTCLOUD_PIM_TEST_APP_PASSWORD")
	if server == "" || user == "" || password == "" {
		t.Skip("set SOLOCLEF_NEXTCLOUD_PIM_TEST_URL, _USER and _APP_PASSWORD to a throwaway Nextcloud")
	}
	// A password stored as the first connections stored it, in the clear:
	// Credentials reads both forms.
	config, _ := json.Marshal(map[string]any{"server_url": server, "username": user, "app_password": password})
	credentials, err := nextcloud.NewCredentials(secretKey, server)
	if err != nil {
		t.Fatal(err)
	}
	tools := &Tools{
		Rows: rows{configs: map[string]string{ada: string(config)}}, Files: &files{}, Credentials: credentials,
		Transport: http.DefaultTransport.(*http.Transport).Clone(),
		Timing:    nextcloud.Timing{Listing: 30 * time.Second, Stall: 30 * time.Second, MaxRetryWait: time.Second},
		Now:       time.Now, Logger: slog.New(slog.DiscardHandler),
	}
	if err := tools.Check(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	read := func(name, args string) string {
		t.Helper()
		out, err := run(t, tools, ada, name, args, nil)
		if err != nil {
			t.Fatalf("%s %s: %v", name, args, err)
		}
		return out
	}
	change := func(name, args string) string {
		t.Helper()
		if _, _, err := tools.Preview(ctx, ada, name, json.RawMessage(args)); err != nil {
			t.Fatalf("preview %s %s: %v", name, args, err)
		}
		out, err := approve(t, tools, name, args)
		if err != nil {
			t.Fatalf("%s %s: %v", name, args, err)
		}
		return out
	}
	must := func(out string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("no %s in\n%s", want, out)
			}
		}
	}

	// Calendars: the personal one is writable, the birthdays one is not.
	out := read(CalendarsTool, `{}`)
	must(out, `"calendar":"personal","name":"Personal"`, `"writable":true`, `"calendar":"contact_birthdays"`)
	if !regexp.MustCompile(`"calendar":"contact_birthdays","name":"Contact birthdays"[^}]*"writable":false`).MatchString(out) {
		t.Errorf("the birthdays calendar is offered for writing:\n%s", out)
	}
	if _, err := approve(t, tools, CreateEventTool, `{"calendar":"contact_birthdays","title":"x","start":"2027-01-05","all_day":true}`); !errors.Is(err, errReadOnly) {
		t.Errorf("read-only calendar: %v", err)
	}

	// A timed event in London, read back in Lagos, an hour ahead in winter.
	created := change(CreateEventTool, `{"calendar":"personal","title":"E2E lunch","start":"2027-01-08T13:00","end":"2027-01-08T14:30","time_zone":"Europe/London"}`)
	lunch := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(created)[1]
	out = read(EventsTool, `{"start":"2027-01-08","end":"2027-01-08","time_zone":"Africa/Lagos"}`)
	must(out, `"title":"E2E lunch","start":"Fri 2027-01-08 14:00","end":"Fri 2027-01-08 15:30"`)
	must(read(ReadEventTool, `{"id":"`+lunch+`","time_zone":"Europe/London"}`), `"event_time_zone":"Europe/London"`, `"start":"Fri 2027-01-08 13:00"`)

	// An all-day event of two days.
	trip := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(change(CreateEventTool, `{"title":"E2E trip","start":"2027-01-11","end":"2027-01-12","all_day":true}`))[1]
	must(read(EventsTool, `{"start":"2027-01-10","end":"2027-01-13","time_zone":"Europe/London"}`), `"title":"E2E trip","start":"Mon 2027-01-11","end":"Tue 2027-01-12","all_day":true`)

	// A weekly series written by another client.
	pim := nextcloud.NewPIM(nextcloud.Account{BaseURL: server, Username: user, LoginName: user, AppPassword: password}, tools.Transport, tools.Timing)
	series := strings.ReplaceAll(strings.ReplaceAll(weekly, "standup-1", "e2e-standup"), "20261103", "20270105")
	if _, err := pim.Put(ctx, nextcloud.Calendars, "personal", "e2e-standup.ics", series, ""); err != nil {
		t.Fatal(err)
	}
	out = read(EventsTool, `{"start":"2027-01-11","end":"2027-01-20","time_zone":"Africa/Lagos"}`)
	must(out, `"start":"Tue 2027-01-12 10:00"`, `"occurrence":"20270112T090000Z"`, `"start":"Tue 2027-01-19 10:00"`, `"occurrence":"20270119T090000Z"`)
	if occurrences := strings.Count(out, `"id":"personal/e2e-standup.ics"`); occurrences != 2 {
		t.Errorf("%d occurrences in\n%s", occurrences, out)
	}
	// Without a scope, nothing is changed.
	if _, err := approve(t, tools, UpdateEventTool, `{"id":"personal/e2e-standup.ics","title":"x"}`); err == nil {
		t.Error("a series was changed without a scope")
	}
	// Move one occurrence, cancel another: the server's expansion agrees.
	change(UpdateEventTool, `{"id":"personal/e2e-standup.ics","scope":"occurrence","occurrence":"20270112T090000Z","start":"2027-01-12T11:00","time_zone":"Africa/Lagos","title":"E2E moved standup"}`)
	change(DeleteEventTool, `{"id":"personal/e2e-standup.ics","scope":"occurrence","occurrence":"20270119T090000Z"}`)
	out = read(EventsTool, `{"start":"2027-01-11","end":"2027-01-27","time_zone":"Africa/Lagos"}`)
	must(out, `"title":"E2E moved standup","start":"Tue 2027-01-12 11:00"`, `"start":"Tue 2027-01-26 10:00"`)
	if strings.Contains(out, "2027-01-19") {
		t.Errorf("the cancelled occurrence is still there:\n%s", out)
	}
	// The whole series to 09:00: the moved occurrence and the cancelled
	// one stay what they were.
	change(UpdateEventTool, `{"id":"personal/e2e-standup.ics","scope":"series","start":"2027-01-05T09:00","time_zone":"Africa/Lagos"}`)
	out = read(EventsTool, `{"start":"2027-01-11","end":"2027-01-27","time_zone":"Africa/Lagos"}`)
	must(out, `"title":"E2E moved standup","start":"Tue 2027-01-12 11:00"`, `"start":"Tue 2027-01-26 09:00"`)
	if strings.Contains(out, "2027-01-19") {
		t.Errorf("the cancelled occurrence came back:\n%s", out)
	}
	must(read(SearchEventTool, `{"query":"standup","time_zone":"Africa/Lagos"}`), `"id":"personal/e2e-standup.ics"`, `"repeats":"FREQ=WEEKLY;BYDAY=TU"`)

	// A change planned, then the event edited elsewhere: refused.
	plan, err := tools.planUpdateEvent(ctx, ada, json.RawMessage(`{"id":"`+lunch+`","location":"Canteen"}`))
	if err != nil {
		t.Fatal(err)
	}
	collection, name, _ := parseObjectID(lunch, errEventID)
	object, err := pim.Object(ctx, nextcloud.Calendars, collection, name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pim.Put(ctx, nextcloud.Calendars, collection, name, strings.Replace(object.Data, "SUMMARY:E2E lunch", "SUMMARY:E2E lunch (edited)", 1), object.ETag); err != nil {
		t.Fatal(err)
	}
	if _, err := plan.apply(ctx); !errors.Is(err, errChanged) {
		t.Errorf("a stale change: %v", err)
	}
	change(DeleteEventTool, `{"id":"personal/e2e-standup.ics","scope":"series"}`)
	change(DeleteEventTool, `{"id":"`+lunch+`"}`)
	change(DeleteEventTool, `{"id":"`+trip+`"}`)
	if strings.Contains(read(EventsTool, `{"start":"2027-01-01","end":"2027-01-31","time_zone":"UTC"}`), "standup") {
		t.Error("the deleted series is still listed")
	}

	// Contacts and notes, named for this run, since a rerun finds the
	// last run's too.
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	change(CreateContactTool, `{"name":"E2E Ada Lovelace","given_name":"Ada","family_name":"Lovelace","emails":[{"address":"e2e-ada-`+tag+`@example.org","type":"work"}],"phones":[{"number":"+44 20 0000","type":"cell"}]}`)
	out = read(SearchContactTool, `{"query":"e2e-ada-`+tag+`"}`)
	must(out, `"name":"E2E Ada Lovelace"`, `"emails":["work: e2e-ada-`+tag+`@example.org"]`)
	contact := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(out)[1]
	change(UpdateContactTool, `{"id":"`+contact+`","phones":[{"number":"+44 20 1111","type":"work"}],"organization":"Engines"}`)
	must(read(ReadContactTool, `{"id":"`+contact+`"}`), `"phones":["work: +44 20 1111"]`, `"organization":"Engines"`, `"emails":["work: e2e-ada-`+tag+`@example.org"]`)

	out = change(CreateNoteTool, `{"title":"E2E shopping `+tag+`","content":"- milk `+tag+`","category":"E2E"}`)
	note := regexp.MustCompile(`"id":"([0-9]+)"`).FindStringSubmatch(out)[1]
	must(read(SearchNoteTool, `{"query":"milk `+tag+`"}`), `"title":"E2E shopping `+tag+`"`, `"category":"E2E"`)
	preview, _, err := tools.Preview(ctx, ada, UpdateNoteTool, json.RawMessage(`{"id":`+note+`,"append":"- eggs"}`))
	if err != nil || len(preview.Fields) != 1 {
		t.Fatalf("%+v %v", preview, err)
	}
	change(UpdateNoteTool, `{"id":`+note+`,"append":"- eggs"}`)
	must(read(ReadNoteTool, `{"id":`+note+`}`), "- milk "+tag+"\n- eggs")
}
