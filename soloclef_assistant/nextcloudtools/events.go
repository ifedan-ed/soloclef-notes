package nextcloudtools

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	// The zones are this binary's own, not the host's: a zone name the
	// model gives must mean the same in the API's image and the worker's,
	// whatever either has installed.
	_ "time/tzdata"

	"github.com/emersion/go-ical"
)

// How an event's times are read and written.
//
// An iCalendar time is one of four things, and each is kept as it is when
// an event is changed: a date (an all-day event), a time in a named zone
// (TZID, the common case), a UTC time ("Z"), or a floating time with no
// zone at all, which means "this wall-clock time wherever you are". The
// model never writes iCalendar: it gives a local time and an IANA zone, or
// a date, and this file writes the property, and the VTIMEZONE a zone
// needs, from those.

// The forms of an iCalendar time.
const (
	icalDate     = "20060102"
	icalLocal    = "20060102T150405"
	icalUTC      = "20060102T150405Z"
	shownDate    = "Mon 2006-01-02"
	shownTime    = "Mon 2006-01-02 15:04"
	shownClock   = "15:04"
	productID    = "-//Soloclef//Nextcloud tools//EN"
	icalDay      = 24 * time.Hour
	zoneFromPast = -1 // years of a new VTIMEZONE before the event
	zoneToFuture = 10 // and after it: a repeating event goes on
)

// when is an event's start and end as read.
type when struct {
	allDay bool
	// start and end are instants; for an all-day event they are midnights
	// in UTC standing for dates, end exclusive as iCalendar keeps it.
	start, end time.Time
	// zone is the TZID the start was written with, "UTC", or "" for a
	// floating time or a date.
	zone string
	// exact is false when the zone is not one this binary knows (a name a
	// Windows client wrote) and its offset was taken from the object's own
	// VTIMEZONE: the time is right for most of the year, not all of it.
	exact bool
}

// loadZone is an IANA zone the model named. "Local" and "" are refused:
// either would be this server's zone, which is nobody's.
func loadZone(name string) (*time.Location, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "local") {
		return nil, errors.New("time_zone must be an IANA time zone such as Africa/Lagos or Europe/London")
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("time_zone %q is not an IANA time zone; give one such as Africa/Lagos or Europe/London", name)
	}
	return loc, nil
}

// zoneIn is the location a TZID names: the zone this binary knows by that
// name, or, for a name it does not know, a fixed offset taken from the
// VTIMEZONE of that name in the calendar (its last STANDARD observance).
func zoneIn(cal *ical.Calendar, tzid string) (*time.Location, bool, error) {
	if loc, err := time.LoadLocation(tzid); err == nil && tzid != "" && !strings.EqualFold(tzid, "local") {
		return loc, true, nil
	}
	for _, child := range cal.Children {
		if child.Name != ical.CompTimezone {
			continue
		}
		if id, _ := child.Props.Text(ical.PropTimezoneID); id != tzid {
			continue
		}
		offset := ""
		for _, observance := range child.Children {
			if prop := observance.Props.Get(ical.PropTimezoneOffsetTo); prop != nil && (offset == "" || observance.Name == ical.CompTimezoneStandard) {
				offset = prop.Value
			}
		}
		if seconds, ok := parseOffset(offset); ok {
			return time.FixedZone(tzid, seconds), false, nil
		}
	}
	return nil, false, fmt.Errorf("the time zone %q of this event is not one this server knows", tzid)
}

// parseOffset reads a UTC offset as iCalendar writes it: +0100, -0530,
// +013000.
func parseOffset(text string) (int, bool) {
	if len(text) != 5 && len(text) != 7 {
		return 0, false
	}
	sign := 1
	switch text[0] {
	case '+':
	case '-':
		sign = -1
	default:
		return 0, false
	}
	hours, errH := strconv.Atoi(text[1:3])
	minutes, errM := strconv.Atoi(text[3:5])
	seconds := 0
	var errS error
	if len(text) == 7 {
		seconds, errS = strconv.Atoi(text[5:7])
	}
	if errH != nil || errM != nil || errS != nil {
		return 0, false
	}
	return sign * (hours*3600 + minutes*60 + seconds), true
}

