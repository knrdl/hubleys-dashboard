package calendar

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hubleys/internal/sysconfig"
)

// icsAroundNow builds a VCALENDAR with one VEVENT starting dayOffset days
// from now (inside the ListUpcoming window for small offsets).
func icsAroundNow(summary string, dayOffset int) string {
	start := time.Now().UTC().AddDate(0, 0, dayOffset)
	end := start.Add(time.Hour)
	f := func(t time.Time) string { return t.Format("20060102T150405Z") }
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:" + summary + "\r\n" +
		"DTSTART:" + f(start) + "\r\nDTEND:" + f(end) + "\r\nSUMMARY:" + summary +
		"\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

func testCalendar(url string) *sysconfig.Calendar {
	return &sysconfig.Calendar{URL: url, Allow: sysconfig.AccessRule{Bool: true}}
}

func TestQueryEntries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, icsAroundNow("Later event", 2))
	}))
	t.Cleanup(srv.Close)
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, icsAroundNow("Sooner event", 1))
	}))
	t.Cleanup(srv2.Close)

	c := NewClient(time.Minute, 100, time.Second, 5*time.Second)
	res := c.QueryEntries(context.Background(), []*sysconfig.Calendar{testCalendar(srv.URL), testCalendar(srv2.URL)})
	if res.Errors {
		t.Errorf("Errors = true, want false")
	}
	if len(res.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(res.Entries))
	}
	// sorted by dtstart: the day+1 event comes first
	if res.Entries[0].Summary != "Sooner event" || res.Entries[1].Summary != "Later event" {
		t.Errorf("order = [%q %q], want [Sooner event Later event]", res.Entries[0].Summary, res.Entries[1].Summary)
	}
}

func TestQueryEntriesPartialFailure(t *testing.T) {
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, icsAroundNow("Good event", 1))
	}))
	t.Cleanup(good.Close)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(bad.Close)

	c := NewClient(time.Minute, 100, time.Second, 5*time.Second)
	res := c.QueryEntries(context.Background(), []*sysconfig.Calendar{testCalendar(bad.URL), testCalendar(good.URL)})
	if !res.Errors {
		t.Errorf("Errors = false, want true (one feed 500s)")
	}
	if len(res.Entries) != 1 || res.Entries[0].Summary != "Good event" {
		t.Errorf("entries = %v, want just the good feed's entry", res.Entries)
	}
}

func TestQueryEntriesFailfastSkipped(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = fmt.Fprint(w, icsAroundNow("Event", 1))
	}))
	t.Cleanup(srv.Close)

	c := NewClient(time.Minute, 100, 0, 5*time.Second) // failfast disabled
	_, err := c.QueryEntriesFailfast(context.Background(), []*sysconfig.Calendar{testCalendar(srv.URL)})
	if !errors.Is(err, ErrFailfastSkipped) {
		t.Errorf("err = %v, want ErrFailfastSkipped", err)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("server hits = %d, want 0 (failfast path must not query)", n)
	}
}

func TestQueryEntriesFailfastTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		_, _ = fmt.Fprint(w, icsAroundNow("Slow event", 1))
	}))
	t.Cleanup(srv.Close)

	c := NewClient(time.Minute, 100, 50*time.Millisecond, 5*time.Second)
	res, err := c.QueryEntriesFailfast(context.Background(), []*sysconfig.Calendar{testCalendar(srv.URL)})
	if err != nil {
		t.Fatalf("QueryEntriesFailfast: %v", err)
	}
	if !res.Errors || len(res.Entries) != 0 {
		t.Errorf("res = %+v, want Errors=true and no entries (slow feed times out)", res)
	}
}

