package calendar

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestRRuleCorpus runs the vendored RRULE corpus (testdata/rrule_corpus.tsv)
// with expected occurrence lists taken from the rrule-go test suite
// (github.com/teambition/rrule-go, MIT), which itself follows RFC 5545 and
// python-dateutil. Each case is wrapped in a minimal VCALENDAR/VEVENT and
// expanded through Parse; the window spans dtstart-1d .. last-want+1d.
func TestRRuleCorpus(t *testing.T) {
	data, err := os.ReadFile("testdata/rrule_corpus.tsv")
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	lines := strings.Split(string(data), "\n")
	run := 0
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 4 {
			t.Fatalf("bad corpus line %q", line)
		}
		name, dtstart, rrule, wantCSV := cols[0], cols[1], cols[2], cols[3]
		run++
		t.Run(name, func(t *testing.T) {
			start, err := time.Parse("20060102T150405Z", dtstart)
			if err != nil {
				t.Fatalf("bad dtstart %q: %v", dtstart, err)
			}
			from := start.AddDate(0, 0, -1)
			to := start.AddDate(0, 0, 1)
			var want []string
			for _, w := range strings.Split(wantCSV, ",") {
				if w == "" {
					continue
				}
				wt, err := time.Parse("20060102T150405Z", w)
				if err != nil {
					t.Fatalf("bad want %q: %v", w, err)
				}
				want = append(want, wt.Format("2006-01-02T15:04:05Z"))
				if wt.After(to) {
					to = wt.AddDate(0, 0, 1)
				}
			}
			ics := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\n" +
				"DTSTART:" + dtstart + "\r\n" +
				"DTEND:" + start.Add(time.Hour).Format("20060102T150405Z") + "\r\n" +
				"RRULE:" + rrule + "\r\n" +
				"SUMMARY:corpus\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
			entries, err := Parse(strings.NewReader(ics), from, to)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			got := dtstarts(entries)
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("rrules=%s dtstart=%s\n got: %v\nwant: %v", rrule, dtstart, got, want)
			}
		})
	}
	if run == 0 {
		t.Fatal("no corpus cases found")
	}
	t.Logf("ran %d corpus cases", run)
}
