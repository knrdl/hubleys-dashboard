package calendar

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	winFrom = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	winTo   = time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
)

func parse(t *testing.T, ics string) []Entry {
	t.Helper()
	entries, err := Parse(strings.NewReader(ics), winFrom, winTo)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return entries
}

func dtstarts(entries []Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.DTStart
	}
	return out
}

func TestParseBasicEvent(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:123\r\n" +
		"DTSTART:20240115T090000Z\r\n" +
		"DTEND:20240115T100000Z\r\n" +
		"SUMMARY:Team sync\\, weekly\r\n" +
		"LOCATION:Room 4\\; floor 2\r\n" +
		"DESCRIPTION:Line1\\nLine2 \\\\ backslash\r\n" +
		"URL:https://example.com/event\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	e := entries[0]
	if e.DTStart != "2024-01-15T09:00:00Z" {
		t.Errorf("dtstart = %q", e.DTStart)
	}
	if e.DTEnd != "2024-01-15T10:00:00Z" {
		t.Errorf("dtend = %q", e.DTEnd)
	}
	if e.Summary != "Team sync, weekly" {
		t.Errorf("summary = %q", e.Summary)
	}
	if e.Location != "Room 4; floor 2" {
		t.Errorf("location = %q", e.Location)
	}
	if e.Description != "Line1\nLine2 \\ backslash" {
		t.Errorf("description = %q", e.Description)
	}
	if e.URL != "https://example.com/event" {
		t.Errorf("url = %q", e.URL)
	}
}

func TestParseFoldedLineAndQuotedParam(t *testing.T) {
	ics := "BEGIN:VCALENDAR\n" +
		"BEGIN:VEVENT\n" +
		"DTSTART:20240115T090000Z\n" +
		"DTEND:20240115T100000Z\n" +
		"SUMMARY:A summary that is fol\n ded across lines\n" +
		"DESCRIPTION;ALTREP=\"http://example.com/a:b\":quoted param value\n" +
		"END:VEVENT\n" +
		"END:VCALENDAR\n"
	entries := parse(t, ics)
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	if entries[0].Summary != "A summary that is folded across lines" {
		t.Errorf("summary = %q", entries[0].Summary)
	}
	if entries[0].Description != "quoted param value" {
		t.Errorf("description = %q", entries[0].Description)
	}
}

func TestParseAllDayEvent(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20240115\r\n" +
		"DTEND;VALUE=DATE:20240116\r\n" +
		"SUMMARY:Holiday\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20240120\r\n" +
		"SUMMARY:Single all-day\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}
	if entries[0].DTStart != "2024-01-15" || entries[0].DTEnd != "2024-01-16" {
		t.Errorf("entry0 = %q..%q", entries[0].DTStart, entries[0].DTEnd)
	}
	// all-day event without DTEND lasts one day
	if entries[1].DTStart != "2024-01-20" || entries[1].DTEnd != "2024-01-21" {
		t.Errorf("entry1 = %q..%q", entries[1].DTStart, entries[1].DTEnd)
	}
}

func TestParseDateTimeForms(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240115T090000\r\n" + // floating
		"DTEND:20240115T100000\r\n" +
		"SUMMARY:floating\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;TZID=Europe/Berlin:20240115T090000\r\n" +
		"DTEND;TZID=Europe/Berlin:20240115T100000\r\n" +
		"SUMMARY:berlin\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;TZID=\"America/New_York\":20240115T090000\r\n" +
		"DTEND;TZID=\"America/New_York\":20240115T100000\r\n" +
		"SUMMARY:newyork\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3", len(entries))
	}
	if entries[0].DTStart != "2024-01-15T09:00:00" || entries[0].DTEnd != "2024-01-15T10:00:00" {
		t.Errorf("floating = %q..%q", entries[0].DTStart, entries[0].DTEnd)
	}
	if entries[1].DTStart != "2024-01-15T09:00:00+01:00" || entries[1].DTEnd != "2024-01-15T10:00:00+01:00" {
		t.Errorf("berlin = %q..%q", entries[1].DTStart, entries[1].DTEnd)
	}
	if entries[2].DTStart != "2024-01-15T09:00:00-05:00" {
		t.Errorf("newyork = %q", entries[2].DTStart)
	}
}

