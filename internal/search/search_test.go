package search

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/httpclient"
	"hubleys/internal/httpclient/httpcache"
	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
)

func testSysconfig() *sysconfig.FileSysconfig {
	return &sysconfig.FileSysconfig{
		SearchEngines: []*sysconfig.SearchEngine{
			{
				Title:           "DuckDuckGo",
				SearchURL:       "https://duckduckgo.com/",
				AutocompleteURL: "https://duckduckgo.com/ac/",
				Allow:           sysconfig.AccessRule{Bool: true},
			},
			{
				Title:           "AdminOnly",
				SearchURL:       "https://admin.example.com/",
				AutocompleteURL: "https://admin.example.com/ac/",
				Allow:           sysconfig.AccessRule{Rules: []string{"group:admins"}},
			},
			{
				Title:           "NoAuth",
				SearchURL:       "https://noauth.example.com/",
				AutocompleteURL: "https://noauth.example.com/ac/",
				Allow:           sysconfig.AccessRule{Bool: false},
			},
		},
	}
}

func testEnvConfig() *envconfig.Config {
	return &envconfig.Config{
		HTTPHeaderUserID:   "Remote-User",
		HTTPHeaderUsername: "Remote-Name",
		HTTPHeaderEmail:    "Remote-Email",
		HTTPHeaderGroups:   "Remote-Groups",
	}
}

func setupMux(handler http.HandlerFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /search/autocomplete", handler)
	return user.Middleware(testEnvConfig(), mux)
}

func TestHandler_MissingParams(t *testing.T) {
	sysSrv := sysconfig.NewServer(testSysconfig())
	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), nil))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url=https://duckduckgo.com/ac/", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
	}
}

func TestHandler_SSRFProtection(t *testing.T) {
	sysSrv := sysconfig.NewServer(testSysconfig())
	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), nil))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url=https://evil.example.com/steal&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d (SSRF protection)", rec.Code, http.StatusForbidden)
	}
}

func TestHandler_EngineNotAllowedForUser(t *testing.T) {
	sysSrv := sysconfig.NewServer(testSysconfig())
	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), nil))

	// AdminOnly engine requires group:admins, alice is not admin
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url=https://admin.example.com/ac/&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	req.Header.Set("Remote-Groups", "users")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestHandler_EngineDisabled(t *testing.T) {
	sysSrv := sysconfig.NewServer(testSysconfig())
	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), nil))

	// NoAuth engine has allow: false
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url=https://noauth.example.com/ac/&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestHandler_AdminCanUseAdminEngine(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`["test",["test1","test2","test3"]]`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	cfg.SearchEngines[1].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=test", nil)
	req.Header.Set("Remote-User", "admin")
	req.Header.Set("Remote-Groups", "admins")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d, body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func TestHandler_DuckDuckGoFormat(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "hello" {
			t.Errorf("q param = %q, want hello", r.URL.Query().Get("q"))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`["hello",["hello world","hello there","hello kitty"]]`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=hello", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var suggestions []string
	if err := json.NewDecoder(rec.Body).Decode(&suggestions); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if len(suggestions) != 3 {
		t.Errorf("got %d suggestions, want 3", len(suggestions))
	}
	if suggestions[0] != "hello world" {
		t.Errorf("suggestions[0] = %q, want %q", suggestions[0], "hello world")
	}
}

func TestHandler_SuggestionsObjectFormat(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"suggestions":[{"text":"foo"},{"text":"bar"},"baz"]}`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var suggestions []string
	if err := json.NewDecoder(rec.Body).Decode(&suggestions); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if len(suggestions) != 3 {
		t.Errorf("got %d suggestions, want 3", len(suggestions))
	}
}

func TestHandler_PhraseFormat(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[{"phrase":"apple"},{"phrase":"application"}]`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=app", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var suggestions []string
	if err := json.NewDecoder(rec.Body).Decode(&suggestions); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if len(suggestions) != 2 || suggestions[0] != "apple" {
		t.Errorf("suggestions = %v, want [apple application]", suggestions)
	}
}

func TestHandler_PlainStringArrayFormat(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`["foo","bar","baz"]`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var suggestions []string
	if err := json.NewDecoder(rec.Body).Decode(&suggestions); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if len(suggestions) != 3 {
		t.Errorf("got %d suggestions, want 3", len(suggestions))
	}
}

func TestHandler_GoogleStyleFormat(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`["test",["test1","test2"],"ignored","ignored"]`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var suggestions []string
	if err := json.NewDecoder(rec.Body).Decode(&suggestions); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if len(suggestions) != 2 {
		t.Errorf("got %d suggestions, want 2", len(suggestions))
	}
}

func TestHandler_ProviderError(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal error"))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusGatewayTimeout {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusGatewayTimeout)
	}
}

