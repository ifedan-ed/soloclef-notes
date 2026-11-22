package nextcloudtools

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// repeatWords says how a series repeats the way a person says it: "Every
// Friday", "Every 2 weeks on Mon and Wed", "Monthly on the 3rd Tuesday",
// "Daily, 10 times". It is for the approval card (Change), which the website
// and the phone app draw alike, so the wording lives here once.
//
// It phrases the rules people make with a calendar app. A rule with a part
// it does not phrase (BYHOUR, BYWEEKNO, BYYEARDAY, an hourly frequency, a
// BYSETPOS beside several days) is shown as the rule itself: a wrong
// sentence on a card that asks for approval is worse than an exact rule.
//
// start is the series' first start in its own zone: a rule that names no
// day repeats on start's day. allDay is whether it is a date. display is
// the zone an UNTIL time is shown in.
func repeatWords(rule string, start time.Time, allDay bool, display *time.Location) string {
	parts := map[string]string{}
	for _, part := range strings.Split(strings.TrimSpace(rule), ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok || value == "" {
			return rule
		}
		key = strings.ToUpper(key)
		if _, twice := parts[key]; twice {
			return rule
		}
		parts[key] = strings.ToUpper(value)
	}
	for key := range parts {
		switch key {
		case "FREQ", "INTERVAL", "COUNT", "UNTIL", "BYDAY", "BYMONTHDAY", "BYMONTH", "BYSETPOS", "WKST":
		default:
			return rule
		}
	}
	interval := 1
	if text, has := parts["INTERVAL"]; has {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 {
			return rule
		}
		interval = n
	}
	days, ok := byDays(parts["BYDAY"])
	if !ok {
		return rule
	}
	if position, has := parts["BYSETPOS"]; has {
		// "The 3rd of these weekdays" is the 3rd Tuesday only when there is
		// one weekday.
		n, err := strconv.Atoi(position)
		if err != nil || len(days) != 1 || days[0].nth != 0 || n == 0 || n < -5 || n > 5 {
			return rule
		}
		days[0].nth = n
	}
	monthDays, ok := numbers(parts["BYMONTHDAY"], -31, 31)
	if !ok {
		return rule
	}
	months, ok := numbers(parts["BYMONTH"], 1, 12)
	if !ok {
		return rule
	}

	var phrase string
	switch parts["FREQ"] {
	case "DAILY":
		if len(monthDays) > 0 || len(months) > 0 || hasNth(days) {
			return rule
		}
		phrase = every(interval, "Daily", "day", "days")
		if len(days) > 0 {
			if weekdaysOnly(days) && interval == 1 {
				phrase = "Every weekday"
			} else {
				phrase += " on " + dayList(days, true)
			}
		}
	case "WEEKLY":
		if len(monthDays) > 0 || len(months) > 0 || hasNth(days) {
			return rule
		}
		if len(days) == 0 {
			days = []weekday{{day: start.Weekday()}}
		}
		switch {
		case interval == 1 && weekdaysOnly(days):
			phrase = "Every weekday"
		case interval == 1 && len(days) == 1:
			phrase = "Every " + days[0].day.String()
		case interval == 1:
			phrase = "Weekly on " + dayList(days, true)
		default:
			phrase = "Every " + strconv.Itoa(interval) + " weeks on " + dayList(days, len(days) > 1)
		}
	case "MONTHLY":
		if len(months) > 0 {
			return rule
		}
		on, ok := monthlyOn(days, monthDays, start)
		if !ok {
			return rule
		}
		phrase = every(interval, "Monthly", "month", "months") + " on " + on
	case "YEARLY":
		if len(months) > 1 {
			return rule
		}
		month := start.Month()
		if len(months) == 1 {
			month = time.Month(months[0])
		}
		var on string
		switch {
		case len(days) == 0 && len(monthDays) <= 1:
			day := start.Day()
			if len(monthDays) == 1 {
				if monthDays[0] < 0 {
					return rule
				}
				day = monthDays[0]
			}
			on = strconv.Itoa(day) + " " + month.String()
		case len(monthDays) == 0 && len(days) == 1 && days[0].nth != 0:
			on = "the " + nthWord(days[0].nth) + " " + days[0].day.String() + " of " + month.String()
		default:
			return rule
		}
		phrase = every(interval, "Yearly", "year", "years") + " on " + on
	default:
		return rule
	}

	if count, has := parts["COUNT"]; has {
		n, err := strconv.Atoi(count)
		if err != nil || n < 1 {
			return rule
		}
		if n == 1 {
			phrase += ", once"
		} else {
			phrase += ", " + count + " times"
		}
	}
	if until, has := parts["UNTIL"]; has {
		last, ok := untilText(until, allDay, display)
		if !ok {
			return rule
		}
		phrase += ", until " + last
	}
	return phrase
}