func TestParseDurationInsteadOfDtEnd(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240115T090000Z\r\n" +
		"DURATION:PT1H30M\r\n" +
		"SUMMARY:timed\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	if entries[0].DTEnd != "2024-01-15T10:30:00Z" {
		t.Errorf("dtend = %q", entries[0].DTEnd)
	}
}

func TestWindowFiltering(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240615T090000Z\r\n" +
		"DTEND:20240615T100000Z\r\n" +
		"SUMMARY:outside window\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20231220T090000Z\r\n" +
		"DTEND:20240105T100000Z\r\n" +
		"SUMMARY:spans window start\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	if len(entries) != 1 || entries[0].Summary != "spans window start" {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestRRuleDailyCount(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240110T080000Z\r\n" +
		"DTEND:20240110T090000Z\r\n" +
		"RRULE:FREQ=DAILY;COUNT=5\r\n" +
		"SUMMARY:standup\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	want := []string{
		"2024-01-10T08:00:00Z", "2024-01-11T08:00:00Z", "2024-01-12T08:00:00Z",
		"2024-01-13T08:00:00Z", "2024-01-14T08:00:00Z",
	}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
	if entries[0].DTEnd != "2024-01-10T09:00:00Z" {
		t.Errorf("dtend = %q", entries[0].DTEnd)
	}
}

func TestRRuleWeeklyByDay(t *testing.T) {
	// DTSTART is Monday 2024-01-01; recur Mondays and Wednesdays
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240101T090000Z\r\n" +
		"DTEND:20240101T093000Z\r\n" +
		"RRULE:FREQ=WEEKLY;BYDAY=MO,WE\r\n" +
		"SUMMARY:mw\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	got := dtstarts(entries)
	// Mondays Jan: 1,8,15,22,29; Wed: 3,10,17,24,31; Feb Mon: 5,12,19,26; Feb Wed: 7,14,21,28
	if len(got) != 18 {
		t.Fatalf("got %d occurrences, want 18: %v", len(got), got)
	}
	if got[0] != "2024-01-01T09:00:00Z" || got[len(got)-1] != "2024-02-28T09:00:00Z" {
		t.Errorf("first=%q last=%q", got[0], got[len(got)-1])
	}
	for _, d := range got {
		ts, err := time.Parse("2006-01-02T15:04:05Z", d)
		if err != nil {
			t.Fatalf("bad dtstart %q", d)
		}
		if ts.Weekday() != time.Monday && ts.Weekday() != time.Wednesday {
			t.Errorf("occurrence %q is not Mon/Wed", d)
		}
	}
}

func TestRRuleMonthlyLastFriday(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240126T120000Z\r\n" +
		"DTEND:20240126T130000Z\r\n" +
		"RRULE:FREQ=MONTHLY;BYDAY=-1FR\r\n" +
		"SUMMARY:last friday\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	want := []string{"2024-01-26T12:00:00Z", "2024-02-23T12:00:00Z"}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
}

func TestRRuleMonthlyBySetPos(t *testing.T) {
	// last weekday of the month
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240101T090000Z\r\n" +
		"DTEND:20240101T100000Z\r\n" +
		"RRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1\r\n" +
		"SUMMARY:last weekday\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	want := []string{"2024-01-31T09:00:00Z", "2024-02-29T09:00:00Z"}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
}

func TestRRuleUntil(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240101T090000Z\r\n" +
		"DTEND:20240101T100000Z\r\n" +
		"RRULE:FREQ=DAILY;UNTIL=20240105T000000Z\r\n" +
		"SUMMARY:until\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	want := []string{
		"2024-01-01T09:00:00Z", "2024-01-02T09:00:00Z",
		"2024-01-03T09:00:00Z", "2024-01-04T09:00:00Z",
	}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
}

func TestRRuleExDate(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240110T080000Z\r\n" +
		"DTEND:20240110T090000Z\r\n" +
		"RRULE:FREQ=DAILY;COUNT=5\r\n" +
		"EXDATE:20240112T080000Z\r\n" +
		"SUMMARY:standup\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	want := []string{
		"2024-01-10T08:00:00Z", "2024-01-11T08:00:00Z",
		"2024-01-13T08:00:00Z", "2024-01-14T08:00:00Z",
	}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
}

