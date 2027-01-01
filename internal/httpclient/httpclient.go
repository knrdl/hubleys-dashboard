package httpclient

import (
	"context"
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

	return decode(res.Body)
}

// FetchCached is the caching variant of Fetch: cache check → Fetch → cache
// store. The request URL serves as the cache key.
//
// Cache hits return without an outbound request, so nothing is logged for
// them. Same errors as Fetch.
func FetchCached[T any](httpClient *http.Client, cache *httpcache.Cache, req *http.Request, timeout time.Duration, decode func(io.Reader) (T, error)) (T, error) {
	cacheKey := req.URL.String()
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