// weekday is one BYDAY entry: a day, and for a monthly or yearly rule which
// one of the month (3 for the 3rd, -1 for the last; 0 for every).
type weekday struct {
	day time.Weekday
	nth int
}

var dayCodes = map[string]time.Weekday{
	"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday,
	"TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday,
}

// byDays reads BYDAY: "MO,WE", "3TU", "-1FR".
func byDays(text string) ([]weekday, bool) {
	if text == "" {
		return nil, true
	}
	var out []weekday
	for _, entry := range strings.Split(text, ",") {
		if len(entry) < 2 {
			return nil, false
		}
		day, known := dayCodes[entry[len(entry)-2:]]
		if !known {
			return nil, false
		}
		nth := 0
		if prefix := entry[:len(entry)-2]; prefix != "" {
			n, err := strconv.Atoi(strings.TrimPrefix(prefix, "+"))
			if err != nil || n == 0 || n < -5 || n > 5 {
				return nil, false
			}
			nth = n
		}
		out = append(out, weekday{day: day, nth: nth})
	}
	// In the week's order, Monday first, as a calendar shows them.
	slices.SortFunc(out, func(a, b weekday) int { return (int(a.day)+6)%7 - (int(b.day)+6)%7 })
	return out, true
}

// numbers reads a list of whole numbers within a range, zero excluded.
func numbers(text string, lowest, highest int) ([]int, bool) {
	if text == "" {
		return nil, true
	}
	var out []int
	for _, entry := range strings.Split(text, ",") {
		n, err := strconv.Atoi(strings.TrimPrefix(entry, "+"))
		if err != nil || n == 0 || n < lowest || n > highest {
			return nil, false
		}
		out = append(out, n)
	}
	slices.Sort(out)
	return out, true
}

func hasNth(days []weekday) bool {
	return slices.ContainsFunc(days, func(d weekday) bool { return d.nth != 0 })
}

// weekdaysOnly is Monday to Friday, each once.
func weekdaysOnly(days []weekday) bool {
	if len(days) != 5 {
		return false
	}
	for index, d := range days {
		if d.day != time.Weekday(index+1) {
			return false
		}
	}
	return true
}

// dayList is "Mon and Wed", or one day in full: "Friday".
func dayList(days []weekday, short bool) string {
	names := make([]string, len(days))
	for index, d := range days {
		names[index] = d.day.String()
		if short {
			names[index] = names[index][:3]
		}
	}
	return andList(names)
}

func andList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// every is "Daily", or "Every 3 days".
func every(interval int, once, one, many string) string {
	if interval == 1 {
		return once
	}
	return "Every " + strconv.Itoa(interval) + " " + many
}

// monthlyOn is what a monthly rule falls on: "the 15th", "the last day",
// "the 3rd Tuesday", or start's day of the month.
func monthlyOn(days []weekday, monthDays []int, start time.Time) (string, bool) {
	switch {
	case len(days) == 0 && len(monthDays) == 0:
		return "the " + ordinal(start.Day()), true
	case len(days) == 0:
		words := make([]string, len(monthDays))
		for index, n := range monthDays {
			switch {
			case n == -1:
				words[index] = "last day"
			case n < 0:
				return "", false
			default:
				words[index] = ordinal(n)
			}
		}
		return "the " + andList(words), true
	case len(monthDays) == 0 && len(days) == 1 && days[0].nth != 0:
		return "the " + nthWord(days[0].nth) + " " + days[0].day.String(), true
	}
	return "", false
}

// nthWord is which one of the month: "3rd", "last", "2nd last".
func nthWord(n int) string {
	switch {
	case n == -1:
		return "last"
	case n < 0:
		return ordinal(-n) + " last"
	}
	return ordinal(n)
}

// ordinal is 1st, 2nd, 3rd, 4th, 11th, 21st.
func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

// untilText is an UNTIL as a person reads it: the date, or for a timed
// series the date in the reader's zone.
func untilText(value string, allDay bool, display *time.Location) (string, bool) {
	if t, err := time.ParseInLocation(icalDate, value, time.UTC); err == nil {
		return t.Format(shownDate), true
	}
	if t, err := time.ParseInLocation(icalUTC, value, time.UTC); err == nil {
		if allDay {
			return t.UTC().Format(shownDate), true
		}
		return t.In(display).Format(shownDate), true
	}
	return "", false
}