func TestHandler_UnknownFormat(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"unknown":"format"}`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	// Generic client message — the detailed error (which can embed the
	// request URL) goes to the server log only (security finding).
	if !strings.Contains(rec.Body.String(), "invalid search provider response") {
		t.Errorf("body should carry the generic message, got: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "format not implemented") {
		t.Errorf("body must not leak the detailed error, got: %s", rec.Body.String())
	}
}

func TestHandler_NoCacheHeaders(t *testing.T) {
	headerCaptured := false
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cache-Control") == "no-cache" && r.Header.Get("Pragma") == "no-cache" {
			headerCaptured = true
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`["test",["a","b"]]`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	client := &http.Client{Timeout: 5 * time.Second}
	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), client))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if !headerCaptured {
		t.Error("no-cache headers were not sent to provider")
	}
}

func TestHandler_CacheHit(t *testing.T) {
	callCount := 0
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`["test",["a","b"]]`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=test", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("first request: status = %d, want %d", rec.Code, http.StatusOK)
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1", callCount)
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=test", nil)
	req2.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("second request: status = %d, want %d", rec2.Code, http.StatusOK)
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1 (cache should prevent second provider request)", callCount)
	}

	var suggestions []string
	if err := json.NewDecoder(rec2.Body).Decode(&suggestions); err != nil {
		t.Fatalf("failed to decode cached response: %v", err)
	}
	if len(suggestions) != 2 {
		t.Errorf("got %d suggestions, want 2", len(suggestions))
	}
}

func TestHandler_CacheDifferentQuery(t *testing.T) {
	callCount := 0
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`["test",["a","b"]]`))
	}))
	defer mockServer.Close()

	cfg := testSysconfig()
	cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
	sysSrv := sysconfig.NewServer(cfg)

	h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=foo", nil)
	req.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec, req)

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=bar", nil)
	req2.Header.Set("Remote-User", "alice")
	h.ServeHTTP(rec2, req2)

	if callCount != 2 {
		t.Errorf("callCount = %d, want 2 (different queries should have different cache keys)", callCount)
	}
}

// TestProviderErrorNoLeak guards the security fix: a transport failure
// whose error chain embeds the full request URL (provider URL + the
// user's search term) must not reach the client — generic message only,
// details go to the server log.
func TestProviderErrorNoLeak(t *testing.T) {
	secretURL := "https://provider.example.com/ac?query=secret-term"
	fetchErr := &httpclient.FetchError{Err: &url.Error{
		Op:  "Get",
		URL: secretURL,
		Err: errors.New("dial tcp: connection refused"),
	}}

	rec := httptest.NewRecorder()
	providerError(rec, fetchErr)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadGateway)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "search provider unreachable") {
		t.Errorf("body should carry the generic message, got: %s", body)
	}
	for _, leak := range []string{"secret-term", "provider.example.com", "connection refused"} {
		if strings.Contains(body, leak) {
			t.Errorf("body leaks %q: %s", leak, body)
		}
	}
}

// TestHandler_AutocompleteParameter guards the dedicated
// autocomplete_parameter field (user decision): the proxy sends the
// engine's AutocompleteParam() — default "q", independent of the search
// form's SearchParam().
func TestHandler_AutocompleteParameter(t *testing.T) {
	newServer := func(t *testing.T, wantParam string) *httptest.Server {
		t.Helper()
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := r.URL.Query().Get(wantParam); got != "hello" {
				t.Errorf("param %q = %q, want hello (full query: %s)", wantParam, got, r.URL.RawQuery)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`["hello",["hello world"]]`))
		}))
	}

	request := func(t *testing.T, h http.Handler, url string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.Header.Set("Remote-User", "alice")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want %d, body: %s", rec.Code, http.StatusOK, rec.Body.String())
		}
		return rec
	}

	t.Run("custom autocomplete_parameter is sent", func(t *testing.T) {
		mockServer := newServer(t, "suggest")
		defer mockServer.Close()

		cfg := testSysconfig()
		cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
		cfg.SearchEngines[0].AutocompleteParameter = "suggest"
		sysSrv := sysconfig.NewServer(cfg)

		h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))
		request(t, h, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=hello")
	})

	t.Run("default q even with custom search_parameter", func(t *testing.T) {
		// The two parameters are independent (user decision): a custom
		// search_parameter alone does not change the autocomplete default.
		mockServer := newServer(t, "q")
		defer mockServer.Close()

		cfg := testSysconfig()
		cfg.SearchEngines[0].AutocompleteURL = mockServer.URL
		cfg.SearchEngines[0].SearchParameter = "query" // search form only
		sysSrv := sysconfig.NewServer(cfg)

		h := setupMux(Handler(sysSrv, httpcache.New(5*time.Minute, 0), mockServer.Client()))
		request(t, h, "/search/autocomplete?autocomplete_url="+mockServer.URL+"&query=hello")
	})
}
