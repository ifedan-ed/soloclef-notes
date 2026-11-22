package nextcloudtools

import (
	"testing"
	"time"
)

func TestARuleIsSaidAsAPersonSaysIt(t *testing.T) {
	lagos, _ := time.LoadLocation("Africa/Lagos")
	// A Friday, 8 January 2027, 16:00 in Lagos.
	friday := time.Date(2027, 1, 8, 16, 0, 0, 0, lagos)
	for rule, want := range map[string]string{
		"FREQ=WEEKLY;BYDAY=FR":                        "Every Friday",
		"FREQ=WEEKLY":                                 "Every Friday",
		"FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE":          "Every 2 weeks on Mon and Wed",
		"FREQ=WEEKLY;INTERVAL=2":                      "Every 2 weeks on Friday",
		"FREQ=WEEKLY;BYDAY=WE,MO,FR;WKST=MO":          "Weekly on Mon, Wed and Fri",
		"FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR":            "Every weekday",
		"FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR":             "Every weekday",
		"FREQ=DAILY;COUNT=10":                         "Daily, 10 times",
		"FREQ=DAILY;INTERVAL=3;COUNT=1":               "Every 3 days, once",
		"FREQ=MONTHLY;BYDAY=3TU":                      "Monthly on the 3rd Tuesday",
		"FREQ=MONTHLY;BYDAY=TU;BYSETPOS=3":            "Monthly on the 3rd Tuesday",
		"FREQ=MONTHLY;BYDAY=-1FR":                     "Monthly on the last Friday",
		"FREQ=MONTHLY;BYDAY=-2MO":                     "Monthly on the 2nd last Monday",
		"FREQ=MONTHLY;BYMONTHDAY=1,15":                "Monthly on the 1st and 15th",
		"FREQ=MONTHLY;BYMONTHDAY=-1":                  "Monthly on the last day",
		"FREQ=MONTHLY":                                "Monthly on the 8th",
		"FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=22":       "Every 3 months on the 22nd",
		"FREQ=YEARLY":                                 "Yearly on 8 January",
		"FREQ=YEARLY;BYMONTH=3;BYMONTHDAY=12":         "Yearly on 12 March",
		"FREQ=YEARLY;BYMONTH=11;BYDAY=4TH":            "Yearly on the 4th Thursday of November",
		"FREQ=YEARLY;INTERVAL=2":                      "Every 2 years on 8 January",
		"FREQ=WEEKLY;BYDAY=FR;UNTIL=20270326T150000Z": "Every Friday, until Fri 2027-03-26",
		"freq=weekly;byday=fr":                        "Every Friday",
		// Parts it does not phrase: the rule itself.
		"FREQ=HOURLY;INTERVAL=2":               "FREQ=HOURLY;INTERVAL=2",
		"FREQ=DAILY;BYHOUR=9,17":               "FREQ=DAILY;BYHOUR=9,17",
		"FREQ=YEARLY;BYWEEKNO=20":              "FREQ=YEARLY;BYWEEKNO=20",
		"FREQ=MONTHLY;BYDAY=MO,TU;BYSETPOS=1":  "FREQ=MONTHLY;BYDAY=MO,TU;BYSETPOS=1",
		"FREQ=MONTHLY;BYDAY=3TU;BYMONTHDAY=13": "FREQ=MONTHLY;BYDAY=3TU;BYMONTHDAY=13",
		"FREQ=WEEKLY;BYDAY=XX":                 "FREQ=WEEKLY;BYDAY=XX",
		"FREQ=WEEKLY;INTERVAL=0":               "FREQ=WEEKLY;INTERVAL=0",
		"FREQ=WEEKLY;FREQ=DAILY":               "FREQ=WEEKLY;FREQ=DAILY",
		"garbage":                              "garbage",
	} {
		if got := repeatWords(rule, friday, false, lagos); got != want {
			t.Errorf("%s: %q, want %q", rule, got, want)
		}
	}
	// A timed UNTIL is a date in the reader's zone; an all-day one is the date.
	if got := repeatWords("FREQ=DAILY;UNTIL=20270326T230000Z", friday, false, lagos); got != "Daily, until Sat 2027-03-27" {
		t.Errorf("until in Lagos: %q", got)
	}
	if got := repeatWords("FREQ=DAILY;UNTIL=20270326", friday, true, lagos); got != "Daily, until Fri 2027-03-26" {
		t.Errorf("all-day until: %q", got)
	}
	for n, want := range map[int]string{1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd", 31: "31st"} {
		if got := ordinal(n); got != want {
			t.Errorf("ordinal %d: %s", n, got)
		}
	}
}
