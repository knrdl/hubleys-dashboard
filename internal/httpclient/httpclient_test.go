package httpclient

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"hubleys/internal/httpclient/httpcache"
)

// decodeFunc is a trivial decode function for tests: reads the body as a
// string.
func decodeString(r io.Reader) (string, error) {
	b, err := io.ReadAll(r)
	return string(b), err
}

func newRequest(t *testing.T, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	return req
}

func TestFetchCachedSuccessAndCacheHit(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()

	cache := httpcache.New(time.Minute, 100)
	req := newRequest(t, server.URL+"/data?x=1")

	got, err := FetchCached(server.Client(), cache, req.URL.String(), req, 5*time.Second, decodeString)
	if err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	if got != "payload" {
		t.Errorf("result = %q, want %q", got, "payload")
	}

	got, err = FetchCached(server.Client(), cache, server.URL+"/data?x=1", newRequest(t, server.URL+"/data?x=1"), 5*time.Second, decodeString)
	if err != nil {
		t.Fatalf("second fetch: %v", err)
	}
	if got != "payload" {
		t.Errorf("cached result = %q, want %q", got, "payload")
	}
	if calls != 1 {
		t.Errorf("server calls = %d, want 1 (cache should prevent the second)", calls)
	}

	if _, err := FetchCached(server.Client(), cache, server.URL+"/data?x=2", newRequest(t, server.URL+"/data?x=2"), 5*time.Second, decodeString); err != nil {
		t.Fatalf("third fetch: %v", err)
	}
	if calls != 2 {
		t.Errorf("server calls = %d, want 2 (different URL must not hit the cache)", calls)
	}
}

// TestFetchDoesNotCache guards the uncached variant: every call performs an
// outbound request, results are never stored or reused.
func TestFetchDoesNotCache(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()

	for i := 1; i <= 2; i++ {
		got, err := Fetch(server.Client(), newRequest(t, server.URL+"/data?x=1"), 5*time.Second, decodeString)
		if err != nil {
			t.Fatalf("fetch %d: %v", i, err)
		}
		if got != "payload" {
			t.Errorf("fetch %d: result = %q, want %q", i, got, "payload")
		}
	}
	if calls != 2 {
		t.Errorf("server calls = %d, want 2 (Fetch must not cache)", calls)
	}
}

func TestFetchStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := Fetch(server.Client(), newRequest(t, server.URL), 5*time.Second, decodeString)
	var statusErr *StatusError
	if !errors.As(err, &statusErr) {
		t.Fatalf("error = %v, want *StatusError", err)
	}
	if statusErr.Code != http.StatusUnauthorized {
		t.Errorf("StatusError.Code = %d, want 401", statusErr.Code)
	}
}

func TestFetchCachedStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := FetchCached(server.Client(), httpcache.New(time.Minute, 100), server.URL, newRequest(t, server.URL), 5*time.Second, decodeString)
	var statusErr *StatusError
	if !errors.As(err, &statusErr) {
		t.Fatalf("error = %v, want *StatusError", err)
	}
	if statusErr.Code != http.StatusUnauthorized {
		t.Errorf("StatusError.Code = %d, want 401", statusErr.Code)
	}
	if msg := statusErr.Error(); msg != "api returned status 401" {
		t.Errorf("StatusError.Error() = %q, want %q", msg, "api returned status 401")
	}
}

func TestFetchCachedTransportError(t *testing.T) {
	// Cancelled context fails the request deterministically, before any
	// network: http.Client.Do returns a *url.Error wrapping the context
	// error. FetchCached must wrap it in *FetchError.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:1/unreachable", nil)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}

	_, err = FetchCached(http.DefaultClient, httpcache.New(time.Minute, 100), req.URL.String(), req, 5*time.Second, decodeString)
	var fetchErr *FetchError
	if !errors.As(err, &fetchErr) {
		t.Fatalf("error = %v, want *FetchError", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("FetchError should unwrap to the context error, got: %v", err)
	}
}

func TestFetchCachedDecodeErrorPassthrough(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()

	decodeErr := errors.New("decode failed")
	_, err := FetchCached(server.Client(), httpcache.New(time.Minute, 100), server.URL, newRequest(t, server.URL), 5*time.Second,
		func(io.Reader) (string, error) { return "", decodeErr })
	if !errors.Is(err, decodeErr) {
		t.Errorf("error = %v, want the raw decode error (unwrapped)", err)
	}
	var fetchErr *FetchError
	if errors.As(err, &fetchErr) {
		t.Error("decode errors must not be wrapped in FetchError")
	}
}

func TestFetchCachedTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte("late"))
	}))
	defer server.Close()

	start := time.Now()
	_, err := FetchCached(server.Client(), httpcache.New(time.Minute, 100), server.URL, newRequest(t, server.URL), 50*time.Millisecond, decodeString)
	var fetchErr *FetchError
	if !errors.As(err, &fetchErr) {
		t.Fatalf("error = %v, want *FetchError on timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 250*time.Millisecond {
		t.Errorf("timeout took %v, want well under the server's 300ms sleep", elapsed)
	}
}

