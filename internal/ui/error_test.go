package ui

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/i18n"
	"hubleys/internal/securityheaders"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// TestRelBaseFor verifies the RelBase derivation for the 404 page: the
// shell's relative URLs must resolve to the root from any request depth,
// including trailing-slash paths whose base directory is the path itself.
func TestRelBaseFor(t *testing.T) {
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/", ""},
		{"/foo", ""},
		{"/foo/", "../"},
		{"/foo/bar", "../"},
		{"/a/b/c", "../../"},
		{"/a/b/c/", "../../../"},
	} {
		if got := relBaseFor(tc.path); got != tc.want {
			t.Errorf("relBaseFor(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// TestRenderStatusTemplateErrorNoLeak guards the generic-client-error rule
// for template failures: the client gets a generic message, never the
// template error detail (which names internal templates and functions).
// The detail goes to the error log.
func TestRenderStatusTemplateErrorNoLeak(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	renderStatus(rec, req, http.StatusInternalServerError, "no-such-template", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "template error") {
		t.Errorf("body should carry the generic message, got %s", body)
	}
	for _, detail := range []string{"no-such-template", "undefined", "incomplete"} {
		if strings.Contains(body, detail) {
			t.Errorf("body leaks the template error detail %q: %s", detail, body)
		}
	}
}

// TestNotFoundPage renders the 404 page through the production middleware
// chain (security headers + user) at several path depths and checks: 404
// status with CSP on the text/html response, the shared header with its
// widgets, the translated not-found message, the icon, and RelBase-derived
// URLs that resolve correctly from the request depth.
func TestNotFoundPage(t *testing.T) {
	newHandler := func(t *testing.T, cfg *userconfig.UserConfig, apiKey string) http.Handler {
		t.Helper()
		userCfgSrv, err := userconfig.NewServer(t.TempDir())
		if err != nil {
			t.Fatalf("userconfig server: %v", err)
		}
		if cfg != nil {
			if err := userCfgSrv.Set("defaultuser", cfg); err != nil {
				t.Fatalf("set config: %v", err)
			}
		}
		envCfg := &envconfig.Config{SingleUserMode: true}
		weatherClient := weather.NewClient(apiKey, time.Minute, 100, time.Second, time.Second)
		mux := http.NewServeMux()
		mux.HandleFunc("/", NotFoundHandler(userCfgSrv, weatherClient, i18n.Load()))
		return securityheaders.Middleware(user.Middleware(envCfg, mux))
	}
	get := func(h http.Handler, path, acceptLang string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if acceptLang != "" {
			req.Header.Set("Accept-Language", acceptLang)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Full widgets: clock shown, weather shown + configured + API key.
	lon, lat := 1.0, 2.0
	full := &userconfig.UserConfig{
		Weather:   userconfig.WeatherConfig{Show: true, Mode: "lonlat", Lon: &lon, Lat: &lat},
		Clock:     userconfig.ClockConfig{Show: true},
		Dashboard: userconfig.DashboardConfig{ShowSettingsText: true},
	}
	h := newHandler(t, full, "testkey")

	rec := get(h, "/nonexistent", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404, body: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/html; charset=utf-8", ct)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp == "" {
		t.Error("missing CSP header on the 404 page")
	}
	if nosniff := rec.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", nosniff)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<header class="header">`,
		`id="clock-display"`,
		`id="weather-widget"`,                    // weather placeholder (client-fetched)
		`src="static/js/widgets.min.js"`,         // widgets script (flat path: no RelBase)
		`title="Home"`,                           // center home link (IsDashboard=false)
		"Page not found",                         // en message (no Accept-Language)
		"M256 0c14.7 0 28.2 8.1 35.2 21l216 400", // triangle-exclamation icon path
		`data-rel-base=""`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("flat 404 page missing %q", want)
		}
	}
	if strings.Contains(body, "<script>") {
		t.Error("inline script on the 404 page (CSP would block it)")
	}

	// Deep path: RelBase climbs to the root so shell URLs resolve.
	rec = get(h, "/a/b/c", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deep path: status = %d, want 404", rec.Code)
	}
	body = rec.Body.String()
	for _, want := range []string{
		`data-rel-base="../../"`,
		`src="../../static/js/widgets.min.js"`,
		`href="../../static/css/common.min.css"`,
		`href="../../static/css/error.min.css"`,
		`href="../../" class="header-link" title="Home"`,
		`href="../../clock"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("deep 404 page missing %q", want)
		}
	}

	// Trailing-slash path: base directory is the path itself.
	rec = get(h, "/foo/", "")
	if !strings.Contains(rec.Body.String(), `data-rel-base="../"`) {
		t.Errorf("trailing-slash 404 page: data-rel-base = %q, want ../",
			regexp.MustCompile(`data-rel-base="([^"]*)"`).FindStringSubmatch(rec.Body.String()))
	}

	// German message via a region-tagged Accept-Language: detectLang
	// reduces "de-DE" to the base subtag "de".
	rec = get(h, "/nonexistent", "de-DE,de;q=0.9")
	body = rec.Body.String()
	if !strings.Contains(body, "Seite nicht gefunden") {
		t.Error("German 404 page missing the translated message")
	}
	if !strings.Contains(body, `<html lang="de"`) {
		t.Error("German 404 page: html lang not reduced to the base subtag")
	}

	// Widgets disabled: no clock, no weather placeholder.
	hidden := newHandler(t, &userconfig.UserConfig{}, "testkey")
	body = get(hidden, "/nonexistent", "").Body.String()
	if strings.Contains(body, `id="clock-display"`) {
		t.Error("clock widget rendered although disabled")
	}
	if strings.Contains(body, `id="weather-widget"`) {
		t.Error("weather widget rendered although not configured")
	}
	if !strings.Contains(body, `<header class="header">`) {
		t.Error("header missing on the widgets-disabled 404 page")
	}
}