// readTime reads one time property. floating is the zone a floating time
// is read in.
func readTime(cal *ical.Calendar, prop *ical.Prop, floating *time.Location) (t time.Time, date bool, zone string, exact bool, err error) {
	value := strings.TrimSpace(prop.Value)
	if prop.Params.Get(ical.ParamValue) == string(ical.ValueDate) || len(value) == len(icalDate) {
		t, err = time.ParseInLocation(icalDate, value, time.UTC)
		return t, true, "", true, err
	}
	if strings.HasSuffix(value, "Z") {
		t, err = time.ParseInLocation(icalUTC, value, time.UTC)
		return t, false, "UTC", true, err
	}
	if tzid := prop.Params.Get(ical.PropTimezoneID); tzid != "" {
		loc, known, zerr := zoneIn(cal, tzid)
		if zerr != nil {
			return time.Time{}, false, "", false, zerr
		}
		t, err = time.ParseInLocation(icalLocal, value, loc)
		return t, false, tzid, known, err
	}
	t, err = time.ParseInLocation(icalLocal, value, floating)
	return t, false, "", true, err
}

// readWhen reads an event's start and end. An event with neither an end
// nor a duration lasts no time, or for a date one day (RFC 5545, 3.6.1).
func readWhen(cal *ical.Calendar, event *ical.Component, floating *time.Location) (when, error) {
	startProp := event.Props.Get(ical.PropDateTimeStart)
	if startProp == nil {
		return when{}, errors.New("the event has no start")
	}
	start, date, zone, exact, err := readTime(cal, startProp, floating)
	if err != nil {
		return when{}, err
	}
	w := when{allDay: date, start: start, end: start, zone: zone, exact: exact}
	switch {
	case event.Props.Get(ical.PropDateTimeEnd) != nil:
		end, _, _, _, err := readTime(cal, event.Props.Get(ical.PropDateTimeEnd), floating)
		if err != nil {
			return when{}, err
		}
		w.end = end
	case event.Props.Get(ical.PropDuration) != nil:
		length, err := event.Props.Get(ical.PropDuration).Duration()
		if err != nil {
			return when{}, err
		}
		if date {
			// A day of a date-valued duration is a calendar day.
			w.end = start.AddDate(0, 0, int(length/icalDay))
		} else {
			w.end = start.Add(length)
		}
	case date:
		w.end = start.AddDate(0, 0, 1)
	}
	if w.end.Before(w.start) {
		w.end = w.start
	}
	return w, nil
}

// shown is an event's start and end as a result shows them: dates for an
// all-day event, its last day inclusive; otherwise local times in the
// zone the reader asked for.
func (w when) shown(display *time.Location) (start, end string) {
	if w.allDay {
		last := w.end.AddDate(0, 0, -1)
		if last.Before(w.start) {
			last = w.start
		}
		return w.start.Format(shownDate), last.Format(shownDate)
	}
	return w.start.In(display).Format(shownTime), w.end.In(display).Format(shownTime)
}

// spoken is an event's time as one phrase, for a card: "Tue 2026-11-24
// 10:00–11:00 (Africa/Lagos)", or "Tue 2026-11-24, all day".
func (w when) spoken(display *time.Location) string {
	start, end := w.shown(display)
	if w.allDay {
		if start == end {
			return start + ", all day"
		}
		return start + " to " + end + ", all day"
	}
	if w.start.In(display).Format(icalDate) == w.end.In(display).Format(icalDate) {
		end = w.end.In(display).Format(shownClock)
		return start + "–" + end + " (" + display.String() + ")"
	}
	return start + " to " + end + " (" + display.String() + ")"
}

// parseLocal reads a time the model gave: a local time in loc, written
// 2026-11-24T10:00 or with a space, with or without seconds, or a time
// with an offset, which is the same instant shown in loc.
func parseLocal(text string, loc *time.Location) (time.Time, error) {
	text = strings.TrimSpace(text)
	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t.In(loc), nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, text, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a local time; write it as 2026-11-24T10:00", text)
}

// parseDay reads a date the model gave, 2026-11-24, as UTC midnight.
func parseDay(text string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(text), time.UTC)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date; write it as 2026-11-24", text)
	}
	return t, nil
}

