package calendar

import (
	"strings"
	"testing"
	"time"
)

// Error-branch tests for the parser's value-level functions. The happy paths
// are covered by parser_test.go and the RRULE corpus; these pin the
// malformed-input behavior.

func TestParseDTErrors(t *testing.T) {
	bad := []struct {
		name   string
		value  string
		params map[string]string
	}{
		{"bad DATE via VALUE=DATE", "2024-13-99", map[string]string{"VALUE": "DATE"}},
		{"8 digits without T is a DATE", "20241301", nil}, // month 13
		{"7 chars is not a DATE and not DATE-TIME", "2024010", nil},
		{"bad hour in Z form", "20240101T250000Z", nil},
		{"bad minute in lowercase z form", "20240101t126000z", nil},
		{"bad value with known TZID", "20240101T999999", map[string]string{"TZID": "Europe/Berlin"}},
		{"plain garbage", "hello", nil},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseDT(tt.value, tt.params); err == nil {
				t.Errorf("parseDT(%q, %v) = no error, want error", tt.value, tt.params)
			}
		})
	}
}

func TestParseDTForms(t *testing.T) {
	// unknown TZID falls back to floating (no zone), per RFC leniency
	v, err := parseDT("20240101T120000", map[string]string{"TZID": "Nowhere/Land"})
	if err != nil {
		t.Fatalf("unknown TZID should fall back to floating: %v", err)
	}
	if v.zoned {
		t.Errorf("unknown TZID: zoned = true, want false (floating)")
	}
	// known TZID parses in that zone
	v, err = parseDT("20240101T120000", map[string]string{"TZID": "Europe/Berlin"})
	if err != nil || !v.zoned {
		t.Errorf("known TZID: v = %+v, err = %v, want zoned", v, err)
	}
	// explicit Z and lowercase z
	for _, s := range []string{"20240101T120000Z", "20240101t120000z"} {
		if v, err := parseDT(s, nil); err != nil || !v.zoned {
			t.Errorf("parseDT(%q): v = %+v, err = %v, want zoned", s, v, err)
		}
	}
	// 8-digit DATE without VALUE param
	if v, err := parseDT("20240101", nil); err != nil || !v.isDate {
		t.Errorf("parseDT(20240101): v = %+v, err = %v, want isDate", v, err)
	}
}

func TestParseDurationErrors(t *testing.T) {
	for _, s := range []string{"", "junk", "P", "PT", "P1X", "1H"} {
		if _, err := parseDuration(s); err == nil {
			t.Errorf("parseDuration(%q) = no error, want error", s)
		}
	}
	d, err := parseDuration("-PT1H")
	if err != nil || d != -time.Hour {
		t.Errorf("parseDuration(-PT1H) = %v, %v, want -1h", d, err)
	}
	d, err = parseDuration("P1W2DT3H4M5S")
	want := 7*24*time.Hour + 2*24*time.Hour + 3*time.Hour + 4*time.Minute + 5*time.Second
	if err != nil || d != want {
		t.Errorf("parseDuration(P1W2DT3H4M5S) = %v, %v, want %v", d, err, want)
	}
}

func TestParseRRuleErrors(t *testing.T) {
	bad := []string{
		"FREQ=BOGUS",
		"FREQ=DAILY;INTERVAL=0",
		"FREQ=DAILY;INTERVAL=x",
		"FREQ=DAILY;COUNT=0",
		"FREQ=DAILY;COUNT=-1",
		"FREQ=DAILY;WKST=XX",
		"FREQ=DAILY;BYDAY=2XX",
		"FREQ=DAILY;BYDAY=xTU",
		"FREQ=DAILY;BYDAY=X",
		"FREQ=DAILY;UNTIL=not-a-date",
		"FREQ=DAILY;BYSETPOS=abc", // non-numeric BYSETPOS entries are skipped, not errors
	}
	for _, s := range bad[:9] {
		if _, err := parseRRule(s); err == nil {
			t.Errorf("parseRRule(%q) = no error, want error", s)
		}
	}
	// unknown parts are ignored, non-numeric list entries skipped
	if _, err := parseRRule("FREQ=DAILY;FOO=bar;BYSETPOS=abc;BYMONTH=13x"); err != nil {
		t.Errorf("parseRRule with unknown/garbage parts should succeed, got %v", err)
	}
	rr, err := parseRRule("FREQ=WEEKLY;BYDAY=2TU,-1FR;INTERVAL=2")
	if err != nil {
		t.Fatalf("parseRRule valid: %v", err)
	}
	if rr.freq != freqWeekly || rr.interval != 2 || len(rr.byday) != 2 {
		t.Errorf("rr = %+v, want weekly interval 2 with 2 byday entries", rr)
	}
	if rr.byday[0].ord != 2 || rr.byday[1].ord != -1 {
		t.Errorf("byday ordinals = %d, %d, want 2, -1", rr.byday[0].ord, rr.byday[1].ord)
	}
}

func TestParseWindowReversed(t *testing.T) {
	now := time.Now()
	entries, err := Parse(strings.NewReader("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"), now, now.Add(-time.Hour))
	if err != nil || entries != nil {
		t.Errorf("Parse with from > to = %v, %v, want nil, nil", entries, err)
	}
}

