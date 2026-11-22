package nextcloudtools

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_agent/event"
	"git.danvics.com/danvics/soloclef/soloclef_agent/tool"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/nextcloud"
)

// approve runs a tool as the loop runs a call a person approved.
func approve(t *testing.T, tools *Tools, name, args string) (string, error) {
	t.Helper()
	for _, made := range tools.ForTurn(ada) {
		if made.Name == name {
			return made.Run(context.Background(), tool.Call{Name: name, Args: json.RawMessage(args), Approved: true})
		}
	}
	t.Fatalf("no tool %s", name)
	return "", nil
}

// A weekly series in Lagos time, Tuesdays at 10:00, written as a client
// writes one: with its VTIMEZONE.
const weekly = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Other client//EN\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:Africa/Lagos\r\nBEGIN:STANDARD\r\nDTSTART:19700101T000000\r\nTZOFFSETFROM:+0100\r\nTZOFFSETTO:+0100\r\nTZNAME:WAT\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\nUID:standup-1\r\nDTSTAMP:20261101T000000Z\r\nSUMMARY:Standup\\, team\r\nX-CLIENT-THING:kept as it is\r\n" +
	"DTSTART;TZID=Africa/Lagos:20261103T100000\r\nDTEND;TZID=Africa/Lagos:20261103T103000\r\nRRULE:FREQ=WEEKLY;BYDAY=TU\r\n" +
	"BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT10M\r\nDESCRIPTION:Reminder\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

// Its two occurrences of 24 November and 1 December as the server's
// expansion writes them: UTC, with RECURRENCE-ID.
const weeklyExpanded = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Sabre//EN\r\n" +
	"BEGIN:VEVENT\r\nUID:standup-1\r\nDTSTAMP:20261101T000000Z\r\nSUMMARY:Standup\\, team\r\nDTSTART:20261124T090000Z\r\nDTEND:20261124T093000Z\r\nRECURRENCE-ID:20261124T090000Z\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:standup-1\r\nDTSTAMP:20261101T000000Z\r\nSUMMARY:Standup\\, team\r\nDTSTART:20261201T090000Z\r\nDTEND:20261201T093000Z\r\nRECURRENCE-ID:20261201T090000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

const holiday = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Other client//EN\r\n" +
	"BEGIN:VEVENT\r\nUID:holiday-1\r\nDTSTAMP:20261101T000000Z\r\nSUMMARY:Holiday\r\nDTSTART;VALUE=DATE:20261125\r\nDTEND;VALUE=DATE:20261127\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func calendarWorld(t *testing.T) (*fakeDAV, *Tools) {
	f := newFakeDAV(t)
	f.collections["calendars/personal"] = fakeCollection{display: "Personal", writable: true, components: []string{"VEVENT"}, zone: "Africa/Lagos"}
	f.collections["calendars/contact_birthdays"] = fakeCollection{display: "Contact birthdays", components: []string{"VEVENT"}}
	f.collections["calendars/tasks"] = fakeCollection{display: "Tasks", writable: true, components: []string{"VTODO"}}
	f.addObject("calendars/personal", "standup.ics", weekly)
	f.addObject("calendars/personal", "holiday.ics", holiday)
	f.expanded["personal"] = []fakeObject{{name: "standup.ics", etag: `"x"`, data: weeklyExpanded}, {name: "holiday.ics", etag: `"y"`, data: holiday}}
	return f, f.tools(t)
}

