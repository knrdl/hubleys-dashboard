package search

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"hubleys/internal/httpclient/httpcache"
	"hubleys/internal/sysconfig"
)

func TestHandler_NoUser(t *testing.T) {
	cfg := testSysconfig()
	sysSrv := sysconfig.NewServer(cfg)
	// call the handler directly, without user.Middleware: the request
	// then has no user in its context and the handler must 500
	h := Handler(sysSrv, httpcache.New(5*time.Minute, 0), nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url=https://duckduckgo.com/ac/&query=x", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500 (user middleware not installed)", rec.Code)
	}
}

func TestHandler_InvalidAutocompleteURL(t *testing.T) {
	cfg := testSysconfig()
	// the engine's autocomplete_url is matched verbatim, so configure the
	// unparseable value itself; url.Parse then fails -> 400
	cfg.SearchEngines[0].AutocompleteURL = "://no-scheme"
	sysSrv := sysconfig.NewServer(cfg)
	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), nil))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+url.QueryEscape("://no-scheme")+"&query=x", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (invalid autocomplete_url)", rec.Code)
	}
}

// errTransport fails every request, simulating an unreachable provider.
type errTransport struct{}

func (errTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection refused")
}

func TestHandler_ProviderUnreachable(t *testing.T) {
	cfg := testSysconfig()
	sysSrv := sysconfig.NewServer(cfg)
	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), &http.Client{Transport: errTransport{}}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url=https://duckduckgo.com/ac/&query=x", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502 (provider unreachable)", rec.Code)
	}
}
