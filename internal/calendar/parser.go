// Package calendar parses iCalendar (RFC 5545) feeds and expands recurring
// events into the flat entry shape consumed by the dashboard client.
package calendar

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	// the server image is built FROM scratch, so embed the IANA database
	// to resolve TZID parameters
	_ "time/tzdata"
)

// Entry is a single event occurrence in the shape the old dashboard app
// expects (see hubleys-dashboard CalendarEntry). Dates and timestamps are
// ISO-8601 strings — "2006-01-02" for all-day events, otherwise
// "2006-01-02T15:04:05" (floating), "...Z" (UTC) or "...+01:00" (TZID) —
// because the client converts them to local date formats itself.
type Entry struct {
	DTStart     string
	DTEnd       string
	Summary     string
	Location    string
	Description string
	URL         string
}

// Parse reads iCalendar (RFC 5545) data and returns one Entry per event
// occurrence overlapping [from, to]. Events with an RRULE are expanded into
// concrete occurrences; EXDATE and RDATE are honored. Entries are sorted by
// start, end and summary.
func Parse(r io.Reader, from, to time.Time) ([]Entry, error) {
	if from.After(to) {
		return nil, nil
	}
	root, err := parseComponents(r)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, ev := range collectEvents(root) {
		entries = append(entries, ev.occurrences(from, to)...)
		if len(entries) >= maxEntriesPerFeed {
			entries = entries[:maxEntriesPerFeed]
			break
		}
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		return cmp.Or(
			cmp.Compare(a.DTStart, b.DTStart),
			cmp.Compare(a.DTEnd, b.DTEnd),
			cmp.Compare(a.Summary, b.Summary),
		)
	})
	return entries, nil
}

// ListUpcoming parses iCalendar data and returns all events overlapping the
// dashboard's query window: from yesterday through 31 days ahead, the same
// range the old app used (hubleys-dashboard queryCalendar). The window is
// date-based in UTC like the old app's toISOString() dates — yesterday is
// included because of timezone shifts, and the last day is included whole.
func ListUpcoming(r io.Reader, now time.Time) ([]Entry, error) {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	from := day.AddDate(0, 0, -1) // yesterday 00:00 UTC
	to := day.AddDate(0, 0, 32)   // end of the day 31 days ahead
	return Parse(r, from, to)
}

// --- content lines (RFC 5545 §3.1) ---

type property struct {
	name   string // upper-cased
	params map[string]string
	value  string
}

type component struct {
	name     string // upper-cased
	props    []property
	children []*component
}

func (c *component) prop(name string) *property {
	for i := range c.props {
		if c.props[i].name == name {
			return &c.props[i]
		}
	}
	return nil
}

func (c *component) propsNamed(name string) []property {
	var out []property
	for _, p := range c.props {
		if p.name == name {
			out = append(out, p)
		}
	}
	return out
}

// parseComponents reads the unfolded content lines into a component tree.
// Malformed lines are skipped; only I/O errors are returned.
func parseComponents(r io.Reader) (*component, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	root := &component{name: "ROOT"}
	stack := []*component{root}
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			// folded continuation of the previous line
			top := stack[len(stack)-1]
			if n := len(top.props); n > 0 {
				top.props[n-1].value += line[1:]
			}
			continue
		}
		p, err := parseLine(line)
		if err != nil {
			continue
		}
		switch p.name {
		case "BEGIN":
			if len(stack)-1 >= maxComponentDepth {
				return nil, fmt.Errorf("component nesting deeper than %d", maxComponentDepth)
			}
			child := &component{name: strings.ToUpper(strings.TrimSpace(p.value))}
			top := stack[len(stack)-1]
			top.children = append(top.children, child)
			stack = append(stack, child)
		case "END":
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		default:
			top := stack[len(stack)-1]
			top.props = append(top.props, p)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return root, nil
}