func TestRDate(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240105T100000Z\r\n" +
		"DTEND:20240105T110000Z\r\n" +
		"RDATE:20240120T100000Z,20240122T100000Z\r\n" +
		"SUMMARY:extra dates\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	want := []string{
		"2024-01-05T10:00:00Z", "2024-01-20T10:00:00Z", "2024-01-22T10:00:00Z",
	}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
}

func TestRRuleHourlyInterval(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240110T080000Z\r\n" +
		"DTEND:20240110T083000Z\r\n" +
		"RRULE:FREQ=HOURLY;INTERVAL=6;COUNT=4\r\n" +
		"SUMMARY:hourly\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	want := []string{
		"2024-01-10T08:00:00Z", "2024-01-10T14:00:00Z",
		"2024-01-10T20:00:00Z", "2024-01-11T02:00:00Z",
	}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
}

func TestRRuleYearly(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240115T120000Z\r\n" +
		"DTEND:20240115T130000Z\r\n" +
		"RRULE:FREQ=YEARLY;COUNT=3\r\n" +
		"SUMMARY:yearly\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	// COUNT=3 expands 2024/2025/2026, but the window only covers 2024
	want := []string{"2024-01-15T12:00:00Z"}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
}

func TestRRuleAllDayRecurring(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20240110\r\n" +
		"RRULE:FREQ=DAILY;COUNT=3\r\n" +
		"SUMMARY:allday series\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	want := []string{"2024-01-10", "2024-01-11", "2024-01-12"}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
	for i, e := range entries {
		wantEnd := time.Date(2024, 1, 10+i, 0, 0, 0, 0, time.UTC).Add(24 * time.Hour).Format("2006-01-02")
		if e.DTEnd != wantEnd {
			t.Errorf("entry %d dtend = %q, want %q", i, e.DTEnd, wantEnd)
		}
	}
}

func TestSorting(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240120T090000Z\r\n" +
		"DTEND:20240120T100000Z\r\n" +
		"SUMMARY:b\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240110T090000Z\r\n" +
		"DTEND:20240110T100000Z\r\n" +
		"SUMMARY:a\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	if len(entries) != 2 || entries[0].Summary != "a" || entries[1].Summary != "b" {
		t.Fatalf("entries not sorted: %+v", entries)
	}
}

func TestParseEmptyAndGarbage(t *testing.T) {
	if entries := parse(t, ""); len(entries) != 0 {
		t.Fatalf("empty input: got %v", entries)
	}
	if entries := parse(t, "not a calendar at all\r\n: :::\r\n"); len(entries) != 0 {
		t.Fatalf("garbage input: got %v", entries)
	}
}

func TestRealisticFeed(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"PRODID:-//Google Inc//Google Calendar 70.9054//EN\r\n" +
		"VERSION:2.0\r\n" +
		"BEGIN:VTIMEZONE\r\n" +
		"TZID:Europe/Berlin\r\n" +
		"BEGIN:DAYLIGHT\r\n" +
		"TZOFFSETFROM:+0100\r\n" +
		"TZOFFSETTO:+0200\r\n" +
		"END:DAYLIGHT\r\n" +
		"END:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;TZID=Europe/Berlin:20240108T100000\r\n" +
		"DTEND;TZID=Europe/Berlin:20240108T110000\r\n" +
		"RRULE:FREQ=WEEKLY;BYDAY=MO;UNTIL=20240129T235959Z\r\n" +
		"EXDATE;TZID=Europe/Berlin:20240115T100000\r\n" +
		"SUMMARY:Weekly meeting\r\n" +
		"DESCRIPTION:Discuss the roadmap\\, bring coffee\r\n" +
		"LOCATION:Berlin office\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20240214\r\n" +
		"SUMMARY:Valentine's Day\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	want := []string{
		"2024-01-08T10:00:00+01:00", // Mon Jan 8
		// Mon Jan 15 excluded via EXDATE
		"2024-01-22T10:00:00+01:00", // Mon Jan 22
		"2024-01-29T10:00:00+01:00", // Mon Jan 29, still within UNTIL=20240129T235959Z
		"2024-02-14",                // all-day
	}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
	if entries[0].DTEnd != "2024-01-08T11:00:00+01:00" {
		t.Errorf("dtend = %q", entries[0].DTEnd)
	}
	if entries[0].Description != "Discuss the roadmap, bring coffee" {
		t.Errorf("description = %q", entries[0].Description)
	}
	if entries[3].DTEnd != "2024-02-15" {
		t.Errorf("all-day dtend = %q", entries[3].DTEnd)
	}
}