// captureHandler is a slog.Handler that records every record, for tests
// asserting on debug log output. Not parallel-safe by design: tests swap
// slog.Default and restore it, and this package's tests never run in
// parallel.
type captureHandler struct {
	mu      *sync.Mutex
	records *[]slog.Record
}

func (h *captureHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }
func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	*h.records = append(*h.records, r.Clone())
	h.mu.Unlock()
	return nil
}
func (h *captureHandler) WithAttrs(_ []slog.Attr) slog.Handler { return h }
func (h *captureHandler) WithGroup(_ string) slog.Handler      { return h }

// TestFetchCachedDebugLogsOutboundRequest guards the old-app parity rule
// (src/lib/server/fetch.ts: console.debug('fetch', input)): every actual
// outbound request is listed in the debug log, cache hits are not.
func TestFetchCachedDebugLogsOutboundRequest(t *testing.T) {
	var mu sync.Mutex
	var records []slog.Record
	old := slog.Default()
	slog.SetDefault(slog.New(&captureHandler{mu: &mu, records: &records}))
	defer slog.SetDefault(old)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()

	cache := httpcache.New(time.Minute, 100)
	url := server.URL + "/data?x=1"
	if _, err := FetchCached(server.Client(), cache, url, newRequest(t, url), 5*time.Second, decodeString); err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	// Cache hit: no outbound request, so no additional log record.
	if _, err := FetchCached(server.Client(), cache, url, newRequest(t, url), 5*time.Second, decodeString); err != nil {
		t.Fatalf("cached fetch: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(records) != 1 {
		t.Fatalf("log records = %d, want 1 (only the actual request)", len(records))
	}
	rec := records[0]
	if rec.Message != "fetch" {
		t.Errorf("record message = %q, want \"fetch\"", rec.Message)
	}
	var gotURL string
	rec.Attrs(func(a slog.Attr) bool {
		if a.Key == "url" {
			gotURL = a.Value.String()
		}
		return true
	})
	if gotURL != url {
		t.Errorf("logged url = %q, want %q", gotURL, url)
	}
}

// TestFetchErrorMessage documents the security-relevant property that
// FetchError's message embeds the full request URL (which can contain
// secrets like API keys). Callers must never echo it to clients — this
// test exists so the property is explicit and guarded.
func TestFetchErrorMessageEmbedsURL(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com/data?appid=SECRET", nil)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}

	_, err = FetchCached(http.DefaultClient, httpcache.New(time.Minute, 100), req.URL.String(), req, 5*time.Second, decodeString)
	if err == nil || !strings.Contains(err.Error(), "appid=SECRET") {
		t.Errorf("FetchError message should embed the request URL (callers must not echo it), got: %v", err)
	}
}

func TestFetchResponseBodyLimit(t *testing.T) {
	// security regression: outbound response bodies were unbounded — a
	// malicious upstream could stream unlimited data (memory DoS). Bodies
	// are now capped at maxResponseBytes.

	// over the limit: fetch fails with errBodyTooLarge
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(make([]byte, maxResponseBytes+1))
	}))
	defer big.Close()
	_, err := Fetch(big.Client(), newRequest(t, big.URL), 5*time.Second, decodeString)
	if !errors.Is(err, errBodyTooLarge) {
		t.Fatalf("over-limit body: err = %v, want errBodyTooLarge", err)
	}

	// exactly at the limit: succeeds (no false positive at the boundary)
	exact := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(make([]byte, maxResponseBytes))
	}))
	defer exact.Close()
	got, err := Fetch(exact.Client(), newRequest(t, exact.URL), 5*time.Second, decodeString)
	if err != nil {
		t.Fatalf("at-limit body: %v", err)
	}
	if len(got) != maxResponseBytes {
		t.Fatalf("at-limit body: got %d bytes, want %d", len(got), maxResponseBytes)
	}

	// well under the limit: unchanged behavior
	small := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer small.Close()
	got, err = Fetch(small.Client(), newRequest(t, small.URL), 5*time.Second, decodeString)
	if err != nil || got != "payload" {
		t.Fatalf("small body: got %q, err %v", got, err)
	}
}
