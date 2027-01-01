package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"hubleys/internal/httpclient/httpcache"
)

// StatusError indicates the upstream server responded with a non-200 status code.
type StatusError struct {
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("api returned status %d", e.Code)
}

// FetchError indicates a transport-level failure (network error, timeout, etc.).
type FetchError struct {
	Err error
}

func (e *FetchError) Error() string {
	return fmt.Sprintf("fetching: %v", e.Err)
}

func (e *FetchError) Unwrap() error {
	return e.Err
}

// maxResponseBytes bounds outbound response bodies (security finding: a
// malicious or compromised upstream could otherwise stream an unbounded
// body — memory DoS, and for calendar feeds deeply nested components that
// overflow the parser's recursion stack). 16 MiB is far above any
// legitimate weather, search, Unsplash or calendar response.
const maxResponseBytes = 16 << 20

// errBodyTooLarge is returned when an outbound response exceeds
// maxResponseBytes. The message is generic (no-leak rule).
var errBodyTooLarge = errors.New("response body exceeds limit")

// cappedReader reads from r but fails with errBodyTooLarge once more than
// max bytes have been read. One extra byte is allowed so a body of exactly
// max bytes still ends with io.EOF instead of a false-positive error.
type cappedReader struct {
	r   io.Reader
	max int64
	n   int64
}

func (c *cappedReader) Read(p []byte) (int, error) {
	if c.n > c.max {
		return 0, errBodyTooLarge
	}
	if remaining := c.max + 1 - c.n; int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.n > c.max {
		return n, errBodyTooLarge
	}
	return n, err
}

// Fetch is the generic HTTP fetch pipeline without caching: request with
// timeout → status check → decode.
//
// Request headers are preserved. The decode function handles JSON
// unmarshaling, validation, and transformation to the result type T.
//
// Errors: *StatusError for non-200 upstream responses, *FetchError for
// transport failures; decode errors pass through unwrapped.
func Fetch[T any](httpClient *http.Client, req *http.Request, timeout time.Duration, decode func(io.Reader) (T, error)) (T, error) {
	reqCtx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()

	// Old app: console.debug('fetch', input) in src/lib/server/fetch.ts —
	// every outbound request is listed in the debug log.
	slog.Debug("fetch", "url", req.URL.String())

	res, err := httpClient.Do(req.WithContext(reqCtx))
	if err != nil {
		var zero T
		return zero, &FetchError{Err: err}
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		var zero T
		return zero, &StatusError{Code: res.StatusCode}
	}

	return decode(&cappedReader{r: res.Body, max: maxResponseBytes})
}

// FetchCached is the caching variant of Fetch: cache check → Fetch → cache
// store. The caller supplies the cache key explicitly: the request URL is
// not always the right key (the calendar client strips credentials from the
// request URL but keys the cache on the original configured URL, so
// different credential sets never share an entry).
//
// Cache hits return without an outbound request, so nothing is logged for
// them. Same errors as Fetch.
func FetchCached[T any](httpClient *http.Client, cache *httpcache.Cache, cacheKey string, req *http.Request, timeout time.Duration, decode func(io.Reader) (T, error)) (T, error) {
	if cached, ok := cache.Get(cacheKey); ok {
		return cached.(T), nil
	}

	result, err := Fetch(httpClient, req, timeout, decode)
	if err != nil {
		return result, err
	}

	cache.Set(cacheKey, result)
	return result, nil
}