func TestFetchBasicAuthAndCacheKey(t *testing.T) {
	var gotAuth, gotPath atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth.Store(r.Header.Get("Authorization"))
		gotPath.Store(r.URL.String())
		_, _ = fmt.Fprint(w, icsAroundNow("Auth event", 1))
	}))
	t.Cleanup(srv.Close)

	c := NewClient(time.Minute, 100, time.Second, 5*time.Second)
	cal := testCalendar("http://user:secret@" + strings.TrimPrefix(srv.URL, "http://") + "/cal.ics")

	res := c.QueryEntries(context.Background(), []*sysconfig.Calendar{cal})
	if res.Errors || len(res.Entries) != 1 {
		t.Fatalf("res = %+v, want one entry, no errors", res)
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:secret"))
	if got := gotAuth.Load(); got != wantAuth {
		t.Errorf("Authorization = %q, want %q", got, wantAuth)
	}
	if got := gotPath.Load(); strings.Contains(got.(string), "user:secret") {
		t.Errorf("request path leaks userinfo: %q", got)
	}

	// second query must be served from the cache (no new request)
	res2 := c.QueryEntries(context.Background(), []*sysconfig.Calendar{cal})
	if res2.Errors || len(res2.Entries) != 1 {
		t.Fatalf("cached res = %+v, want one entry, no errors", res2)
	}
}

func TestFetchBadScheme(t *testing.T) {
	c := NewClient(time.Minute, 100, time.Second, 5*time.Second)
	res := c.QueryEntries(context.Background(), []*sysconfig.Calendar{testCalendar("ftp://example.com/cal.ics")})
	if !res.Errors {
		t.Errorf("Errors = false, want true for non-http(s) scheme")
	}
}

func TestQueryEntriesParallel(t *testing.T) {
	// Two feeds that each take 300ms: sequential fetching would need >= 600ms,
	// concurrent (old app: Promise.allSettled) about 300ms.
	slow := func(summary string) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			_, _ = fmt.Fprint(w, icsAroundNow(summary, 1))
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	srvA, srvB := slow("A"), slow("B")

	c := NewClient(time.Minute, 100, time.Second, 5*time.Second)
	start := time.Now()
	res := c.QueryEntries(context.Background(), []*sysconfig.Calendar{testCalendar(srvA.URL), testCalendar(srvB.URL)})
	elapsed := time.Since(start)

	if res.Errors || len(res.Entries) != 2 {
		t.Fatalf("res = %+v, want two entries, no errors", res)
	}
	if elapsed >= 550*time.Millisecond {
		t.Errorf("elapsed = %v, want < 550ms (feeds must be fetched concurrently, not sequentially)", elapsed)
	}
}

func TestClearCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = fmt.Fprint(w, icsAroundNow("Event", 1))
	}))
	t.Cleanup(srv.Close)

	c := NewClient(time.Minute, 100, time.Second, 5*time.Second)
	cal := testCalendar(srv.URL)
	c.QueryEntries(context.Background(), []*sysconfig.Calendar{cal})
	c.QueryEntries(context.Background(), []*sysconfig.Calendar{cal}) // cache hit
	if n := hits.Load(); n != 1 {
		t.Fatalf("hits = %d after two queries, want 1 (second cached)", n)
	}
	c.ClearCache()
	c.QueryEntries(context.Background(), []*sysconfig.Calendar{cal}) // cache miss again
	if n := hits.Load(); n != 2 {
		t.Errorf("hits = %d after ClearCache + query, want 2", n)
	}
}

func TestFetchInvalidURL(t *testing.T) {
	c := NewClient(time.Minute, 100, time.Second, 5*time.Second)
	// url.Parse rejects a missing scheme/control characters
	res := c.QueryEntries(context.Background(), []*sysconfig.Calendar{testCalendar("://no-scheme")})
	if !res.Errors {
		t.Errorf("Errors = false, want true for unparseable URL")
	}
}

func TestFetchCachedOnce(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = fmt.Fprint(w, icsAroundNow("Cached event", 1))
	}))
	t.Cleanup(srv.Close)

	c := NewClient(time.Minute, 100, time.Second, 5*time.Second)
	cal := testCalendar(srv.URL)
	for i := 0; i < 3; i++ {
		res := c.QueryEntries(context.Background(), []*sysconfig.Calendar{cal})
		if res.Errors || len(res.Entries) != 1 {
			t.Fatalf("query %d: res = %+v", i, res)
		}
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("server hits = %d, want 1 (cache)", n)
	}
}