// timeProp writes a time property: a date, a UTC time, or a local time
// with its TZID. like is the form to copy when the time is floating: a
// floating start stays floating when it is moved.
func timeProp(name string, t time.Time, date bool, floating bool) *ical.Prop {
	prop := ical.NewProp(name)
	switch {
	case date:
		prop.Params.Set(ical.ParamValue, string(ical.ValueDate))
		prop.Value = t.Format(icalDate)
	case floating:
		prop.Value = t.Format(icalLocal)
	case t.Location() == time.UTC:
		prop.Value = t.UTC().Format(icalUTC)
	default:
		prop.Params.Set(ical.PropTimezoneID, t.Location().String())
		prop.Value = t.Format(icalLocal)
	}
	return prop
}

// formatOffset writes a UTC offset as iCalendar does.
func formatOffset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	text := fmt.Sprintf("%s%02d%02d", sign, seconds/3600, seconds%3600/60)
	if rest := seconds % 60; rest != 0 {
		text += fmt.Sprintf("%02d", rest)
	}
	return text
}

// vtimezone describes a zone as iCalendar needs it for the years around
// at: each change of offset in the zone's rules, found with ZoneBounds,
// as an observance of its own. Listing the changes, rather than writing a
// yearly rule, is exact for every zone (a rule would have to be guessed
// from the changes), and covers the years an event is likely to be in.
func vtimezone(loc *time.Location, at time.Time) *ical.Component {
	zone := ical.NewComponent(ical.CompTimezone)
	zone.Props.SetText(ical.PropTimezoneID, loc.String())
	from := at.In(loc).AddDate(zoneFromPast, 0, 0)
	to := at.In(loc).AddDate(zoneToFuture, 0, 0)
	observance := func(onset time.Time, before int) {
		name, after := onset.Zone()
		kind := ical.CompTimezoneStandard
		if onset.IsDST() {
			kind = ical.CompTimezoneDaylight
		}
		part := ical.NewComponent(kind)
		start := ical.NewProp(ical.PropDateTimeStart)
		// The onset in the local time in force just before it.
		start.Value = onset.UTC().Add(time.Duration(before) * time.Second).Format(icalLocal)
		part.Props.Set(start)
		fromProp := ical.NewProp(ical.PropTimezoneOffsetFrom)
		fromProp.Value = formatOffset(before)
		part.Props.Set(fromProp)
		toProp := ical.NewProp(ical.PropTimezoneOffsetTo)
		toProp.Value = formatOffset(after)
		part.Props.Set(toProp)
		if name != "" && !strings.HasPrefix(name, "+") && !strings.HasPrefix(name, "-") {
			part.Props.SetText(ical.PropTimezoneName, name)
		}
		zone.Children = append(zone.Children, part)
	}
	// The offset in force at the start of the range, then every change.
	_, first := from.Zone()
	observance(from, first)
	for t := from; t.Before(to); {
		_, end := t.ZoneBounds()
		if end.IsZero() || !end.After(t) {
			break
		}
		_, before := t.Zone()
		observance(end.In(loc), before)
		t = end.In(loc)
	}
	return zone
}

// ensureZone adds a VTIMEZONE for a zone the calendar does not describe
// yet. One it already has is kept as it is: it is what the client that
// made the event wrote, and other clients read it.
func ensureZone(cal *ical.Calendar, t time.Time) {
	loc := t.Location()
	if loc == time.UTC || loc.String() == "" {
		return
	}
	for _, child := range cal.Children {
		if child.Name == ical.CompTimezone {
			if id, _ := child.Props.Text(ical.PropTimezoneID); id == loc.String() {
				return
			}
		}
	}
	// Zones come first in a calendar, as clients write them.
	cal.Children = append([]*ical.Component{vtimezone(loc, t)}, cal.Children...)
}

// decodeCalendar reads an object's iCalendar text.
func decodeCalendar(data string) (*ical.Calendar, error) {
	cal, err := ical.NewDecoder(strings.NewReader(data)).Decode()
	if err != nil {
		return nil, errUnreadable
	}
	return cal, nil
}

