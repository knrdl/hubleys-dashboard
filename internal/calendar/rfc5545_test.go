package calendar

import (
	"strings"
	"testing"
	"time"
)

// TestRFC5545Examples transcribes the RRULE examples from RFC 5545
// section 3.8.5.3 (https://www.rfc-editor.org/rfc/rfc5545.txt), where the
// RFC states the exact recurrence set each rule produces ("==> ...").
// All examples use TZID=America/New_York at 09:00 local, so the expected
// values also pin down DST offset handling (EDT -04:00 / EST -05:00).

var nyLoc = func() *time.Location {
	l, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return l
}()

// nyf renders a wall-clock time in America/New_York the way Parse formats it.
func nyf(ymdhm string) string {
	t, err := time.ParseInLocation("2006-01-02 15:04", ymdhm, nyLoc)
	if err != nil {
		panic(err)
	}
	return t.Format("2006-01-02T15:04:05Z07:00")
}

// nyDays lists every day in [from, to] at 09:00 New York time.
func nyDays(from, to string) []string {
	f, _ := time.Parse("2006-01-02", from)
	e, _ := time.Parse("2006-01-02", to)
	var out []string
	for d := f; !d.After(e); d = d.AddDate(0, 0, 1) {
		out = append(out, nyf(d.Format("2006-01-02")+" 09:00"))
	}
	return out
}

// nyStep lists every step-th day in [from, to] at 09:00 New York time.
func nyStep(from, to string, step int) []string {
	f, _ := time.Parse("2006-01-02", from)
	e, _ := time.Parse("2006-01-02", to)
	var out []string
	for d := f; !d.After(e); d = d.AddDate(0, 0, step) {
		out = append(out, nyf(d.Format("2006-01-02")+" 09:00"))
	}
	return out
}

// nyList lists the given days at 09:00 New York time.
func nyList(ymd ...string) []string {
	var out []string
	for _, d := range ymd {
		out = append(out, nyf(d+" 09:00"))
	}
	return out
}

// nyTimes lists the given wall-clock times on day ymd.
func nyTimes(ymd string, times ...string) []string {
	var out []string
	for _, tm := range times {
		out = append(out, nyf(ymd+" "+tm))
	}
	return out
}

type rfcCase struct {
	name    string
	dtstart string // full DTSTART property line
	extra   string // additional VEVENT property lines
	from    string // window start (UTC date)
	to      string // window end (UTC date)
	want    []string
}