func TestTheCalendarsListedAreTheAccountsOwnEventCalendars(t *testing.T) {
	_, tools := calendarWorld(t)
	out, err := run(t, tools, ada, CalendarsTool, `{}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Not the tasks list, not the trash bin, not another user's href.
	if !strings.Contains(out, `{"calendar":"contact_birthdays","name":"Contact birthdays","writable":false}`) ||
		!strings.Contains(out, `{"calendar":"personal","name":"Personal","time_zone":"Africa/Lagos","writable":true}`) ||
		strings.Contains(out, "tasks") || strings.Contains(out, "trashbin") || strings.Contains(out, "theirs") {
		t.Errorf("result:\n%s", out)
	}
}

func TestARangeListsEachOccurrenceInTheReadersZone(t *testing.T) {
	f, tools := calendarWorld(t)
	out, err := run(t, tools, ada, EventsTool, `{"start":"2026-11-23","end":"2026-12-01","time_zone":"Europe/London"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`"id":"personal/standup.ics","title":"Standup, team","start":"Tue 2026-11-24 09:00","end":"Tue 2026-11-24 09:30","calendar":"Personal","occurrence":"20261124T090000Z","repeats":"yes"`,
		// An all-day event shows its last day, not iCalendar's exclusive end.
		`"id":"personal/holiday.ics","title":"Holiday","start":"Wed 2026-11-25","end":"Thu 2026-11-26","all_day":true`,
		`"start":"Tue 2026-12-01 09:00"`,
	}
	at := 0
	for _, want := range lines {
		next := strings.Index(out[at:], want)
		if next < 0 {
			t.Fatalf("missing, or out of order, %s in:\n%s", want, out)
		}
		at += next
	}
	// The range went to the server in UTC, expanded, from midnight London.
	if report := f.reports[len(f.reports)-1]; !strings.Contains(report, `<c:expand start="20261123T000000Z" end="20261202T000000Z"/>`) {
		t.Errorf("report %s", report)
	}
	// The card holds titles and times only.
	payload, ok := Card(event.Event{Tool: EventsTool, Text: out})
	card := payload.(CardPayload)
	if !ok || card.Kind != "events" || len(card.Items) != 3 || card.Items[1] != (CardItem{Title: "Holiday", Start: "Wed 2026-11-25", End: "Thu 2026-11-26", AllDay: true, Where: "Personal"}) {
		t.Errorf("card %+v", payload)
	}
}

func TestEveryChangeAsksAndNothingIsWrittenUnapproved(t *testing.T) {
	f, tools := calendarWorld(t)
	for _, made := range tools.ForTurn(ada) {
		changing := slices.Contains(ChangingNames(), made.Name)
		switch {
		case changing && (made.Approval != tool.AlwaysAsk || made.MustAsk == nil || !made.MustAsk(nil) || made.Parallel):
			t.Errorf("%s changes something and does not always ask", made.Name)
		case !changing && (made.Approval == tool.Auto || made.MustAsk != nil) && made.Name != CreateTool && made.Name != TrashTool:
			t.Errorf("%s reads and is declared %v", made.Name, made.Approval)
		}
		if changing {
			_, err := made.Run(context.Background(), tool.Call{Name: made.Name, Args: json.RawMessage(`{"id":"personal/standup.ics","title":"x","start":"2026-11-24","all_day":true,"name":"x","content":"x"}`)})
			if !errors.Is(err, errNotApproved) {
				t.Errorf("%s ran unapproved: %v", made.Name, err)
			}
		}
	}
	if len(f.writes) != 0 {
		t.Errorf("written: %v", f.writes)
	}
}

func TestANewEventIsWrittenInItsZoneAndNeverReplacesOne(t *testing.T) {
	f, tools := calendarWorld(t)
	args := `{"title":"Lunch with Ada","start":"2026-11-27T13:00","end":"2026-11-27T14:30","time_zone":"Europe/London","location":"Canteen"}`
	change, mine, err := tools.Preview(context.Background(), ada, CreateEventTool, json.RawMessage(args))
	if err != nil || !mine {
		t.Fatal(mine, err)
	}
	if change.Action != "create" || change.Where != "Personal" || !reflect.DeepEqual(change.Fields[0], FieldChange{Field: "When", After: "Fri 2026-11-27 13:00–14:30 (Europe/London)"}) {
		t.Errorf("preview %+v", change)
	}
	// Previewing wrote nothing.
	if len(f.writes) != 0 {
		t.Fatalf("a preview wrote %v", f.writes)
	}
	out, err := approve(t, tools, CreateEventTool, args)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 1 || !strings.HasSuffix(f.writes[0], " *") {
		t.Fatalf("writes %v", f.writes)
	}
	key := strings.Fields(f.writes[0])[1]
	data := f.object(key).data
	for _, want := range []string{"DTSTART;TZID=Europe/London:20261127T130000", "DTEND;TZID=Europe/London:20261127T143000",
		"BEGIN:VTIMEZONE", "TZID:Europe/London", "BEGIN:DAYLIGHT", "TZOFFSETTO:+0100", "LOCATION:Canteen", "SUMMARY:Lunch with Ada"} {
		if !strings.Contains(data, want) {
			t.Errorf("no %q in\n%s", want, data)
		}
	}
	payload, _ := Card(event.Event{Tool: CreateEventTool, Text: out})
	if card := payload.(CardPayload); card.Change == nil || card.Change.Done != "created" || !strings.HasSuffix(card.Change.Link, "/index.php/apps/calendar/timeGridDay/2026-11-27") {
		t.Errorf("card %+v", payload)
	}
	// A read-only calendar is refused before anything is written.
	if _, err := approve(t, tools, CreateEventTool, `{"calendar":"contact_birthdays","title":"x","start":"2026-11-27","all_day":true}`); !errors.Is(err, errReadOnly) {
		t.Errorf("read-only: %v", err)
	}
	// An all-day event's end is its last day: two days are DTEND + 1.
	if _, err := approve(t, tools, CreateEventTool, `{"title":"Trip","start":"2026-12-03","end":"2026-12-04","all_day":true}`); err != nil {
		t.Fatal(err)
	}
	data = f.object(strings.Fields(f.writes[len(f.writes)-1])[1]).data
	if !strings.Contains(data, "DTSTART;VALUE=DATE:20261203") || !strings.Contains(data, "DTEND;VALUE=DATE:20261205") || strings.Contains(data, "VTIMEZONE") {
		t.Errorf("all-day:\n%s", data)
	}
}

func TestATimedEventNeedsItsZone(t *testing.T) {
	_, tools := calendarWorld(t)
	_, err := approve(t, tools, CreateEventTool, `{"title":"x","start":"2026-11-27T13:00"}`)
	if err == nil || !strings.Contains(err.Error(), "time_zone is required") {
		t.Errorf("err %v", err)
	}
	_, err = approve(t, tools, CreateEventTool, `{"title":"x","start":"2026-11-27T13:00","time_zone":"Local"}`)
	if err == nil || !strings.Contains(err.Error(), "IANA") {
		t.Errorf("err %v", err)
	}
}

func TestARepeatingEventIsChangedOnlyWhereTheCallSays(t *testing.T) {
	f, tools := calendarWorld(t)
	// Without a scope the model is told to say which.
	if _, err := approve(t, tools, UpdateEventTool, `{"id":"personal/standup.ics","title":"Sync"}`); err == nil || !strings.Contains(err.Error(), "say which you mean") {
		t.Fatalf("err %v", err)
	}
	before := f.object("calendars/personal/standup.ics")
	args := `{"id":"personal/standup.ics","scope":"occurrence","occurrence":"20261124T090000Z","start":"2026-11-24T11:00","time_zone":"Africa/Lagos"}`
	change, _, err := tools.Preview(context.Background(), ada, UpdateEventTool, json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	if change.Scope != "occurrence" || change.Repeats != "Every Tuesday" || change.Occurrence != "Tue 2026-11-24 10:00" || change.Title != "Standup, team" ||
		!reflect.DeepEqual(change.Fields[0], FieldChange{Field: "When", Before: "Tue 2026-11-24 10:00–10:30 (Africa/Lagos)", After: "Tue 2026-11-24 11:00–11:30 (Africa/Lagos)"}) {
		t.Errorf("preview %+v", change)
	}
	if _, err := approve(t, tools, UpdateEventTool, args); err != nil {
		t.Fatal(err)
	}
	if last := f.writes[len(f.writes)-1]; last != "PUT calendars/personal/standup.ics "+before.etag {
		t.Errorf("write %s", last)
	}
	data := f.object("calendars/personal/standup.ics").data
	for _, want := range []string{
		// The series is as it was, and gains one occurrence of its own,
		// keyed in the series' own zone.
		"DTSTART;TZID=Africa/Lagos:20261103T100000", "RRULE:FREQ=WEEKLY;BYDAY=TU", "X-CLIENT-THING:kept as it is",
		"RECURRENCE-ID;TZID=Africa/Lagos:20261124T100000", "DTSTART;TZID=Africa/Lagos:20261124T110000", "DTEND;TZID=Africa/Lagos:20261124T113000",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("no %q in\n%s", want, data)
		}
	}
	if strings.Count(data, "BEGIN:VALARM") != 2 || strings.Count(data, "RRULE") != 1 {
		t.Errorf("alarms or rules:\n%s", data)
	}
	// An occurrence the series does not have is refused.
	if _, err := approve(t, tools, UpdateEventTool, `{"id":"personal/standup.ics","scope":"occurrence","occurrence":"20261125T090000Z","title":"x"}`); err == nil ||
		!strings.Contains(err.Error(), "no occurrence at that time") {
		t.Errorf("err %v", err)
	}
}

func TestAChangeToAnEventChangedMeanwhileIsRefused(t *testing.T) {
	f, tools := calendarWorld(t)
	args := `{"id":"personal/holiday.ics","title":"Long weekend"}`
	plan, err := tools.planUpdateEvent(context.Background(), ada, json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	// Someone edits it in Nextcloud between the read and the write.
	f.addObject("calendars/personal", "holiday.ics", holiday)
	if _, err := plan.apply(context.Background()); !errors.Is(err, errChanged) {
		t.Errorf("err %v", err)
	}
}

func TestDeletingOneOccurrenceCancelsItAndTheSeriesStays(t *testing.T) {
	f, tools := calendarWorld(t)
	out, err := approve(t, tools, DeleteEventTool, `{"id":"personal/standup.ics","scope":"occurrence","occurrence":"20261201T090000Z"}`)
	if err != nil {
		t.Fatal(err)
	}
	data := f.object("calendars/personal/standup.ics").data
	if !strings.Contains(data, "EXDATE;TZID=Africa/Lagos:20261201T100000") || !strings.Contains(data, "RRULE") || !strings.Contains(out, "the other occurrences stay") {
		t.Errorf("result %s\n%s", out, data)
	}
	// The series, whole: one DELETE of the version read.
	etag := f.object("calendars/personal/standup.ics").etag
	change, _, err := tools.Preview(context.Background(), ada, DeleteEventTool, json.RawMessage(`{"id":"personal/standup.ics","scope":"series"}`))
	if err != nil || change.Fields[1].Before != "Every Tuesday" {
		t.Fatalf("%+v %v", change, err)
	}
	if _, err := approve(t, tools, DeleteEventTool, `{"id":"personal/standup.ics","scope":"series"}`); err != nil {
		t.Fatal(err)
	}
	if last := f.writes[len(f.writes)-1]; last != "DELETE calendars/personal/standup.ics "+etag {
		t.Errorf("write %s", last)
	}
}

func TestMovingASeriesMovesItsOwnChangesWithIt(t *testing.T) {
	f, tools := calendarWorld(t)
	if _, err := approve(t, tools, DeleteEventTool, `{"id":"personal/standup.ics","scope":"occurrence","occurrence":"20261201T090000Z"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := approve(t, tools, UpdateEventTool, `{"id":"personal/standup.ics","scope":"series","start":"2026-11-03T09:00","time_zone":"Africa/Lagos"}`); err != nil {
		t.Fatal(err)
	}
	data := f.object("calendars/personal/standup.ics").data
	if !strings.Contains(data, "DTSTART;TZID=Africa/Lagos:20261103T090000") || !strings.Contains(data, "EXDATE;TZID=Africa/Lagos:20261201T090000") {
		t.Errorf("moved:\n%s", data)
	}
	// To another day it is refused: BYDAY=TU would keep the Tuesdays.
	if _, err := approve(t, tools, UpdateEventTool, `{"id":"personal/standup.ics","scope":"series","start":"2026-11-04T09:00","time_zone":"Africa/Lagos"}`); err == nil ||
		!strings.Contains(err.Error(), "another day") {
		t.Errorf("err %v", err)
	}
}

func TestASearchWithoutARangeListsEachSeriesOnce(t *testing.T) {
	_, tools := calendarWorld(t)
	out, err := run(t, tools, ada, SearchEventTool, `{"query":"standup","time_zone":"Africa/Lagos"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, `"id":"personal/standup.ics"`) != 1 || !strings.Contains(out, `"start":"Tue 2026-11-03 10:00"`) || !strings.Contains(out, `"repeats":"FREQ=WEEKLY;BYDAY=TU"`) || strings.Contains(out, "Holiday") {
		t.Errorf("result:\n%s", out)
	}
}

func TestReadingAnEventShowsItsRuleAndItsOwnZone(t *testing.T) {
	_, tools := calendarWorld(t)
	if _, err := approve(t, tools, DeleteEventTool, `{"id":"personal/standup.ics","scope":"occurrence","occurrence":"20261124T090000Z"}`); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, tools, ada, ReadEventTool, `{"id":"personal/standup.ics","time_zone":"Europe/London"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"event_time_zone":"Africa/Lagos"`, `"repeats":"FREQ=WEEKLY;BYDAY=TU"`, `"occurrences_cancelled":["Tue 2026-11-24 09:00"]`, `"start":"Tue 2026-11-03 09:00"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in\n%s", want, out)
		}
	}
	if _, err := run(t, tools, ada, ReadEventTool, `{"id":"../x/y","time_zone":"UTC"}`, nil); !errors.Is(err, errEventID) {
		t.Errorf("err %v", err)
	}
}

func TestAZoneIsWrittenWithEachOfItsChanges(t *testing.T) {
	london, _ := time.LoadLocation("Europe/London")
	zone := vtimezone(london, time.Date(2026, 6, 1, 12, 0, 0, 0, london))
	daylight, standard := 0, 0
	for _, part := range zone.Children {
		switch part.Name {
		case "DAYLIGHT":
			daylight++
		case "STANDARD":
			standard++
		}
	}
	// Eleven years: about eleven of each change, and the first observance.
	if daylight < 10 || standard < 10 {
		t.Errorf("%d daylight, %d standard", daylight, standard)
	}
	lagos, _ := time.LoadLocation("Africa/Lagos")
	if zone := vtimezone(lagos, time.Now()); len(zone.Children) != 1 || zone.Children[0].Props.Get("TZOFFSETTO").Value != "+0100" {
		t.Errorf("lagos %+v", zone.Children)
	}
}

const ada1 = "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:ada-1\r\nFN:Ada Lovelace\r\nN:Lovelace;Ada;;;\r\n" +
	"item1.EMAIL;TYPE=INTERNET:ada@example.org\r\nitem1.X-ABLabel:Old\r\nTEL;TYPE=CELL:+44 20 1234\r\n" +
	"CATEGORIES:friends,maths\r\nORG:Analytical Engines;Research\r\n" +
	"PHOTO;ENCODING=b;TYPE=JPEG:QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVphYmNkZWZnaGlqa2xtbm9wcXJzdHV2d3h5ejAxMjM0\r\n NTY3ODk=\r\nEND:VCARD\r\n"

func contactWorld(t *testing.T) (*fakeDAV, *Tools) {
	f := newFakeDAV(t)
	f.collections["addressbooks/contacts"] = fakeCollection{display: "Contacts", writable: true}
	f.collections["addressbooks/z-server-generated--system"] = fakeCollection{display: "Accounts"}
	f.addObject("addressbooks/contacts", "ada.vcf", ada1)
	return f, f.tools(t)
}

func TestAContactIsFoundByItsAddressAndReadWhole(t *testing.T) {
	f, tools := contactWorld(t)
	out, err := run(t, tools, ada, SearchContactTool, `{"query":"example.org"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `{"id":"contacts/ada.vcf","name":"Ada Lovelace","emails":["ada@example.org"],"phones":["cell: +44 20 1234"],"organization":"Analytical Engines, Research","address_book":"Contacts"}`) {
		t.Errorf("result:\n%s", out)
	}
	if report := f.reports[0]; !strings.Contains(report, `test="anyof"`) || !strings.Contains(report, `<card:prop-filter name="EMAIL">`) {
		t.Errorf("report %s", report)
	}
	// The card names the person and says nothing else about them.
	payload, _ := Card(event.Event{Tool: SearchContactTool, Text: out})
	raw, _ := json.Marshal(payload)
	if !strings.Contains(string(raw), "Ada Lovelace") || strings.Contains(string(raw), "example.org") || strings.Contains(string(raw), "1234") {
		t.Errorf("card %s", raw)
	}
}

func TestAContactChangeTouchesOnlyTheLinesItSets(t *testing.T) {
	f, tools := contactWorld(t)
	args := `{"id":"contacts/ada.vcf","emails":[{"address":"ada@engines.example","type":"work"}],"job_title":"Analyst"}`
	change, _, err := tools.Preview(context.Background(), ada, UpdateContactTool, json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	want := []FieldChange{{Field: "Job title", After: "Analyst"}, {Field: "Email", Before: "ada@example.org", After: "work: ada@engines.example"}}
	if change.Title != "Ada Lovelace" || !reflect.DeepEqual(change.Fields, want) {
		t.Errorf("preview %+v", change)
	}
	if _, err := approve(t, tools, UpdateContactTool, args); err != nil {
		t.Fatal(err)
	}
	data := f.object("addressbooks/contacts/ada.vcf").data
	// Untouched lines go back exactly: the category list stays a list, the
	// photo stays folded; the old address and its grouped label are gone.
	for _, want := range []string{"CATEGORIES:friends,maths\r\n", "ORG:Analytical Engines;Research\r\n", "EMAIL;TYPE=work:ada@engines.example\r\n", "TITLE:Analyst\r\n", "TEL;TYPE=CELL:+44 20 1234\r\n", "REV:"} {
		if !strings.Contains(data, want) {
			t.Errorf("no %q in\n%s", want, data)
		}
	}
	if strings.Contains(data, "ada@example.org") || strings.Contains(data, "X-ABLabel") {
		t.Errorf("old address kept:\n%s", data)
	}
	if !strings.Contains(strings.ReplaceAll(data, "\r\n ", ""), "QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVphYmNkZWZnaGlqa2xtbm9wcXJzdHV2d3h5ejAxMjM0NTY3ODk=") {
		t.Errorf("photo changed:\n%s", data)
	}
}

func TestANewContactGoesToTheOneBookThatTakesIt(t *testing.T) {
	f, tools := contactWorld(t)
	_, err := approve(t, tools, CreateContactTool, `{"name":"Charles Babbage","given_name":"Charles","family_name":"Babbage","phones":[{"number":"+44 1","type":"work"}],"birthday":"1791-12-26"}`)
	if err != nil {
		t.Fatal(err)
	}
	last := f.writes[len(f.writes)-1]
	if !strings.HasPrefix(last, "PUT addressbooks/contacts/") || !strings.HasSuffix(last, " *") {
		t.Fatalf("write %s", last)
	}
	data := f.object(strings.Fields(last)[1]).data
	for _, want := range []string{"BEGIN:VCARD\r\nVERSION:3.0\r\n", "FN:Charles Babbage", "N:Babbage;Charles;;;", "TEL;TYPE=work:+44 1", "BDAY:1791-12-26", "END:VCARD\r\n"} {
		if !strings.Contains(data, want) {
			t.Errorf("no %q in\n%s", want, data)
		}
	}
	if _, err := approve(t, tools, CreateContactTool, `{"name":"x","emails":[{"address":"not an address"}]}`); err == nil {
		t.Error("a bad address was accepted")
	}
}

func notesWorld(t *testing.T) (*fakeDAV, *Tools) {
	f := newFakeDAV(t)
	f.notes[7] = nextcloud.Note{ID: 7, ETag: "e7", Title: "Shopping", Category: "Home", Content: "Shopping\n\n- milk\n- bread", Modified: 200}
	f.notes[8] = nextcloud.Note{ID: 8, ETag: "e8", Title: "Ideas", Content: "Ideas\n\nA bread oven for the garden", Modified: 300}
	return f, f.tools(t)
}

func TestNotesAreFoundByTheirText(t *testing.T) {
	_, tools := notesWorld(t)
	out, err := run(t, tools, ada, SearchNoteTool, `{"query":"bread"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Newest first, each with the text around the match.
	ideas, shopping := strings.Index(out, `"id":8`), strings.Index(out, `"id":7`)
	if ideas < 0 || shopping < ideas || !strings.Contains(out, `"snippet":"Ideas A bread oven for the garden"`) {
		t.Errorf("result:\n%s", out)
	}
	out, err = run(t, tools, ada, SearchNoteTool, `{"category":"home"}`, nil)
	if err != nil || !strings.Contains(out, "Shopping") || strings.Contains(out, "Ideas") {
		t.Errorf("category: %v\n%s", err, out)
	}
}

func TestANoteChangeShowsItsLinesAndSendsTheVersionRead(t *testing.T) {
	f, tools := notesWorld(t)
	args := `{"id":7,"append":"- eggs"}`
	change, _, err := tools.Preview(context.Background(), ada, UpdateNoteTool, json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	if len(change.Fields) != 1 || change.Fields[0].Field != "Text" ||
		!slices.Contains(change.Fields[0].Lines, DiffLine{Op: "+", Text: "- eggs"}) || slices.ContainsFunc(change.Fields[0].Lines, func(l DiffLine) bool { return l.Op == "-" }) {
		t.Errorf("preview %+v", change)
	}
	if _, err := approve(t, tools, UpdateNoteTool, args); err != nil {
		t.Fatal(err)
	}
	if f.notes[7].Content != "Shopping\n\n- milk\n- bread\n- eggs" || f.writes[0] != `PUT note/7 "e7"` {
		t.Errorf("note %q, writes %v", f.notes[7].Content, f.writes)
	}
	if _, err := approve(t, tools, UpdateNoteTool, `{"id":7,"content":"x","append":"y"}`); err == nil {
		t.Error("content and append together were accepted")
	}
}

func TestNoNotesAppIsSaidPlainly(t *testing.T) {
	f, tools := notesWorld(t)
	f.noNotes = true
	if _, err := run(t, tools, ada, SearchNoteTool, `{}`, nil); !errors.Is(err, errNoNotes) {
		t.Errorf("err %v", err)
	}
	if _, _, err := tools.Preview(context.Background(), ada, CreateNoteTool, json.RawMessage(`{"title":"a","content":"b"}`)); !errors.Is(err, errNoNotes) {
		t.Errorf("err %v", err)
	}
}

func TestAPreviewIsOnlyForTheChangingTools(t *testing.T) {
	_, tools := notesWorld(t)
	if _, mine, _ := tools.Preview(context.Background(), ada, SearchNoteTool, json.RawMessage(`{}`)); mine {
		t.Error("a read has a preview")
	}
	// A misspelt field is refused, not ignored.
	if _, _, err := tools.Preview(context.Background(), ada, UpdateNoteTool, json.RawMessage(`{"id":7,"titel":"x"}`)); err == nil || !strings.Contains(err.Error(), "titel") {
		t.Errorf("err %v", err)
	}
}

func TestALineDiffFoldsWhatDidNotChange(t *testing.T) {
	before := "a\nb\nc\nd\ne\nf\ng\nh"
	lines, ok := lineDiff(before, "a\nb\nc\nd\ne\nf\nG\nh")
	if !ok {
		t.Fatal("not compared")
	}
	want := []DiffLine{{"…", "4 lines unchanged"}, {" ", "e"}, {" ", "f"}, {"-", "g"}, {"+", "G"}, {" ", "h"}}
	if !slices.Equal(lines, want) {
		t.Errorf("%+v", lines)
	}
}
