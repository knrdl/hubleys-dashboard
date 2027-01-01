package calendar

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"hubleys/internal/httpclient"
	"hubleys/internal/httpclient/httpcache"
	"hubleys/internal/sysconfig"
)

// ErrFailfastSkipped is returned by QueryEntriesFailfast when the failfast
// timeout is 0 — the failfast path is disabled
// (SERVER_REQUEST_FAILFAST_TIMEOUT=0) and no feed request is made.
var ErrFailfastSkipped = errors.New("failfast path skipped (failfast timeout is 0)")

// Result is the queryCalendar return shape of the old app
// (src/lib/server/calendar.ts): the aggregated entries plus an errors flag
// that is true when at least one calendar failed to load
// (Promise.allSettled semantics — partial results are still returned).
type Result struct {
	Entries []Entry
	Errors  bool
}

// Client fetches and parses iCalendar feeds, caching responses.
type Client struct {
	cache           *httpcache.Cache
	httpClient      *http.Client
	failfastTimeout time.Duration
	maxTimeout      time.Duration
}

// NewClient creates a calendar feed client with its own internal cache.
//   - cacheTTL: how long to cache feed responses
//   - cacheMaxEntries: maximum cache entries (0 = unlimited)
//   - failfastTimeout: timeout for failfast requests (e.g. the dashboard
//     widget); 0 skips the failfast path entirely
//   - maxTimeout: timeout for non-failfast requests (e.g. /calendar page)
func NewClient(cacheTTL time.Duration, cacheMaxEntries int, failfastTimeout, maxTimeout time.Duration) *Client {
	return &Client{
		cache:           httpcache.New(cacheTTL, cacheMaxEntries),
		httpClient:      &http.Client{},
		failfastTimeout: failfastTimeout,
		maxTimeout:      maxTimeout,
	}
}

// ClearCache empties the response cache.
func (c *Client) ClearCache() {
	c.cache.Clear()
}

// QueryEntries fetches and parses all given calendars with the max timeout
// (old app: queryCalendar with failfast: false). Per-feed failures set
// Result.Errors but do not fail the query.
func (c *Client) QueryEntries(ctx context.Context, cals []*sysconfig.Calendar) Result {
	return c.query(ctx, cals, c.maxTimeout)
}

// QueryEntriesFailfast fetches and parses all given calendars with the short
// failfast timeout. Used for the dashboard widget where a slow feed should
// not block page rendering. With a zero failfastTimeout the failfast path
// is skipped: ErrFailfastSkipped is returned immediately without any
// feed request, so callers fall back to client-side fetching.
func (c *Client) QueryEntriesFailfast(ctx context.Context, cals []*sysconfig.Calendar) (Result, error) {
	if c.failfastTimeout == 0 {
		return Result{}, ErrFailfastSkipped
	}
	return c.query(ctx, cals, c.failfastTimeout), nil
}

func (c *Client) query(ctx context.Context, cals []*sysconfig.Calendar, timeout time.Duration) Result {
	var res Result
	now := time.Now()
	// Fetch all feeds concurrently (old app: Promise.allSettled) — the wall
	// time is one timeout, not one per feed. Each goroutine writes only its
	// own results slot, so no lock is needed; http.Client and the cache are
	// safe for concurrent use.
	type feedResult struct {
		entries []Entry
		err     error
	}
	results := make([]feedResult, len(cals))
	var wg sync.WaitGroup
	for i, cal := range cals {
		wg.Add(1)
		go func() {
			defer wg.Done()
			entries, err := c.fetch(ctx, cal.URL, timeout, now)
			results[i] = feedResult{entries, err}
		}()
	}
	wg.Wait()
	for i, cal := range cals {
		if err := results[i].err; err != nil {
			slog.Error("calendar feed query failed", "url", cal.URL, "err", err)
			res.Errors = true
			continue
		}
		res.Entries = append(res.Entries, results[i].entries...)
	}
	// Same ordering as the old app's sort: dtstart, dtend, summary.
	slices.SortFunc(res.Entries, func(a, b Entry) int {
		return cmp.Or(
			cmp.Compare(a.DTStart, b.DTStart),
			cmp.Compare(a.DTEnd, b.DTEnd),
			cmp.Compare(a.Summary, b.Summary),
		)
	})
	return res
}

// fetch retrieves one calendar feed and parses it into the upcoming window.
// Credentials in the URL's userinfo become an Authorization header (old
// app: calFetch) and are stripped from the request URL. The cache key is
// the ORIGINAL configured URL (rawURL, userinfo included — old app keyed
// on cal.url as configured): two config entries with the same URL but
// different credentials must never share a cache entry, or one user's
// query would be served another user's cached feed until TTL expiry.
// Credentials live in in-memory cache keys only, never in logs.
func (c *Client) fetch(ctx context.Context, rawURL string, timeout time.Duration, now time.Time) ([]Entry, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parsing calendar url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported calendar url scheme %q", u.Scheme)
	}
	userinfo := u.User
	u.User = nil
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	if userinfo != nil {
		if pw, ok := userinfo.Password(); ok {
			req.SetBasicAuth(userinfo.Username(), pw)
		}
	}
	return httpclient.FetchCached(c.httpClient, c.cache, rawURL, req, timeout, func(r io.Reader) ([]Entry, error) {
		return ListUpcoming(r, now)
	})
}