func TestRFC5545RRuleExamples(t *testing.T) {
	const dt = "DTSTART;TZID=America/New_York:19970902T090000"

	// want for "Every day in January, for 3 years": Jan 1-31 of 1998..2000
	jan3years := []string{}
	for y := 1998; y <= 2000; y++ {
		for d := 1; d <= 31; d++ {
			jan3years = append(jan3years, nyf(time.Date(y, 1, d, 9, 0, 0, 0, nyLoc).Format("2006-01-02")+" 09:00"))
		}
	}
	// want for "Weekly until December 24, 1997": Tuesdays Sep 2 .. Dec 23
	weeklyUntil := []string{}
	for d := time.Date(1997, 9, 2, 0, 0, 0, 0, time.UTC); !d.After(time.Date(1997, 12, 23, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 7) {
		weeklyUntil = append(weeklyUntil, nyf(d.Format("2006-01-02")+" 09:00"))
	}
	// want for "Every 20 minutes from 9:00 AM to 4:40 PM every day" on one day
	byhour := []string{}
	for h := 9; h <= 16; h++ {
		for _, m := range []int{0, 20, 40} {
			byhour = append(byhour, nyf("1997-09-02 "+time.Date(0, 1, 1, h, m, 0, 0, time.UTC).Format("15:04")))
		}
	}

	cases := []rfcCase{
		{
			name: "daily-count-10", dtstart: dt,
			extra: "RRULE:FREQ=DAILY;COUNT=10",
			from:  "1997-01-01", to: "1998-06-01",
			want: nyDays("1997-09-02", "1997-09-11"),
		},
		{
			name: "daily-until-dec24", dtstart: dt,
			extra: "RRULE:FREQ=DAILY;UNTIL=19971224T000000Z",
			from:  "1997-01-01", to: "1998-06-01",
			want: nyDays("1997-09-02", "1997-12-23"),
		},
		{
			name: "daily-interval2-forever", dtstart: dt,
			extra: "RRULE:FREQ=DAILY;INTERVAL=2",
			from:  "1997-09-01", to: "1997-10-01",
			want: nyStep("1997-09-02", "1997-09-30", 2),
		},
		{
			name: "daily-interval10-count5", dtstart: dt,
			extra: "RRULE:FREQ=DAILY;INTERVAL=10;COUNT=5",
			from:  "1997-01-01", to: "1998-06-01",
			want: nyList("1997-09-02", "1997-09-12", "1997-09-22", "1997-10-02", "1997-10-12"),
		},
		{
			name:    "yearly-january-3years-yearly-freq",
			dtstart: "DTSTART;TZID=America/New_York:19980101T090000",
			extra:   "RRULE:FREQ=YEARLY;UNTIL=20000131T140000Z;BYMONTH=1;BYDAY=SU,MO,TU,WE,TH,FR,SA",
			from:    "1997-01-01", to: "2001-01-01",
			want: jan3years,
		},
		{
			name:    "yearly-january-3years-daily-freq",
			dtstart: "DTSTART;TZID=America/New_York:19980101T090000",
			extra:   "RRULE:FREQ=DAILY;UNTIL=20000131T140000Z;BYMONTH=1",
			from:    "1997-01-01", to: "2001-01-01",
			want: jan3years,
		},
		{
			name: "weekly-count-10", dtstart: dt,
			extra: "RRULE:FREQ=WEEKLY;COUNT=10",
			from:  "1997-01-01", to: "1998-06-01",
			want: nyList("1997-09-02", "1997-09-09", "1997-09-16", "1997-09-23", "1997-09-30",
				"1997-10-07", "1997-10-14", "1997-10-21", "1997-10-28", "1997-11-04"),
		},
		{
			name: "weekly-until-dec24", dtstart: dt,
			extra: "RRULE:FREQ=WEEKLY;UNTIL=19971224T000000Z",
			from:  "1997-01-01", to: "1998-06-01",
			want: weeklyUntil,
		},
		{
			name: "weekly-interval2-wkst-su", dtstart: dt,
			extra: "RRULE:FREQ=WEEKLY;INTERVAL=2;WKST=SU",
			from:  "1997-09-01", to: "1997-11-01",
			want: nyList("1997-09-02", "1997-09-16", "1997-09-30", "1997-10-14", "1997-10-28"),
		},
		{
			name: "weekly-tu-th-count10", dtstart: dt,
			extra: "RRULE:FREQ=WEEKLY;COUNT=10;WKST=SU;BYDAY=TU,TH",
			from:  "1997-01-01", to: "1998-06-01",
			want: nyList("1997-09-02", "1997-09-04", "1997-09-09", "1997-09-11", "1997-09-16",
				"1997-09-18", "1997-09-23", "1997-09-25", "1997-09-30", "1997-10-02"),
		},
		{
			name:    "weekly-interval2-mo-we-fr-until",
			dtstart: "DTSTART;TZID=America/New_York:19970901T090000",
			extra:   "RRULE:FREQ=WEEKLY;INTERVAL=2;UNTIL=19971224T000000Z;WKST=SU;BYDAY=MO,WE,FR",
			from:    "1997-01-01", to: "1998-06-01",
			want: nyList("1997-09-01", "1997-09-03", "1997-09-05", "1997-09-15", "1997-09-17", "1997-09-19", "1997-09-29",
				"1997-10-01", "1997-10-03", "1997-10-13", "1997-10-15", "1997-10-17", "1997-10-27", "1997-10-29", "1997-10-31",
				"1997-11-10", "1997-11-12", "1997-11-14", "1997-11-24", "1997-11-26", "1997-11-28",
				"1997-12-08", "1997-12-10", "1997-12-12", "1997-12-22"),
		},
		{
			name: "weekly-interval2-tu-th-count8", dtstart: dt,
			extra: "RRULE:FREQ=WEEKLY;INTERVAL=2;COUNT=8;WKST=SU;BYDAY=TU,TH",
			from:  "1997-01-01", to: "1998-06-01",
			want: nyList("1997-09-02", "1997-09-04", "1997-09-16", "1997-09-18", "1997-09-30", "1997-10-02", "1997-10-14", "1997-10-16"),
		},
		{
			name:    "monthly-1fr-count10",
			dtstart: "DTSTART;TZID=America/New_York:19970905T090000",
			extra:   "RRULE:FREQ=MONTHLY;COUNT=10;BYDAY=1FR",
			from:    "1997-01-01", to: "1999-01-01",
			want: nyList("1997-09-05", "1997-10-03", "1997-11-07", "1997-12-05",
				"1998-01-02", "1998-02-06", "1998-03-06", "1998-04-03", "1998-05-01", "1998-06-05"),
		},
		{
			name:    "monthly-1fr-until",
			dtstart: "DTSTART;TZID=America/New_York:19970905T090000",
			extra:   "RRULE:FREQ=MONTHLY;UNTIL=19971224T000000Z;BYDAY=1FR",
			from:    "1997-01-01", to: "1998-06-01",
			want: nyList("1997-09-05", "1997-10-03", "1997-11-07", "1997-12-05"),
		},
		{
			name:    "monthly-interval2-1su--1su-count10",
			dtstart: "DTSTART;TZID=America/New_York:19970907T090000",
			extra:   "RRULE:FREQ=MONTHLY;INTERVAL=2;COUNT=10;BYDAY=1SU,-1SU",
			from:    "1997-01-01", to: "1999-01-01",
			want: nyList("1997-09-07", "1997-09-28", "1997-11-02", "1997-11-30",
				"1998-01-04", "1998-01-25", "1998-03-01", "1998-03-29", "1998-05-03", "1998-05-31"),
		},
		{
			name:    "monthly--2mo-count6",
			dtstart: "DTSTART;TZID=America/New_York:19970922T090000",
			extra:   "RRULE:FREQ=MONTHLY;COUNT=6;BYDAY=-2MO",
			from:    "1997-01-01", to: "1999-01-01",
			want: nyList("1997-09-22", "1997-10-20", "1997-11-17", "1997-12-22", "1998-01-19", "1998-02-16"),
		},
		{
			name:    "monthly-bymonthday--3",
			dtstart: "DTSTART;TZID=America/New_York:19970928T090000",
			extra:   "RRULE:FREQ=MONTHLY;BYMONTHDAY=-3",
			from:    "1997-09-01", to: "1997-12-01",
			want: nyList("1997-09-28", "1997-10-29", "1997-11-28"),
		},
		{
			name: "monthly-bymonthday-2-15-count10", dtstart: dt,
			extra: "RRULE:FREQ=MONTHLY;COUNT=10;BYMONTHDAY=2,15",
			from:  "1997-01-01", to: "1999-01-01",
			want: nyList("1997-09-02", "1997-09-15", "1997-10-02", "1997-10-15",
				"1997-11-02", "1997-11-15", "1997-12-02", "1997-12-15", "1998-01-02", "1998-01-15"),
		},
		{
			name:    "monthly-bymonthday-1--1-count10",
			dtstart: "DTSTART;TZID=America/New_York:19970930T090000",
			extra:   "RRULE:FREQ=MONTHLY;COUNT=10;BYMONTHDAY=1,-1",
			from:    "1997-01-01", to: "1999-01-01",
			want: nyList("1997-09-30", "1997-10-01", "1997-10-31", "1997-11-01", "1997-11-30",
				"1997-12-01", "1997-12-31", "1998-01-01", "1998-01-31", "1998-02-01"),
		},
		{
			name:    "monthly-interval18-bymonthday-10-15-count10",
			dtstart: "DTSTART;TZID=America/New_York:19970910T090000",
			extra:   "RRULE:FREQ=MONTHLY;INTERVAL=18;COUNT=10;BYMONTHDAY=10,11,12,13,14,15",
			from:    "1997-01-01", to: "2000-01-01",
			want: nyList("1997-09-10", "1997-09-11", "1997-09-12", "1997-09-13", "1997-09-14", "1997-09-15",
				"1999-03-10", "1999-03-11", "1999-03-12", "1999-03-13"),
		},
		{
			name: "monthly-interval2-byday-tu", dtstart: dt,
			extra: "RRULE:FREQ=MONTHLY;INTERVAL=2;BYDAY=TU",
			from:  "1997-09-01", to: "1997-12-01",
			want: nyList("1997-09-02", "1997-09-09", "1997-09-16", "1997-09-23", "1997-09-30", "1997-11-04", "1997-11-11", "1997-11-18", "1997-11-25"),
		},
		{
			name:    "yearly-bymonth-6-7-count10",
			dtstart: "DTSTART;TZID=America/New_York:19970610T090000",
			extra:   "RRULE:FREQ=YEARLY;COUNT=10;BYMONTH=6,7",
			from:    "1997-01-01", to: "2002-01-01",
			want: func() []string {
				var out []string
				for y := 1997; y <= 2001; y++ {
					out = append(out, nyf(time.Date(y, 6, 10, 9, 0, 0, 0, nyLoc).Format("2006-01-02")+" 09:00"),
						nyf(time.Date(y, 7, 10, 9, 0, 0, 0, nyLoc).Format("2006-01-02")+" 09:00"))
				}
				return out
			}(),
		},
		{
			name:    "yearly-interval2-bymonth-1-2-3-count10",
			dtstart: "DTSTART;TZID=America/New_York:19970310T090000",
			extra:   "RRULE:FREQ=YEARLY;INTERVAL=2;COUNT=10;BYMONTH=1,2,3",
			from:    "1997-01-01", to: "2004-01-01",
			want: func() []string {
				out := []string{nyf("1997-03-10 09:00")}
				for _, y := range []int{1999, 2001, 2003} {
					for m := 1; m <= 3; m++ {
						out = append(out, nyf(time.Date(y, time.Month(m), 10, 9, 0, 0, 0, nyLoc).Format("2006-01-02")+" 09:00"))
					}
				}
				return out
			}(),
		},
		{
			name:    "yearly-interval3-byyearday-count10",
			dtstart: "DTSTART;TZID=America/New_York:19970101T090000",
			extra:   "RRULE:FREQ=YEARLY;INTERVAL=3;COUNT=10;BYYEARDAY=1,100,200",
			from:    "1997-01-01", to: "2007-01-01",
			want: nyList("1997-01-01", "1997-04-10", "1997-07-19",
				"2000-01-01", "2000-04-09", "2000-07-18",
				"2003-01-01", "2003-04-10", "2003-07-19",
				"2006-01-01"),
		},
		{
			name:    "yearly-20th-monday",
			dtstart: "DTSTART;TZID=America/New_York:19970519T090000",
			extra:   "RRULE:FREQ=YEARLY;BYDAY=20MO",
			from:    "1997-01-01", to: "2000-01-01",
			want: nyList("1997-05-19", "1998-05-18", "1999-05-17"),
		},
		{
			name:    "yearly-week20-monday",
			dtstart: "DTSTART;TZID=America/New_York:19970512T090000",
			extra:   "RRULE:FREQ=YEARLY;BYWEEKNO=20;BYDAY=MO",
			from:    "1997-01-01", to: "2000-01-01",
			want: nyList("1997-05-12", "1998-05-11", "1999-05-17"),
		},
		{
			name: "yearly-march-thursdays", dtstart: "DTSTART;TZID=America/New_York:19970313T090000",
			extra: "RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=TH",
			from:  "1997-01-01", to: "1998-01-01",
			want: nyList("1997-03-13", "1997-03-20", "1997-03-27"),
		},
		{
			name: "yearly-summer-thursdays", dtstart: "DTSTART;TZID=America/New_York:19970605T090000",
			extra: "RRULE:FREQ=YEARLY;BYDAY=TH;BYMONTH=6,7,8",
			from:  "1997-01-01", to: "1998-01-01",
			want: nyList("1997-06-05", "1997-06-12", "1997-06-19", "1997-06-26",
				"1997-07-03", "1997-07-10", "1997-07-17", "1997-07-24", "1997-07-31",
				"1997-08-07", "1997-08-14", "1997-08-21", "1997-08-28"),
		},
		{
			name: "monthly-friday-13th-with-exdate", dtstart: dt,
			extra: "EXDATE;TZID=America/New_York:19970902T090000\r\n" +
				"RRULE:FREQ=MONTHLY;BYDAY=FR;BYMONTHDAY=13",
			from: "1998-01-01", to: "1999-01-01",
			want: nyList("1998-02-13", "1998-03-13", "1998-11-13"),
		},
		{
			name:    "monthly-first-sat-after-first-sun",
			dtstart: "DTSTART;TZID=America/New_York:19970913T090000",
			extra:   "RRULE:FREQ=MONTHLY;BYDAY=SA;BYMONTHDAY=7,8,9,10,11,12,13",
			from:    "1997-09-01", to: "1997-11-01",
			want: nyList("1997-09-13", "1997-10-11"),
		},
		{
			name:    "yearly-election-day",
			dtstart: "DTSTART;TZID=America/New_York:19961105T090000",
			extra:   "RRULE:FREQ=YEARLY;INTERVAL=4;BYMONTH=11;BYDAY=TU;BYMONTHDAY=2,3,4,5,6,7,8",
			from:    "1996-01-01", to: "2005-01-01",
			want: nyList("1996-11-05", "2000-11-07", "2004-11-02"),
		},
		{
			name:    "monthly-bysetpos-3",
			dtstart: "DTSTART;TZID=America/New_York:19970904T090000",
			extra:   "RRULE:FREQ=MONTHLY;COUNT=3;BYDAY=TU,WE,TH;BYSETPOS=3",
			from:    "1997-01-01", to: "1998-06-01",
			want: nyList("1997-09-04", "1997-10-07", "1997-11-06"),
		},
		{
			name:    "monthly-bysetpos--2",
			dtstart: "DTSTART;TZID=America/New_York:19970929T090000",
			extra:   "RRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-2",
			from:    "1997-09-01", to: "1997-11-01",
			want: nyList("1997-09-29", "1997-10-30"),
		},
		{
			name: "minutely-interval15-count6", dtstart: dt,
			extra: "RRULE:FREQ=MINUTELY;INTERVAL=15;COUNT=6",
			from:  "1997-09-02", to: "1997-09-03",
			want: nyTimes("1997-09-02", "09:00", "09:15", "09:30", "09:45", "10:00", "10:15"),
		},
		{
			name: "minutely-interval90-count4", dtstart: dt,
			extra: "RRULE:FREQ=MINUTELY;INTERVAL=90;COUNT=4",
			from:  "1997-09-02", to: "1997-09-03",
			want: nyTimes("1997-09-02", "09:00", "10:30", "12:00", "13:30"),
		},
		{
			name: "daily-byhour-byminute", dtstart: dt,
			extra: "RRULE:FREQ=DAILY;BYHOUR=9,10,11,12,13,14,15,16;BYMINUTE=0,20,40",
			from:  "1997-09-02", to: "1997-09-03",
			want: byhour,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			from, err := time.Parse("2006-01-02", tc.from)
			if err != nil {
				t.Fatal(err)
			}
			to, err := time.Parse("2006-01-02", tc.to)
			if err != nil {
				t.Fatal(err)
			}
			ics := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\n" +
				tc.dtstart + "\r\n" +
				tc.extra + "\r\n" +
				"SUMMARY:rfc-example\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
			entries, err := Parse(strings.NewReader(ics), from, to)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			got := dtstarts(entries)
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("got:  %v\nwant: %v", got, tc.want)
			}
		})
	}
}