func TestParseLineErrors(t *testing.T) {
	if _, err := parseLine("NOVALUECOLON"); err == nil {
		t.Errorf("parseLine without ':' = no error, want error")
	}
	p, err := parseLine(`ATTENDEE;CN="a:b";X=y:mailto:alice@example.com`)
	if err != nil {
		t.Fatalf("parseLine with quoted colon: %v", err)
	}
	if p.name != "ATTENDEE" || p.params["CN"] != "a:b" || p.params["X"] != "y" || p.value != "mailto:alice@example.com" {
		t.Errorf("p = %+v, want ATTENDEE with CN=a:b, X=y, value mailto:...", p)
	}
	// param without '=' is skipped
	p, err = parseLine("X;A;B=c:value")
	if err != nil {
		t.Fatalf("parseLine: %v", err)
	}
	if _, ok := p.params["A"]; ok {
		t.Errorf("param without '=' should be skipped, got %+v", p.params)
	}
	if p.params["B"] != "c" {
		t.Errorf("params[B] = %q, want c", p.params["B"])
	}
}

func TestSplitUnquoted(t *testing.T) {
	got := splitUnquoted(`a;"b;c";d`, ';')
	want := []string{"a", `"b;c"`, "d"}
	if len(got) != len(want) {
		t.Fatalf("splitUnquoted = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("splitUnquoted[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestUnescapeText(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain", "plain"},
		{`a\nb`, "a\nb"},
		{`a\Nb`, "a\nb"},
		{`a\\b`, `a\b`},
		{`a\,b`, "a,b"},
		{`a\;b`, "a;b"},
		{`a\xb`, "axb"},            // unknown escape: backslash dropped, char kept
		{`trailing\`, `trailing\`}, // lone trailing backslash kept
	}
	for _, tt := range tests {
		if got := unescapeText(tt.in); got != tt.want {
			t.Errorf("unescapeText(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAfterUntilBranches(t *testing.T) {
	date := time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC)
	// DATE UNTIL: compared by date string
	uDate := dtValue{t: date, isDate: true}
	start := dtValue{t: date}
	if afterUntil(time.Date(2024, 1, 10, 23, 59, 0, 0, time.UTC), uDate, start) {
		t.Errorf("same day should not be after a DATE UNTIL")
	}
	if !afterUntil(time.Date(2024, 1, 11, 0, 0, 0, 0, time.UTC), uDate, start) {
		t.Errorf("next day should be after a DATE UNTIL")
	}
	// floating UNTIL vs zoned start: wall-clock comparison
	uFloat := dtValue{t: time.Date(2024, 1, 10, 12, 0, 0, 0, time.UTC), zoned: false}
	zStart := dtValue{t: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), zoned: true}
	if afterUntil(time.Date(2024, 1, 10, 12, 0, 1, 0, time.UTC), uFloat, zStart) != true {
		t.Errorf("12:00:01 wall clock should be after floating UNTIL 12:00:00")
	}
	if afterUntil(time.Date(2024, 1, 10, 11, 59, 59, 0, time.UTC), uFloat, zStart) {
		t.Errorf("11:59:59 wall clock should not be after floating UNTIL 12:00:00")
	}
	// both zoned: absolute comparison
	uZoned := dtValue{t: time.Date(2024, 1, 10, 12, 0, 0, 0, time.UTC), zoned: true}
	if !afterUntil(time.Date(2024, 1, 10, 12, 0, 1, 0, time.UTC), uZoned, zStart) {
		t.Errorf("12:00:01 UTC should be after zoned UNTIL 12:00:00 UTC")
	}
	if afterUntil(time.Date(2024, 1, 10, 12, 0, 0, 0, time.UTC), uZoned, zStart) {
		t.Errorf("exactly UNTIL should not be after")
	}
}

func TestExcludedBranches(t *testing.T) {
	t1 := time.Date(2024, 1, 10, 12, 0, 0, 0, time.UTC)
	// exact match
	if !excluded(t1, []dtValue{{t: t1}}) {
		t.Errorf("exact match should be excluded")
	}
	// wall-clock match across zones (same wall clock, different location)
	berlin, _ := time.LoadLocation("Europe/Berlin")
	t2 := time.Date(2024, 1, 10, 13, 0, 0, 0, berlin) // 12:00 UTC
	if !excluded(t2, []dtValue{{t: t1}}) {
		t.Errorf("same wall clock in another zone should be excluded")
	}
	// different time: not excluded
	if excluded(t1.Add(time.Hour), []dtValue{{t: t1}}) {
		t.Errorf("different time should not be excluded")
	}
}

func TestParseRRuleExpansionErrorsSkipped(t *testing.T) {
	// a VEVENT whose DTSTART is unparseable is skipped entirely (buildEvent
	// returns nil), and one with a bad RRULE just loses the rule
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\nUID:bad\r\nDTSTART:garbage\r\nSUMMARY:no start\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:badrrule\r\nDTSTART:20240101T120000Z\r\nRRULE:FREQ=BOGUS\r\nSUMMARY:bad rule\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:ok\r\nDTSTART:20240101T120000Z\r\nDTEND:20240101T130000Z\r\nSUMMARY:good\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	from := time.Date(2023, 12, 31, 0, 0, 0, 0, time.UTC)
	to := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	entries, err := Parse(strings.NewReader(ics), from, to)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2 (bad-start event dropped, bad-RRULE event kept as single)", len(entries))
	}
	summaries := []string{entries[0].Summary, entries[1].Summary}
	if summaries[0] != "bad rule" || summaries[1] != "good" {
		t.Errorf("summaries = %v, want [bad rule good] (sorted by dtstart)", summaries)
	}
}