func TestListUpcomingWindow(t *testing.T) {
	// fixed "now": 2024-06-15 10:30 UTC → window is 2024-06-14 00:00 UTC
	// through end of 2024-07-16 (31 days ahead), like the old app
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20240613T090000Z\r\nDTEND:20240613T100000Z\r\nSUMMARY:before\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20240614T090000Z\r\nDTEND:20240614T100000Z\r\nSUMMARY:yesterday\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20240615T120000Z\r\nDTEND:20240615T130000Z\r\nSUMMARY:today\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20240716T230000Z\r\nDTEND:20240717T000000Z\r\nSUMMARY:last-day\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20240717T010000Z\r\nDTEND:20240717T020000Z\r\nSUMMARY:beyond\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20240601T090000Z\r\nDTEND:20240720T090000Z\r\nSUMMARY:spanning\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART;VALUE=DATE:20240716\r\nSUMMARY:allday-last\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20240614T090000Z\r\nDTEND:20240614T093000Z\r\nRRULE:FREQ=WEEKLY;COUNT=6\r\nSUMMARY:weekly\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	now := time.Date(2024, 6, 15, 10, 30, 0, 0, time.UTC)
	entries, err := ListUpcoming(strings.NewReader(ics), now)
	if err != nil {
		t.Fatalf("ListUpcoming: %v", err)
	}
	want := []string{
		"2024-06-01T09:00:00Z", // spanning
		"2024-06-14T09:00:00Z", // yesterday
		"2024-06-14T09:00:00Z", // weekly #1
		"2024-06-15T12:00:00Z", // today
		"2024-06-21T09:00:00Z",
		"2024-06-28T09:00:00Z",
		"2024-07-05T09:00:00Z",
		"2024-07-12T09:00:00Z",
		"2024-07-16",           // all-day on the last day
		"2024-07-16T23:00:00Z", // last-day evening
	}
	got := dtstarts(entries)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("dtstarts = %v, want %v", got, want)
	}
	summaries := map[string]bool{}
	for _, e := range entries {
		summaries[e.Summary] = true
	}
	for _, excluded := range []string{"before", "beyond"} {
		if summaries[excluded] {
			t.Errorf("entry %q should be outside the window", excluded)
		}
	}
	// all-day event on the last day gets dtend = next day
	for _, e := range entries {
		if e.Summary == "allday-last" && (e.DTStart != "2024-07-16" || e.DTEnd != "2024-07-17") {
			t.Errorf("allday-last = %q..%q", e.DTStart, e.DTEnd)
		}
	}
}

func TestVTimezoneIgnored(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VTIMEZONE\r\n" +
		"TZID:Custom/Zone\r\n" +
		"BEGIN:STANDARD\r\n" +
		"DTSTART:19701101T020000\r\n" +
		"END:STANDARD\r\n" +
		"END:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;TZID=Custom/Zone:20240115T090000\r\n" +
		"DTEND:20240115T100000\r\n" +
		"SUMMARY:unknown tz falls back to floating\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	if entries[0].DTStart != "2024-01-15T09:00:00" {
		t.Errorf("dtstart = %q, want floating", entries[0].DTStart)
	}
}