// encodeCalendar writes a calendar back as text. A calendar the encoder
// refuses (one a client wrote outside the standard) is refused here too,
// rather than written in part.
func encodeCalendar(cal *ical.Calendar) (string, error) {
	var out bytes.Buffer
	if err := ical.NewEncoder(&out).Encode(cal); err != nil {
		return "", errUnwriteable
	}
	return out.String(), nil
}

// eventsOf is a calendar's VEVENTs: the series (or the one event) first,
// then each occurrence changed on its own. master is nil for an object
// that holds only changed occurrences (an invitation to one of them).
func eventsOf(cal *ical.Calendar) (master *ical.Component, changed []*ical.Component) {
	for _, child := range cal.Children {
		if child.Name != ical.CompEvent {
			continue
		}
		if child.Props.Get(ical.PropRecurrenceID) == nil && master == nil {
			master = child
		} else {
			changed = append(changed, child)
		}
	}
	return master, changed
}

// repeats is whether an event is a series.
func repeats(event *ical.Component) bool {
	return event != nil && (event.Props.Get(ical.PropRecurrenceRule) != nil || event.Props.Get(ical.PropRecurrenceDates) != nil)
}

// textOf is a text property's value unescaped, "" when it is not there.
// It is read as one text, never split at commas: SUMMARY, LOCATION and
// DESCRIPTION are single texts, and a client that left a comma unescaped
// meant a comma.
func textOf(event *ical.Component, name string) string {
	prop := event.Props.Get(name)
	if prop == nil {
		return ""
	}
	var out strings.Builder
	escaped := false
	for _, r := range prop.Value {
		switch {
		case escaped:
			if r == 'n' || r == 'N' {
				out.WriteRune('\n')
			} else {
				out.WriteRune(r)
			}
			escaped = false
		case r == '\\':
			escaped = true
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// setText sets a text property, or removes it for "".
func setText(event *ical.Component, name, value string) {
	// iCalendar text has no escape for a carriage return, and the encoder
	// refuses one: a Windows line ending is a line ending.
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	if value == "" {
		event.Props.Del(name)
		return
	}
	event.Props.SetText(name, value)
}

// touch marks an event as changed now: a new DTSTAMP and LAST-MODIFIED,
// and the next SEQUENCE, which is how other clients and invitees know an
// event they hold is out of date.
func touch(event *ical.Component, now time.Time) {
	event.Props.SetDateTime(ical.PropDateTimeStamp, now.UTC())
	event.Props.SetDateTime(ical.PropLastModified, now.UTC())
	sequence := 0
	if prop := event.Props.Get(ical.PropSequence); prop != nil {
		sequence, _ = prop.Int()
	}
	prop := ical.NewProp(ical.PropSequence)
	prop.Value = strconv.Itoa(sequence + 1)
	event.Props.Set(prop)
}

// occurrenceInstant reads an occurrence id as list_nextcloud_events gave
// it: the RECURRENCE-ID of an expanded occurrence, a UTC time
// (20261124T090000Z) or a date (20261124).
func occurrenceInstant(text string) (time.Time, bool, error) {
	text = strings.TrimSpace(text)
	if t, err := time.ParseInLocation(icalUTC, text, time.UTC); err == nil {
		return t, false, nil
	}
	if t, err := time.ParseInLocation(icalDate, text, time.UTC); err == nil {
		return t, true, nil
	}
	return time.Time{}, false, errors.New("occurrence must be the occurrence exactly as list_nextcloud_events gave it, such as 20261124T090000Z or 20261124")
}

// sameInstant reports whether a RECURRENCE-ID (or EXDATE value) names the
// occurrence at t: dates are compared as dates, times as instants.
func sameInstant(cal *ical.Calendar, prop *ical.Prop, t time.Time, date bool, floating *time.Location) bool {
	got, gotDate, _, _, err := readTime(cal, prop, floating)
	if err != nil || gotDate != date {
		return false
	}
	if date {
		return got.Format(icalDate) == t.Format(icalDate)
	}
	return got.Equal(t)
}

// recurrenceProp writes the RECURRENCE-ID (or EXDATE) of the occurrence at
// t in the form of the series' start, which is how a client matches it to
// the occurrence: a date for a date, a local time in the start's zone, a
// UTC time, or a floating time.
func recurrenceProp(cal *ical.Calendar, name string, master *ical.Component, t time.Time, floating *time.Location) (*ical.Prop, error) {
	start := master.Props.Get(ical.PropDateTimeStart)
	_, date, zone, exact, err := readTime(cal, start, floating)
	if err != nil {
		return nil, err
	}
	switch {
	case date:
		return timeProp(name, t, true, false), nil
	case zone == "UTC":
		return timeProp(name, t.UTC(), false, false), nil
	case zone == "":
		return timeProp(name, t.In(floating), false, true), nil
	case !exact:
		// The occurrence could be written an hour off, and would then
		// change nothing, or the wrong occurrence.
		return nil, errors.New("this series is in a time zone this server does not know, so one occurrence of it cannot be changed here; the user can change it in Nextcloud")
	}
	loc, _, _ := zoneIn(cal, zone)
	prop := timeProp(name, t.In(loc), false, false)
	// The zone's own name as the event wrote it.
	prop.Params.Set(ical.PropTimezoneID, zone)
	return prop, nil
}

// copyForOccurrence is a series' event as one occurrence of it: every
// property but the ones that make it a series, at the occurrence's own
// time, with its RECURRENCE-ID. Alarms are copied too.
func copyForOccurrence(cal *ical.Calendar, master *ical.Component, at time.Time, date bool, floating *time.Location) (*ical.Component, error) {
	w, err := readWhen(cal, master, floating)
	if err != nil {
		return nil, err
	}
	occurrence := ical.NewComponent(ical.CompEvent)
	for name, props := range master.Props {
		switch name {
		case ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, ical.PropDateTimeStart, ical.PropDateTimeEnd, ical.PropDuration:
			continue
		}
		occurrence.Props[name] = append([]ical.Prop(nil), props...)
	}
	for _, child := range master.Children {
		copied := *child
		occurrence.Children = append(occurrence.Children, &copied)
	}
	id, err := recurrenceProp(cal, ical.PropRecurrenceID, master, at, floating)
	if err != nil {
		return nil, err
	}
	occurrence.Props.Set(id)
	// The occurrence's start is its RECURRENCE-ID's time, in the same form.
	start := *id
	start.Name = ical.PropDateTimeStart
	start.Params = cloneParams(id.Params)
	occurrence.Props.Set(&start)
	length := w.end.Sub(w.start)
	var end *ical.Prop
	switch {
	case date:
		days := int(length / icalDay)
		end = timeProp(ical.PropDateTimeEnd, at.AddDate(0, 0, max(days, 1)), true, false)
	default:
		endAt, _, _, _, err := readTime(cal, &start, floating)
		if err != nil {
			return nil, err
		}
		end = &ical.Prop{Name: ical.PropDateTimeEnd, Params: cloneParams(start.Params)}
		endAt = endAt.Add(length)
		switch {
		case strings.HasSuffix(start.Value, "Z"):
			end.Value = endAt.UTC().Format(icalUTC)
		default:
			end.Value = endAt.Format(icalLocal)
		}
	}
	occurrence.Props.Set(end)
	cal.Children = append(cal.Children, occurrence)
	return occurrence, nil
}

func cloneParams(params ical.Params) ical.Params {
	out := ical.Params{}
	for name, values := range params {
		out[name] = append([]string(nil), values...)
	}
	return out
}

// findOccurrence is the event of a calendar that is the occurrence at t
// changed on its own, or nil.
func findOccurrence(cal *ical.Calendar, changed []*ical.Component, t time.Time, date bool, floating *time.Location) *ical.Component {
	for _, event := range changed {
		if prop := event.Props.Get(ical.PropRecurrenceID); prop != nil && sameInstant(cal, prop, t, date, floating) {
			return event
		}
	}
	return nil
}

// removeComponent takes one component out of a calendar.
func removeComponent(cal *ical.Calendar, gone *ical.Component) {
	kept := cal.Children[:0]
	for _, child := range cal.Children {
		if child != gone {
			kept = append(kept, child)
		}
	}
	cal.Children = kept
}

// newCalendar is an empty calendar object as this product writes one.
func newCalendar() *ical.Calendar {
	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropProductID, productID)
	cal.Props.SetText(ical.PropVersion, "2.0")
	cal.Props.SetText(ical.PropCalendarScale, "GREGORIAN")
	return cal
}