// parseLine splits a content line into name, parameters and value. The
// value separator is the first ':' outside a quoted parameter value.
func parseLine(line string) (property, error) {
	idx := -1
	inQuote := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuote = !inQuote
		case ':':
			if !inQuote {
				idx = i
			}
		}
		if idx >= 0 {
			break
		}
	}
	if idx < 0 {
		return property{}, fmt.Errorf("no value separator in line %q", line)
	}
	head := splitUnquoted(line[:idx], ';')
	p := property{name: strings.ToUpper(head[0]), params: map[string]string{}, value: line[idx+1:]}
	for _, part := range head[1:] {
		kv := splitUnquoted(part, '=')
		if len(kv) != 2 {
			continue
		}
		p.params[strings.ToUpper(strings.TrimSpace(kv[0]))] = strings.Trim(kv[1], `"`)
	}
	return p, nil
}

// splitUnquoted splits s at sep, ignoring separators inside "...".
func splitUnquoted(s string, sep byte) []string {
	var out []string
	inQuote := false
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			inQuote = !inQuote
		default:
			if s[i] == sep && !inQuote {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// unescapeText reverses RFC 5545 §3.3.11 text escaping.
func unescapeText(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n', 'N':
				b.WriteByte('\n')
			case '\\', ',', ';':
				b.WriteByte(s[i+1])
			default:
				b.WriteByte(s[i+1])
			}
			i++
		} else {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// --- date/time and duration values ---

// dtValue is a parsed DATE or DATE-TIME value. Floating times (no Z, no
// TZID) are kept in UTC internally but remember they carry no zone.
type dtValue struct {
	t      time.Time
	isDate bool
	zoned  bool // explicit zone (UTC "Z" or TZID)
}

func parseDT(value string, params map[string]string) (dtValue, error) {
	value = strings.TrimSpace(value)
	if strings.EqualFold(params["VALUE"], "DATE") || (len(value) == 8 && !strings.ContainsRune(value, 'T')) {
		t, err := time.Parse("20060102", value)
		if err != nil {
			return dtValue{}, fmt.Errorf("bad DATE %q: %w", value, err)
		}
		return dtValue{t: t, isDate: true}, nil
	}
	if tzid := params["TZID"]; tzid != "" {
		if loc, err := time.LoadLocation(tzid); err == nil {
			t, err := time.ParseInLocation("20060102T150405", value, loc)
			if err != nil {
				return dtValue{}, fmt.Errorf("bad DATE-TIME %q: %w", value, err)
			}
			return dtValue{t: t, zoned: true}, nil
		}
		// unknown TZID: fall through and treat as floating
	}
	if strings.HasSuffix(value, "Z") || strings.HasSuffix(value, "z") {
		t, err := time.Parse("20060102T150405Z07:00", strings.ToUpper(value))
		if err != nil {
			return dtValue{}, fmt.Errorf("bad DATE-TIME %q: %w", value, err)
		}
		return dtValue{t: t, zoned: true}, nil
	}
	t, err := time.Parse("20060102T150405", value)
	if err != nil {
		return dtValue{}, fmt.Errorf("bad DATE-TIME %q: %w", value, err)
	}
	return dtValue{t: t}, nil
}

// formatDT renders a dtValue as an ISO-8601 string the client can parse
// with new Date() and split on 'T'.
func formatDT(v dtValue) string {
	if v.isDate {
		return v.t.Format("2006-01-02")
	}
	if v.zoned {
		return v.t.Format("2006-01-02T15:04:05Z07:00")
	}
	return v.t.Format("2006-01-02T15:04:05")
}

var durationRe = regexp.MustCompile(`^([+-])?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// parseDuration parses an RFC 5545 §3.3.6 DURATION value.
func parseDuration(s string) (time.Duration, error) {
	m := durationRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil || (m[2] == "" && m[3] == "" && m[4] == "" && m[5] == "" && m[6] == "") {
		return 0, fmt.Errorf("bad DURATION %q", s)
	}
	var d time.Duration
	add := func(s string, unit time.Duration) {
		if s != "" {
			n, _ := strconv.Atoi(s)
			d += time.Duration(n) * unit
		}
	}
	add(m[2], 7*24*time.Hour)
	add(m[3], 24*time.Hour)
	add(m[4], time.Hour)
	add(m[5], time.Minute)
	add(m[6], time.Second)
	if m[1] == "-" {
		d = -d
	}
	return d, nil
}

// --- RRULE (RFC 5545 §3.3.10) ---

type freq int

const (
	freqYearly freq = iota
	freqMonthly
	freqWeekly
	freqDaily
	freqHourly
	freqMinutely
	freqSecondly
)

var freqNames = map[string]freq{
	"YEARLY": freqYearly, "MONTHLY": freqMonthly, "WEEKLY": freqWeekly,
	"DAILY": freqDaily, "HOURLY": freqHourly, "MINUTELY": freqMinutely, "SECONDLY": freqSecondly,
}

var weekdayNames = map[string]time.Weekday{
	"MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday, "TH": time.Thursday,
	"FR": time.Friday, "SA": time.Saturday, "SU": time.Sunday,
}

type weekdayOrd struct {
	ord int // 0 = every occurrence of the weekday
	wd  time.Weekday
}

type rrule struct {
	freq       freq
	interval   int
	count      int
	until      *dtValue
	wkst       time.Weekday
	bymonth    []int
	byyearday  []int
	bymonthday []int
	byweekno   []int
	byday      []weekdayOrd
	byhour     []int
	byminute   []int
	bysecond   []int
	bysetpos   []int
}

func parseRRule(value string) (*rrule, error) {
	rr := &rrule{interval: 1, wkst: time.Monday}
	for _, part := range strings.Split(value, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		key, val := strings.ToUpper(kv[0]), strings.TrimSpace(kv[1])
		switch key {
		case "FREQ":
			f, ok := freqNames[strings.ToUpper(val)]
			if !ok {
				return nil, fmt.Errorf("unsupported FREQ %q", val)
			}
			rr.freq = f
		case "INTERVAL":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 || n > maxRRuleInterval {
				return nil, fmt.Errorf("bad INTERVAL %q", val)
			}
			rr.interval = n
		case "COUNT":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("bad COUNT %q", val)
			}
			rr.count = n
		case "UNTIL":
			u, err := parseDT(val, nil)
			if err != nil {
				return nil, err
			}
			rr.until = &u
		case "WKST":
			wd, ok := weekdayNames[strings.ToUpper(val)]
			if !ok {
				return nil, fmt.Errorf("bad WKST %q", val)
			}
			rr.wkst = wd
		case "BYMONTH":
			rr.bymonth = atoiList(val)
		case "BYYEARDAY":
			rr.byyearday = atoiList(val)
		case "BYMONTHDAY":
			rr.bymonthday = atoiList(val)
		case "BYWEEKNO":
			rr.byweekno = atoiList(val)
		case "BYDAY", "BYWEEKDAY":
			for _, tok := range strings.Split(val, ",") {
				tok = strings.ToUpper(strings.TrimSpace(tok))
				if len(tok) < 2 {
					return nil, fmt.Errorf("bad BYDAY %q", tok)
				}
				wd, ok := weekdayNames[tok[len(tok)-2:]]
				if !ok {
					return nil, fmt.Errorf("bad BYDAY %q", tok)
				}
				ord := 0
				if len(tok) > 2 {
					n, err := strconv.Atoi(tok[:len(tok)-2])
					if err != nil {
						return nil, fmt.Errorf("bad BYDAY %q", tok)
					}
					ord = n
				}
				rr.byday = append(rr.byday, weekdayOrd{ord: ord, wd: wd})
			}
		case "BYHOUR":
			rr.byhour = atoiList(val)
		case "BYMINUTE":
			rr.byminute = atoiList(val)
		case "BYSECOND":
			rr.bysecond = atoiList(val)
		case "BYSETPOS":
			rr.bysetpos = atoiList(val)
		default:
			// ignore unknown rule parts
		}
	}
	return rr, nil
}

func atoiList(s string) []int {
	var out []int
	for _, tok := range strings.Split(s, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(tok)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// maxPeriods bounds expansion of pathological rules (e.g. no COUNT/UNTIL
// with a far-future window).
const maxPeriods = 100000

// maxRRuleInterval caps RRULE INTERVAL (security finding: an unbounded
// interval overflows time.Duration when multiplied by the frequency unit —
// step wraps to zero or negative and the % step expansions panic, killing
// the whole process from a fetch goroutine). With this cap the largest
// product is 100000 * time.Hour ≈ 3.6e17 ns, far below int64 overflow, so
// step is always positive; the AddDate paths (years/months/weeks/days)
// stay in range as well. Real-world intervals are tiny (RFC default 1);
// anything larger is a hostile or broken feed and fails parsing.
const maxRRuleInterval = 100000

// maxEntriesPerFeed caps the entries one feed parse produces (security
// finding: hostile rules — huge BYxxx lists, sub-daily frequencies without
// COUNT, RDATE floods — could otherwise expand to millions of entries,
// burning CPU and memory before any output limit applied). The cap stops
// expansion early (expand, periodOccurrences, occurrences) and truncates
// the result in Parse, bounding both work and output. RFC 5545 sets no
// occurrence limit; realistic rules in the 33-day dashboard window stay far
// below 1000 — the conformance corpus (rrule_corpus_test.go, rfc5545_test.go)
// verifies no legitimate case is affected (user decision).
const maxEntriesPerFeed = 1000

// maxComponentDepth caps ICS component nesting (security finding: deeply
// nested BEGIN lines overflowed the recursive collectEvents walk — fatal
// stack overflow, process death). parseComponents rejects deeper nesting,
// which bounds the walk's recursion structurally. RFC 5545 nesting is
// shallow (VCALENDAR > VEVENT > VALARM); 64 is far beyond any real feed.
const maxComponentDepth = 64

// expand generates the occurrence start times of the rule, starting at
// dtstart, that overlap [from, to]. COUNT and UNTIL are honored (they
// count from dtstart, not from the window), EXDATE values are removed.
func (rr *rrule) expand(start dtValue, dur time.Duration, exdates []dtValue, from, to time.Time) []time.Time {
	t0 := start.t
	loc := t0.Location()
	var out []time.Time
	count := 0

	// accept registers one candidate occurrence; it returns false when
	// expansion must stop (UNTIL passed or COUNT exhausted).
	accept := func(t time.Time) bool {
		if t.Before(t0) {
			return true
		}
		if rr.until != nil && afterUntil(t, *rr.until, start) {
			return false
		}
		if rr.count > 0 && count >= rr.count {
			return false
		}
		count++
		if !t.After(to) && !t.Add(dur).Before(from) && !excluded(t, exdates) {
			out = append(out, t)
			if len(out) >= maxEntriesPerFeed {
				return false // entry cap reached: stop expanding
			}
		}
		return true
	}

	if rr.freq <= freqDaily {
		var p time.Time
		switch rr.freq {
		case freqYearly:
			p = time.Date(t0.Year(), 1, 1, 0, 0, 0, 0, loc)
		case freqMonthly:
			p = time.Date(t0.Year(), t0.Month(), 1, 0, 0, 0, 0, loc)
		case freqWeekly:
			p = startOfWeek(t0, rr.wkst)
		default:
			p = time.Date(t0.Year(), t0.Month(), t0.Day(), 0, 0, 0, 0, loc)
		}
		for i := 0; i < maxPeriods; i++ {
			occs := rr.periodOccurrences(p, t0)
			for _, o := range occs {
				if !accept(o) || o.After(to) {
					// occurrences only move forward, so once past the
					// window nothing further can overlap it
					return out
				}
			}
			switch rr.freq {
			case freqYearly:
				p = p.AddDate(rr.interval, 0, 0)
			case freqMonthly:
				p = p.AddDate(0, rr.interval, 0)
			case freqWeekly:
				p = p.AddDate(0, 0, 7*rr.interval)
			default:
				p = p.AddDate(0, 0, rr.interval)
			}
		}
		return out
	}

	// sub-daily frequencies
	var unit time.Duration
	switch rr.freq {
	case freqHourly:
		unit = time.Hour
	case freqMinutely:
		unit = time.Minute
	default:
		unit = time.Second
	}
	step := time.Duration(rr.interval) * unit
	if step <= 0 {
		// defense in depth: parseRRule caps INTERVAL (maxRRuleInterval) so
		// this cannot trigger — a zero or negative step would panic on the
		// % step expansions below and crash the process.
		return nil
	}
	hasDateRule := len(rr.bymonth) > 0 || len(rr.byyearday) > 0 || len(rr.bymonthday) > 0 ||
		len(rr.byweekno) > 0 || len(rr.byday) > 0
	if !hasDateRule {
		// no date-level BYxxx parts: step by interval, expanding
		// BYHOUR/BYMINUTE/BYSECOND within each period
		for i := 0; i < maxPeriods; i++ {
			t := t0.Add(time.Duration(i) * step)
			if t.After(to) {
				return out
			}
			periodEnd := t.Add(step)
			var occs []time.Time
			if len(rr.byhour) == 0 && len(rr.byminute) == 0 && len(rr.bysecond) == 0 {
				occs = []time.Time{t}
			} else {
				for _, h := range orDefault(rr.byhour, t.Hour()) {
					for _, m := range orDefault(rr.byminute, t.Minute()) {
						for _, s := range orDefault(rr.bysecond, t.Second()) {
							c := time.Date(t.Year(), t.Month(), t.Day(), h, m, s, 0, loc)
							if !c.Before(t) && c.Before(periodEnd) {
								occs = append(occs, c)
							}
						}
					}
				}
				slices.SortFunc(occs, time.Time.Compare)
				occs = applySetPos(occs, rr.bysetpos)
			}
			for _, o := range occs {
				if !accept(o) || o.After(to) {
					return out
				}
			}
		}
		return out
	}
	// date-level BYxxx parts with a sub-daily frequency: iterate day by day
	// and generate the stepped instants (or BYHOUR/BYMINUTE/BYSECOND combos)
	// within each matching day
	day := time.Date(t0.Year(), t0.Month(), t0.Day(), 0, 0, 0, 0, loc)
	for i := 0; i < maxPeriods; i++ {
		if day.After(to) {
			return out
		}
		if rr.dayAllowed(day, t0) {
			dayEnd := day.AddDate(0, 0, 1)
			var occs []time.Time
			if len(rr.byhour) == 0 && len(rr.byminute) == 0 && len(rr.bysecond) == 0 {
				start := day
				if t0.After(start) {
					start = t0
				}
				rem := start.Sub(t0) % step
				if rem < 0 {
					rem += step
				}
				first := start
				if rem != 0 {
					first = start.Add(step - rem)
				}
				for t := first; t.Before(dayEnd); t = t.Add(step) {
					occs = append(occs, t)
					if len(occs) >= maxPeriods {
						break
					}
				}
			} else {
				for _, h := range orDefault(rr.byhour, t0.Hour()) {
					for _, m := range orDefault(rr.byminute, t0.Minute()) {
						for _, s := range orDefault(rr.bysecond, t0.Second()) {
							c := time.Date(day.Year(), day.Month(), day.Day(), h, m, s, 0, loc)
							if c.Before(t0) {
								continue
							}
							if rr.interval > 1 && c.Sub(t0)%step != 0 {
								continue
							}
							occs = append(occs, c)
						}
					}
				}
			}
			slices.SortFunc(occs, time.Time.Compare)
			occs = applySetPos(occs, rr.bysetpos)
			for _, o := range occs {
				if !accept(o) || o.After(to) {
					return out
				}
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	return out
}

// periodOccurrences builds the sorted occurrence starts within one period
// (year, month, week or day) starting at p.
func (rr *rrule) periodOccurrences(p, t0 time.Time) []time.Time {
	loc := p.Location()
	var days []time.Time
	switch rr.freq {
	case freqDaily:
		days = []time.Time{p}
	case freqWeekly:
		for i := 0; i < 7; i++ {
			days = append(days, p.AddDate(0, 0, i))
		}
	case freqMonthly:
		y, m := p.Year(), int(p.Month())
		for d := 1; d <= daysInMonth(y, m); d++ {
			days = append(days, time.Date(y, time.Month(m), d, 0, 0, 0, 0, loc))
		}
	case freqYearly:
		y := p.Year()
		for d := time.Date(y, 1, 1, 0, 0, 0, 0, loc); d.Year() == y; d = d.AddDate(0, 0, 1) {
			days = append(days, d)
		}
	}
	var occs []time.Time
generate:
	for _, d := range days {
		if !rr.dayDefault(d, t0) || !rr.dayAllowed(d, t0) {
			continue
		}
		for _, h := range orDefault(rr.byhour, t0.Hour()) {
			for _, m := range orDefault(rr.byminute, t0.Minute()) {
				for _, s := range orDefault(rr.bysecond, t0.Second()) {
					occs = append(occs, time.Date(d.Year(), d.Month(), d.Day(), h, m, s, 0, loc))
					if len(occs) >= maxEntriesPerFeed {
						break generate
					}
				}
			}
		}
	}
	slices.SortFunc(occs, time.Time.Compare)
	return applySetPos(occs, rr.bysetpos)
}

// dayDefault applies the RFC default day selection when no day-level BYxxx
// part is present (e.g. WEEKLY without BYDAY recurs on DTSTART's weekday;
// YEARLY with only BYMONTH still uses DTSTART's day). BYMONTH alone limits
// months but does not change the default day.
func (rr *rrule) dayDefault(d, t0 time.Time) bool {
	if len(rr.byyearday) > 0 || len(rr.bymonthday) > 0 ||
		len(rr.byweekno) > 0 || len(rr.byday) > 0 {
		return true
	}
	switch rr.freq {
	case freqWeekly:
		return d.Weekday() == t0.Weekday()
	case freqMonthly:
		return d.Day() == t0.Day()
	case freqYearly:
		if len(rr.bymonth) > 0 {
			// BYMONTH limits the months; the day still comes from DTSTART
			return d.Day() == t0.Day()
		}
		return d.Month() == t0.Month() && d.Day() == t0.Day()
	}
	return true
}

// dayAllowed applies the explicit BYxxx day filters to d.
func (rr *rrule) dayAllowed(d, t0 time.Time) bool {
	if len(rr.bymonth) > 0 && !slices.Contains(rr.bymonth, int(d.Month())) {
		return false
	}
	if len(rr.byyearday) > 0 && !matchNeg(rr.byyearday, d.YearDay(), daysInYear(d.Year())) {
		return false
	}
	if len(rr.bymonthday) > 0 && !matchNeg(rr.bymonthday, d.Day(), daysInMonth(d.Year(), int(d.Month()))) {
		return false
	}
	if len(rr.byweekno) > 0 {
		iy, w := d.ISOWeek()
		if !matchNeg(rr.byweekno, w, isoWeeksInYear(iy)) {
			return false
		}
	}
	if len(rr.byday) > 0 && !rr.bydayMatch(d) {
		return false
	}
	return true
}

// bydayMatch reports whether d matches any BYDAY entry, resolving ordinal
// prefixes (2TU = second Tuesday, -1FR = last Friday) relative to the
// current frequency's period.
func (rr *rrule) bydayMatch(d time.Time) bool {
	for _, bd := range rr.byday {
		if bd.wd != d.Weekday() {
			continue
		}
		switch {
		case bd.ord == 0, rr.freq == freqWeekly, rr.freq == freqDaily,
			rr.freq == freqHourly, rr.freq == freqMinutely, rr.freq == freqSecondly:
			return true
		case rr.freq == freqMonthly:
			if bd.ord > 0 && (d.Day()-1)/7+1 == bd.ord {
				return true
			}
			if bd.ord < 0 && (daysInMonth(d.Year(), int(d.Month()))-d.Day())/7+1 == -bd.ord {
				return true
			}
		case rr.freq == freqYearly:
			if len(rr.byweekno) > 0 {
				// each weekday occurs once per week
				if bd.ord == 1 || bd.ord == -1 {
					return true
				}
			} else if len(rr.bymonth) > 0 {
				// with BYMONTH present, ordinals are relative to the month
				if bd.ord > 0 && (d.Day()-1)/7+1 == bd.ord {
					return true
				}
				if bd.ord < 0 && (daysInMonth(d.Year(), int(d.Month()))-d.Day())/7+1 == -bd.ord {
					return true
				}
			} else if bd.ord > 0 && (d.YearDay()-1)/7+1 == bd.ord {
				return true
			} else if bd.ord < 0 && (daysInYear(d.Year())-d.YearDay())/7+1 == -bd.ord {
				return true
			}
		}
	}
	return false
}

// applySetPos picks the 1-based (negative: from the end) positions from a
// period's sorted occurrence list, per RFC 5545 BYSETPOS.
func applySetPos(occs []time.Time, setpos []int) []time.Time {
	if len(setpos) == 0 || len(occs) == 0 {
		return occs
	}
	n := len(occs)
	var out []time.Time
	for _, sp := range setpos {
		idx := sp
		if idx < 0 {
			idx = n + sp + 1 // -1 is the last element
		}
		if idx >= 1 && idx <= n {
			out = append(out, occs[idx-1])
		}
	}
	slices.SortFunc(out, time.Time.Compare)
	// dedup
	deduped := out[:0]
	for i, t := range out {
		if i == 0 || !t.Equal(out[i-1]) {
			deduped = append(deduped, t)
		}
	}
	return deduped
}

// afterUntil reports whether t is past the UNTIL bound.
func afterUntil(t time.Time, u dtValue, start dtValue) bool {
	if u.isDate {
		return t.Format("2006-01-02") > u.t.Format("2006-01-02")
	}
	if !u.zoned && start.zoned {
		// wall-clock comparison when only one side carries a zone
		return t.Format("20060102T150405") > u.t.Format("20060102T150405")
	}
	return t.After(u.t)
}

// excluded reports whether t matches an EXDATE value.
func excluded(t time.Time, exdates []dtValue) bool {
	for _, ex := range exdates {
		if t.Equal(ex.t) {
			return true
		}
		if t.Format("20060102T150405") == ex.t.Format("20060102T150405") {
			return true
		}
	}
	return false
}

// --- small helpers ---

func orDefault(list []int, def int) []int {
	if len(list) == 0 {
		return []int{def}
	}
	return list
}

// matchNeg matches v against a list of 1-based positions where negative
// values count from the end (total items).
func matchNeg(list []int, v, total int) bool {
	for _, n := range list {
		if n > 0 && n == v {
			return true
		}
		if n < 0 && total+1+n == v {
			return true
		}
	}
	return false
}

func daysInMonth(y, m int) int {
	return time.Date(y, time.Month(m+1), 0, 0, 0, 0, 0, time.UTC).Day()
}

func daysInYear(y int) int {
	return time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC).YearDay()
}

// isoWeeksInYear returns the number of ISO weeks in year y (52 or 53).
func isoWeeksInYear(y int) int {
	_, w := time.Date(y, 12, 28, 0, 0, 0, 0, time.UTC).ISOWeek()
	return w
}

// startOfWeek returns midnight of the day wkst that starts t's week.
func startOfWeek(t time.Time, wkst time.Weekday) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	offset := (int(d.Weekday()) - int(wkst) + 7) % 7
	return d.AddDate(0, 0, -offset)
}

// --- VEVENT assembly ---

type event struct {
	start       dtValue
	end         dtValue
	hasEnd      bool
	dur         time.Duration
	summary     string
	location    string
	description string
	url         string
	rrule       *rrule
	exdates     []dtValue
	rdates      []dtValue
}

func collectEvents(root *component) []*event {
	var events []*event
	var walk func(c *component)
	walk = func(c *component) {
		if c.name == "VEVENT" {
			if ev := buildEvent(c); ev != nil {
				events = append(events, ev)
			}
		}
		for _, ch := range c.children {
			walk(ch)
		}
	}
	walk(root)
	return events
}

func buildEvent(c *component) *event {
	p := c.prop("DTSTART")
	if p == nil {
		return nil
	}
	start, err := parseDT(p.value, p.params)
	if err != nil {
		return nil
	}
	ev := &event{start: start}
	if p := c.prop("DTEND"); p != nil {
		if end, err := parseDT(p.value, p.params); err == nil {
			ev.end = end
			ev.hasEnd = true
			ev.dur = end.t.Sub(start.t)
		}
	}
	if !ev.hasEnd {
		if p := c.prop("DURATION"); p != nil {
			if d, err := parseDuration(p.value); err == nil {
				ev.dur = d
			}
		}
	}
	if p := c.prop("SUMMARY"); p != nil {
		ev.summary = unescapeText(p.value)
	}
	if p := c.prop("LOCATION"); p != nil {
		ev.location = unescapeText(p.value)
	}
	if p := c.prop("DESCRIPTION"); p != nil {
		ev.description = unescapeText(p.value)
	}
	if p := c.prop("URL"); p != nil {
		ev.url = strings.TrimSpace(p.value)
	}
	if p := c.prop("RRULE"); p != nil {
		if rr, err := parseRRule(p.value); err == nil {
			ev.rrule = rr
		}
	}
	for _, p := range c.propsNamed("EXDATE") {
		for _, v := range strings.Split(p.value, ",") {
			if dv, err := parseDT(v, p.params); err == nil {
				ev.exdates = append(ev.exdates, dv)
			}
		}
	}
	for _, p := range c.propsNamed("RDATE") {
		for _, v := range strings.Split(p.value, ",") {
			if i := strings.Index(v, "/"); i >= 0 {
				v = v[:i] // VALUE=PERIOD: keep the start of the period
			}
			if dv, err := parseDT(v, p.params); err == nil {
				ev.rdates = append(ev.rdates, dv)
			}
		}
	}
	return ev
}

// occurrences expands the event into Entries overlapping [from, to].
func (ev *event) occurrences(from, to time.Time) []Entry {
	dur := ev.dur
	if !ev.hasEnd && dur == 0 && ev.start.isDate {
		dur = 24 * time.Hour // all-day event without DTEND lasts one day
	}
	var starts []time.Time
	if ev.rrule != nil {
		starts = ev.rrule.expand(ev.start, dur, ev.exdates, from, to)
	} else {
		starts = []time.Time{ev.start.t}
	}
	for _, rd := range ev.rdates {
		if len(starts) >= maxEntriesPerFeed {
			break
		}
		if !rd.t.After(to) && !rd.t.Add(dur).Before(from) && !excluded(rd.t, ev.exdates) {
			starts = append(starts, rd.t)
		}
	}
	slices.SortFunc(starts, time.Time.Compare)

	var out []Entry
	var prev time.Time
	for i, s := range starts {
		if len(out) >= maxEntriesPerFeed {
			break
		}
		if i > 0 && s.Equal(prev) {
			continue
		}
		prev = s
		if s.After(to) {
			break
		}
		if s.Add(dur).Before(from) {
			continue
		}
		sv := dtValue{t: s, isDate: ev.start.isDate, zoned: ev.start.zoned}
		e := Entry{
			DTStart:     formatDT(sv),
			Summary:     ev.summary,
			Location:    ev.location,
			Description: ev.description,
			URL:         ev.url,
		}
		if ev.hasEnd || dur != 0 {
			e.DTEnd = formatDT(dtValue{t: s.Add(dur), isDate: ev.start.isDate, zoned: ev.start.zoned})
		}
		out = append(out, e)
	}
	return out
}