func TestRRuleIntervalOverflowNoPanic(t *testing.T) {
	// security regression: an INTERVAL that overflows time.Duration when
	// multiplied by the frequency unit made step wrap to zero and the
	// % step expansion panic — killing the whole process from a fetch
	// goroutine. INTERVAL is now capped at parse time (maxRRuleInterval);
	// the invalid rule is ignored and the event degrades to its master
	// DTSTART (parseRRule errors are skipped, parser.go buildEvent).
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:123\r\n" +
		"DTSTART:20240101T100000Z\r\n" +
		"RRULE:FREQ=SECONDLY;INTERVAL=36028797018963968;BYDAY=MO\r\n" +
		"SUMMARY:hostile interval\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics) // must not panic
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1 (master event only)", len(entries))
	}
	if entries[0].DTStart != "2024-01-01T10:00:00Z" {
		t.Errorf("dtstart = %q, want master DTSTART", entries[0].DTStart)
	}

	// boundary: the cap itself is accepted and expand must not panic
	// (exercises the % step paths with the largest allowed step).
	ics = "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:123\r\n" +
		"DTSTART:20240101T100000Z\r\n" +
		"RRULE:FREQ=SECONDLY;INTERVAL=" + strconv.Itoa(maxRRuleInterval) + ";BYDAY=MO\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	parse(t, ics) // must not panic
}

func TestParseEntryCap(t *testing.T) {
	// security regression: hostile rules could expand to millions of
	// entries (CPU/memory DoS). Parse output is capped at
	// maxEntriesPerFeed and expansion stops early at the cap instead of
	// truncating after the fact.

	// sub-daily rule without COUNT: expansion stops at the cap.
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART:20240115T000000Z\r\n" +
		"RRULE:FREQ=SECONDLY\r\n" +
		"SUMMARY:endless\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries := parse(t, ics)
	if len(entries) != maxEntriesPerFeed {
		t.Fatalf("got %d entries, want cap %d", len(entries), maxEntriesPerFeed)
	}

	// RDATE flood: explicit dates are capped too.
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTART:20240110T090000Z\r\n")
	base := time.Date(2024, 1, 10, 9, 0, 0, 0, time.UTC)
	for i := 1; i <= 1500; i++ {
		b.WriteString("RDATE:" + base.Add(time.Duration(i)*time.Second).Format("20060102T150405Z") + "\r\n")
	}
	b.WriteString("END:VEVENT\r\nEND:VCALENDAR\r\n")
	if entries := parse(t, b.String()); len(entries) != maxEntriesPerFeed {
		t.Fatalf("rdate flood: got %d entries, want cap %d", len(entries), maxEntriesPerFeed)
	}

	// multiple events: reaching the cap stops further events expanding.
	ics = "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20240115T000000Z\r\nRRULE:FREQ=SECONDLY\r\nSUMMARY:first\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20240116T000000Z\r\nRRULE:FREQ=SECONDLY\r\nSUMMARY:second\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	entries = parse(t, ics)
	if len(entries) != maxEntriesPerFeed {
		t.Fatalf("multi-event: got %d entries, want cap %d", len(entries), maxEntriesPerFeed)
	}
	for _, e := range entries {
		if e.Summary != "first" {
			t.Fatalf("multi-event: later event was expanded anyway: %q", e.Summary)
		}
	}
}

func TestParseComponentNestingDepthCap(t *testing.T) {
	// security regression: deeply nested BEGIN lines overflowed the
	// recursive collectEvents walk (fatal stack overflow, process death).
	// Nesting is now capped at parse time (maxComponentDepth).
	wrap := func(depth int) string {
		var b strings.Builder
		b.WriteString("BEGIN:VCALENDAR\r\n")
		for i := 0; i < depth; i++ {
			b.WriteString("BEGIN:X\r\n")
		}
		b.WriteString("BEGIN:VEVENT\r\nDTSTART:20240115T090000Z\r\nSUMMARY:deep\r\nEND:VEVENT\r\n")
		for i := 0; i < depth; i++ {
			b.WriteString("END:X\r\n")
		}
		b.WriteString("END:VCALENDAR\r\n")
		return b.String()
	}

	// within the cap: parses, event found through the nesting
	// (VCALENDAR + VEVENT add two levels on top of the wrappers).
	entries := parse(t, wrap(maxComponentDepth-2))
	if len(entries) != 1 {
		t.Fatalf("within cap: got %d entries, want 1", len(entries))
	}

	// over the cap: parse error, no panic
	if _, err := Parse(strings.NewReader(wrap(maxComponentDepth+10)), winFrom, winTo); err == nil {
		t.Fatal("over cap: expected nesting error, got nil")
	}
}
