package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"hubleys/internal/calendar"
	"hubleys/internal/envconfig"
	"hubleys/internal/i18n"
	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// --- Settings pages (/settings/{page}, old app: src/routes/settings/*) ---

func settingsTestData() SettingsData {
	loc := newLocalizedData(i18n.Load(), "en")
	u := &user.Info{UserID: "alice", Lang: "en", IsAdmin: true}
	shell := newShellData()
	shell.RelBase = "../" // settings pages are nested one level deep
	return SettingsData{
		User:             u,
		Settings:         &userconfig.UserConfig{Theme: "system"},
		Tabs:             visibleSettingsTabs(u),
		ActiveTab:        "system",
		Theme:            "system",
		Version:          "1.2.3",
		BuildDate:        "2026-01-01",
		ShowWeather:      true,
		ShowClock:        true,
		ShowSettingsText: true,
		localizedData:    loc,
		shellData:        shell,
	}
}

func renderSettings(t *testing.T, data SettingsData) string {
	t.Helper()
	return renderSettingsPage(t, "settings-system", data)
}

func renderSettingsPage(t *testing.T, name string, data SettingsData) string {
	t.Helper()
	var buf strings.Builder
	if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
		t.Fatalf("render %s: %v", name, err)
	}
	return buf.String()
}

func TestSettingsPageRender(t *testing.T) {
	html := renderSettings(t, settingsTestData())

	checks := []struct {
		name string
		want string
	}{
		{"tab link relative subpath", `href="./system"`},
		{"tab active", `aria-current="page"`},
		{"tab label translated", `>System</span>`},
		{"tab icon", `class="icon"`},
		{"widgets.min.js prefixed", `src="../static/js/widgets.min.js"`},
		{"theme.min.js prefixed", `src="../static/js/theme.min.js"`},
		{"common.min.css prefixed", `href="../static/css/common.min.css"`},
		{"settings.min.css prefixed", `href="../static/css/settings.min.css"`},
		{"home link prefixed", `href="../"`},
		{"clock link prefixed", `href="../clock"`},
		{"weather placeholder prefixed", `href="../weather"`},
		{"form posts to same subpath", `method="POST" action="./system"`},
		{"theme radios", `name="theme"`},
		{"theme system radio checked", `name="theme" value="system" checked`},
		{"theme light radio", `name="theme" value="light">`},
		{"theme dark radio", `name="theme" value="dark">`},
		{"language auto radio checked", `value="auto" id="language-auto" checked`},
		{"language text input", `name="language"`},
		{"current language badge", `class="settings-lang-badge">en</span>`},
		{"save button", `class="settings-save"`},
		{"save label translated", `>Save</span>`},
		{"page title", `<title>Settings</title>`},
		{"header present", `<header class="header">`},
	}
	for _, c := range checks {
		if !strings.Contains(html, c.want) {
			t.Errorf("missing %s: %s", c.name, c.want)
		}
	}

	for _, tab := range []string{"background", "dashboard", "weather", "system", "admin", "about"} {
		if !strings.Contains(html, `href="./`+tab+`"`) {
			t.Errorf("tab %q not shown in nav", tab)
		}
	}

	if n := strings.Count(html, "<script>"); n != 0 {
		t.Errorf("found %d inline script blocks — script-src 'self' blocks them", n)
	}
	if strings.Contains(html, `style="`) {
		t.Error("rendered HTML contains an inline style attribute — blocked by CSP style-src 'self'")
	}

	// No banner without query params.
	if strings.Contains(html, "settings-message") {
		t.Error("message banner rendered without saved/error query param")
	}
}

func TestSettingsPageRenderManualLanguage(t *testing.T) {
	data := settingsTestData()
	lang := "de"
	data.Settings.Language = &lang
	data.LanguageManual = true
	data.LanguageValue = "de"
	// The badge shows the effective request language — in the real request
	// flow LanguageMiddleware has already overridden User.Lang from the
	// saved setting before the handler runs.
	data.User.Lang = "de"
	html := renderSettings(t, data)

	if !strings.Contains(html, `value="manual" id="language-manual" checked`) {
		t.Error("manual radio not checked for saved language")
	}
	if !strings.Contains(html, `name="language" value="de"`) {
		t.Error("language input not prefilled with saved language")
	}
	if !strings.Contains(html, `class="settings-lang-badge">de</span>`) {
		t.Error("current language badge does not show effective language")
	}
}

func TestSettingsMessageRender(t *testing.T) {
	data := settingsTestData()
	data.Message = &settingsMessage{Kind: "success", Icon: "circle-check", Text: "Settings saved"}
	html := renderSettings(t, data)
	if !strings.Contains(html, `class="settings-message settings-message-success" role="alert"`) {
		t.Error("success banner not rendered")
	}
	if !strings.Contains(html, "Settings saved") {
		t.Error("banner text missing")
	}

	data.Message = &settingsMessage{Kind: "error", Icon: "circle-xmark", Text: "Language code must be 2 characters."}
	html = renderSettings(t, data)
	if !strings.Contains(html, "settings-message-error") {
		t.Error("error banner not rendered")
	}
}

// testSettingsMux wires the settings routes like cmd/hubleys/main.go.
func testSettingsMux(userCfgSrv *userconfig.Server, weatherClient *weather.Client, sysSrv *sysconfig.Server, envCfg *envconfig.Config) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /settings", SettingsRedirectHandler(userCfgSrv, i18n.Load()))
	mux.HandleFunc("GET /settings/{page}", SettingsHandler(userCfgSrv, weatherClient, i18n.Load(), "test", "test-date", envCfg))
	calendarClient := calendar.NewClient(time.Minute, 100, time.Second, time.Second)
	mux.HandleFunc("POST /settings/{page}", SettingsSaveHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, i18n.Load(), envCfg))
	return mux
}

func TestSettingsRoutes(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{SingleUserMode: true}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	// /settings serves the interstitial (AGENTS.md): a minimal standalone
	// page — no header, no widgets.js — but the shared head-open/head-close/
	// bg-layers defines still apply (theme, background).
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/settings: status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<meta http-equiv="refresh" content="0; url=settings/background">`,
		`href="settings/background"`,
		`src="static/js/settings-redirect.min.js"`,
		`src="static/js/theme.min.js"`,
		`class="bg-layer"`,
		"Redirecting to your settings",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/settings interstitial: %q missing", want)
		}
	}
	for _, unwanted := range []string{`<header class="header">`, "widgets.js", `class="page"`} {
		if strings.Contains(body, unwanted) {
			t.Errorf("/settings interstitial: %q must not render (minimal page without header, user decision)", unwanted)
		}
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/system", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/settings/system: status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `action="./system"`) {
		t.Error("/settings/system: form not rendered")
	}

	// Weather tab renders — without an API key it shows the
	// not-configured error instead of the form (old app parity).
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/weather", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/settings/weather: status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Weather service is not configured") {
		t.Error("/settings/weather: not-configured message missing without API key")
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/dashboard", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/settings/dashboard: status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `action="./dashboard"`) {
		t.Error("/settings/dashboard: form not rendered")
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/admin", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/settings/admin: status = %d, want 200", rec.Code)
	}
	admin := rec.Body.String()
	for _, want := range []string{`action="./admin"`, "Reload application", "defaultuser", "Is admin"} {
		if !strings.Contains(admin, want) {
			t.Errorf("/settings/admin: missing %q", want)
		}
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/about", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/settings/about: status = %d, want 200", rec.Code)
	}
	about := rec.Body.String()
	for _, want := range []string{
		"test", "test-date",
		"Icons by Font Awesome",
		`href="https://fontawesome.com" target="_blank" rel="noopener noreferrer"`,
		"l82.7 0-201.4 201.4", // arrow-up-right-from-square icon path fragment
		"settings-about-title-row",
		`class="settings-about-repo"`,
		`href="https://github.com/knrdl/hubleys-dashboard" target="_blank" rel="noopener noreferrer"`,
		">hubleys</span>", // title link label
	} {
		if !strings.Contains(about, want) {
			t.Errorf("/settings/about: missing %q", want)
		}
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/background", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/settings/background: status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `action="./background"`) {
		t.Error("/settings/background: form not rendered")
	}
	if !strings.Contains(rec.Body.String(), `href="./background" class="settings-tab" aria-current="page"`) {
		t.Error("/settings/background: page does not highlight its tab")
	}

	// Unknown tab renders the 404 page (GET and POST) — same page as
	// the mux catch-all, with RelBase for the settings depth.
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, "/settings/bogus", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s /settings/bogus: status = %d, want 404", method, rec.Code)
		}
		body := rec.Body.String()
		for _, want := range []string{
			`<header class="header">`,
			"Page not found",
			`data-rel-base="../"`,
			`src="../static/js/widgets.min.js"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s /settings/bogus: 404 page missing %q", method, want)
			}
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("%s /settings/bogus: Content-Type = %q, want text/html", method, ct)
		}
	}
}

func TestSettingsSave(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{SingleUserMode: true}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/settings/system", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	rec := post("theme=dark&language-mode=manual&language=de")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/settings/system?saved=1" {
		t.Errorf("save: Location = %q, want /settings/system?saved=1", loc)
	}
	saved := userCfgSrv.Get("defaultuser")
	if saved.Theme != "dark" {
		t.Errorf("saved theme = %q, want dark", saved.Theme)
	}
	if saved.Language == nil || *saved.Language != "de" {
		t.Errorf("saved language = %v, want de", saved.Language)
	}

	// Auto language mode clears the setting.
	rec = post("theme=light&language-mode=auto")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("auto save: status = %d, want 303", rec.Code)
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Theme != "light" || saved.Language != nil {
		t.Errorf("auto save: theme = %q, language = %v; want light, nil", saved.Theme, saved.Language)
	}

	// Invalid language code: redirect with error, config unchanged.
	rec = post("theme=dark&language-mode=manual&language=english")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("invalid language: status = %d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/settings/system?error=language" {
		t.Errorf("invalid language: Location = %q, want /settings/system?error=language", loc)
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Theme != "light" {
		t.Errorf("invalid language save changed theme to %q", saved.Theme)
	}

	// Invalid theme: fail fast, no redirect.
	rec = post("theme=bogus&language-mode=auto")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid theme: status = %d, want 400", rec.Code)
	}
}

func TestSettingsSavedMessage(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{SingleUserMode: true}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/system?saved=1", nil))
	if !strings.Contains(rec.Body.String(), "Settings saved") {
		t.Error("saved banner not rendered for ?saved=1")
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/system?error=language", nil))
	if !strings.Contains(rec.Body.String(), "Language code must be 2 characters.") {
		t.Error("error banner not rendered for ?error=language")
	}
}

// TestSettingsLinksResolve extracts every href/src/action from the rendered
// settings page and proves they are relative and resolve correctly from the
// nested page URL — using the same RFC 3986 resolution the browser applies.
// This guards the RelBase prefix mechanism for nested pages.
func TestSettingsLinksResolve(t *testing.T) {
	html := renderSettings(t, settingsTestData())
	base, err := url.Parse("http://example.com/settings/system")
	if err != nil {
		t.Fatal(err)
	}

	wantPath := map[string]string{
		"./system":                       "/settings/system", // tab link + form action
		"./background":                   "/settings/background",
		"./dashboard":                    "/settings/dashboard",
		"./weather":                      "/settings/weather",
		"./admin":                        "/settings/admin",
		"./about":                        "/settings/about",
		"../":                            "/",        // home link
		"../clock":                       "/clock",   // clock widget
		"../weather":                     "/weather", // weather placeholder
		"../static/js/theme.min.js":      "/static/js/theme.min.js",
		"../static/js/widgets.min.js":    "/static/js/widgets.min.js",
		"../static/js/prefetch.min.js":   "/static/js/prefetch.min.js",   // link prefetching (page-foot)
		"../static/js/settings.min.js":   "/static/js/settings.min.js",   // tab recorder (settings-nav)
		"../static/css/common.min.css":   "/static/css/common.min.css",   // shared head-close stylesheet
		"../static/css/settings.min.css": "/static/css/settings.min.css", // page stylesheet (settings-head)
		"../favicon":                     "/favicon",                     // favicon link (head-close)
	}

	linkRe := regexp.MustCompile(`(?:href|src|action)="([^"]+)"`)
	matches := linkRe.FindAllStringSubmatch(html, -1)
	if len(matches) == 0 {
		t.Fatal("no links found in rendered settings page")
	}
	seen := map[string]bool{}
	for _, m := range matches {
		raw := m[1]
		if strings.HasPrefix(raw, "/") {
			t.Errorf("link %q is absolute, want relative (subpath-safe)", raw)
			continue
		}
		ref, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		got := base.ResolveReference(ref).Path
		want, ok := wantPath[raw]
		if !ok {
			t.Errorf("unexpected link %q resolves to %s", raw, got)
			continue
		}
		if got != want {
			t.Errorf("link %q resolves to %s, want %s", raw, got, want)
		}
		seen[raw] = true
	}
	for raw := range wantPath {
		if !seen[raw] {
			t.Errorf("expected link %q not found in rendered page", raw)
		}
	}
}

// --- Weather settings page (old app: settings/weather/+page.svelte) ---

func TestSettingsWeatherPageRender(t *testing.T) {
	data := settingsTestData()
	data.ActiveTab = "weather"
	data.WeatherProviderConfigured = true
	data.WeatherMode = "zip"
	data.WeatherZip = "12345"
	data.WeatherCountry = "us"
	data.WeatherUnits = "metric"
	html := renderSettingsPage(t, "settings-weather", data)

	checks := []struct {
		name string
		want string
	}{
		{"form posts to same subpath", `method="POST" action="./weather"`},
		{"zip mode checked", `value="zip" id="weather-mode-zip" checked`},
		{"lonlat mode unchecked", `value="lonlat" id="weather-mode-lonlat">`},
		{"zip input prefilled", `name="zip_code" value="12345"`},
		{"country input prefilled", `name="country_code" value="us"`},
		{"lon input present", `name="lon" id="weather-lon"`},
		{"lat input present", `name="lat" id="weather-lat"`},
		{"detect container with i18n label", `id="weather-detect" data-label="Detect your current position"`},
		{"geolocation error hidden by default", `id="weather-detect-error" class="settings-message settings-message-error" role="alert" hidden`},
		{"units metric checked", `value="metric" checked`},
		{"units imperial unchecked", `value="imperial">`},
		{"unit symbol C", `<span class="settings-unit-symbol">°C</span>`},
		{"unit symbol F", `<span class="settings-unit-symbol">°F</span>`},
		{"unit name", `<span class="settings-unit-name">metric</span>`},
		{"page script prefixed", `src="../static/js/settings-weather.min.js"`},
		{"not-configured message absent", `action="./weather"`},
	}
	for _, c := range checks {
		if !strings.Contains(html, c.want) {
			t.Errorf("missing %s: %s", c.name, c.want)
		}
	}
	if strings.Contains(html, "Weather service is not configured") {
		t.Error("not-configured message rendered although provider is configured")
	}
	if strings.Contains(html, `style="`) {
		t.Error("rendered HTML contains an inline style attribute — blocked by CSP")
	}
	if n := strings.Count(html, "<script>"); n != 0 {
		t.Errorf("found %d inline script blocks — script-src 'self' blocks them", n)
	}
}

func TestSettingsWeatherPageRenderLonLat(t *testing.T) {
	data := settingsTestData()
	data.ActiveTab = "weather"
	data.WeatherProviderConfigured = true
	data.WeatherMode = "lonlat"
	data.WeatherLon = "13.4"
	data.WeatherLat = "52.5"
	data.WeatherHasLonLat = true
	data.WeatherUnits = "imperial"
	lon, lat := 13.4, 52.5
	data.Settings.Weather.Lon = &lon
	data.Settings.Weather.Lat = &lat
	html := renderSettingsPage(t, "settings-weather", data)

	for _, want := range []string{
		`value="lonlat" id="weather-mode-lonlat" checked`,
		`name="lon" id="weather-lon" value="13.4"`,
		`name="lat" id="weather-lat" value="52.5"`,
		// html/template leaves & raw in href URLs (verified)
		`href="https://www.openstreetmap.org/?mlat=52.5&mlon=13.4&zoom=13"`,
		`class="settings-lang-badge">13.4, 52.5</span>`,
		`value="imperial" checked`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestSettingsWeatherPageRenderNotConfigured(t *testing.T) {
	data := settingsTestData()
	data.ActiveTab = "weather"
	data.WeatherProviderConfigured = false
	html := renderSettingsPage(t, "settings-weather", data)

	if !strings.Contains(html, "Weather service is not configured") {
		t.Error("not-configured message missing")
	}
	if !strings.Contains(html, "settings-message-error") {
		t.Error("not-configured message is not an error banner")
	}
	if strings.Contains(html, `action="./weather"`) {
		t.Error("form rendered although no API key is configured")
	}
}

func TestSettingsSaveWeather(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("key", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{SingleUserMode: true}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/settings/weather", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	rec := post("mode=zip&units=imperial&zip_code=12345&country_code=us")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("zip save: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/settings/weather?saved=1" {
		t.Errorf("zip save: Location = %q", loc)
	}
	saved := userCfgSrv.Get("defaultuser")
	if saved.Weather.Mode != "zip" || saved.Weather.Units != "imperial" {
		t.Errorf("saved mode/units = %q/%q", saved.Weather.Mode, saved.Weather.Units)
	}
	if saved.Weather.ZipCode == nil || *saved.Weather.ZipCode != "12345" ||
		saved.Weather.CountryCode == nil || *saved.Weather.CountryCode != "us" {
		t.Errorf("saved zip/country = %v/%v", saved.Weather.ZipCode, saved.Weather.CountryCode)
	}

	// Empty zip field: error redirect, config unchanged.
	rec = post("mode=zip&units=metric&zip_code=&country_code=us")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("empty zip: status = %d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/settings/weather?error=weather-empty" {
		t.Errorf("empty zip: Location = %q", loc)
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Weather.Units != "imperial" {
		t.Errorf("failed save changed units to %q", saved.Weather.Units)
	}

	// Valid lonlat save; the zip fields of the other mode are kept
	// (old app persists the whole config, switching modes never cleared).
	rec = post("mode=lonlat&units=metric&lon=13.4&lat=52.5")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("lonlat save: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Weather.Lon == nil || *saved.Weather.Lon != 13.4 || saved.Weather.Lat == nil || *saved.Weather.Lat != 52.5 {
		t.Errorf("saved lon/lat = %v/%v", saved.Weather.Lon, saved.Weather.Lat)
	}
	if saved.Weather.ZipCode == nil || *saved.Weather.ZipCode != "12345" {
		t.Errorf("lonlat save clobbered zip code: %v", saved.Weather.ZipCode)
	}

	// Invalid lon: error redirect, config unchanged.
	rec = post("mode=lonlat&units=metric&lon=abc&lat=52.5")
	if loc := rec.Header().Get("Location"); loc != "/settings/weather?error=weather-geolocation" {
		t.Errorf("invalid lon: Location = %q", loc)
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Weather.Lon == nil || *saved.Weather.Lon != 13.4 {
		t.Errorf("failed save changed lon to %v", saved.Weather.Lon)
	}

	// Invalid mode / units: fail fast with 400.
	for _, body := range []string{
		"mode=bogus&units=metric",
		"mode=zip&units=kelvin&zip_code=1&country_code=us",
	} {
		rec = post(body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("post %q: status = %d, want 400", body, rec.Code)
		}
	}

	// Clearing both fields of the active mode is allowed (user decision:
	// either both filled or both empty — the old app rejected empty
	// fields in its client-side submit check).
	rec = post("mode=zip&units=metric&zip_code=&country_code=")
	if loc := rec.Header().Get("Location"); loc != "/settings/weather?saved=1" {
		t.Errorf("clear zip: Location = %q, want saved=1", loc)
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Weather.ZipCode != nil || saved.Weather.CountryCode != nil {
		t.Errorf("clear zip: saved zip/country = %v/%v, want nil", saved.Weather.ZipCode, saved.Weather.CountryCode)
	}
	if saved.Weather.Lon == nil || *saved.Weather.Lon != 13.4 {
		t.Errorf("clear zip clobbered the other mode's lon: %v", saved.Weather.Lon)
	}
	if saved.Weather.IsConfigured() {
		t.Error("cleared zip mode must be not configured")
	}

	// Half-filled still errors, config unchanged.
	rec = post("mode=zip&units=metric&zip_code=12345&country_code=")
	if loc := rec.Header().Get("Location"); loc != "/settings/weather?error=weather-empty" {
		t.Errorf("half-filled zip: Location = %q", loc)
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Weather.ZipCode != nil {
		t.Errorf("half-filled zip save changed zip to %v", *saved.Weather.ZipCode)
	}

	// Clearing lonlat works the same way.
	rec = post("mode=lonlat&units=metric&lon=&lat=")
	if loc := rec.Header().Get("Location"); loc != "/settings/weather?saved=1" {
		t.Errorf("clear lonlat: Location = %q, want saved=1", loc)
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Weather.Lon != nil || saved.Weather.Lat != nil {
		t.Errorf("clear lonlat: saved lon/lat = %v/%v, want nil", saved.Weather.Lon, saved.Weather.Lat)
	}
	if saved.Weather.IsConfigured() {
		t.Error("cleared lonlat mode must be not configured")
	}

	// Half-filled lonlat still errors, config unchanged.
	rec = post("mode=lonlat&units=metric&lon=13.4&lat=")
	if loc := rec.Header().Get("Location"); loc != "/settings/weather?error=weather-geolocation" {
		t.Errorf("half-filled lonlat: Location = %q", loc)
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Weather.Lon != nil {
		t.Errorf("half-filled lonlat save changed lon to %v", *saved.Weather.Lon)
	}
}

// --- Dashboard settings page (old app: settings/dashboard/+page.svelte) ---

func TestSettingsDashboardPageRender(t *testing.T) {
	data := settingsTestData()
	data.ActiveTab = "dashboard"
	data.Settings.Tiles.Layout = "wide"
	data.Settings.Tiles.Position = "split"
	data.Settings.Calendar.Show = true
	data.Settings.Clock.Show = false
	data.Settings.Searchbar.Show = true
	data.Settings.Weather.Show = false
	data.Settings.Dashboard.ShowSettingsText = true
	html := renderSettingsPage(t, "settings-dashboard", data)

	checks := []struct {
		name string
		want string
	}{
		{"form posts to same subpath", `method="POST" action="./dashboard"`},
		{"layout wide checked", `name="layout" value="wide" checked`},
		{"layout center unchecked", `name="layout" value="center">`},
		{"position split checked", `name="position" value="split" checked`},
		{"position top unchecked", `name="position" value="top">`},
		{"calendar toggle checked", `name="calendar-show" checked`},
		{"clock toggle unchecked", `name="clock-show">`},
		{"searchbar toggle checked", `name="searchbar-show" checked`},
		{"weather toggle unchecked", `name="weather-show">`},
		{"settings text toggle checked", `name="show-settings-text" checked`},
		{"toggle label translated", `>Show Calendar</span>`},
		{"layout visualizer", `class="tiles-viz tiles-viz-layout"`},
		{"position visualizer", `class="tiles-viz tiles-viz-pos tiles-viz-top"`},
		{"split visualizer extras", `class="tiles-viz-header"`},
	}
	for _, c := range checks {
		if !strings.Contains(html, c.want) {
			t.Errorf("missing %s: %s", c.name, c.want)
		}
	}

	// 10 dots per layout visualizer (2) + 8 per position visualizer (3).
	if n := strings.Count(html, `class="tiles-viz-dot"`); n != 44 {
		t.Errorf("tiles-viz-dot count = %d, want 44", n)
	}
	if strings.Contains(html, `style="`) {
		t.Error("rendered HTML contains an inline style attribute — blocked by CSP")
	}
}

func TestSettingsSaveDashboard(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{SingleUserMode: true}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/settings/dashboard", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Valid save; unchecked checkboxes submit nothing and mean false.
	rec := post("layout=wide&position=top&calendar-show=on&searchbar-show=on&show-settings-text=on")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/settings/dashboard?saved=1" {
		t.Errorf("save: Location = %q", loc)
	}
	saved := userCfgSrv.Get("defaultuser")
	if saved.Tiles.Layout != "wide" || saved.Tiles.Position != "top" {
		t.Errorf("saved tiles = %q/%q", saved.Tiles.Layout, saved.Tiles.Position)
	}
	if !saved.Calendar.Show || saved.Clock.Show || !saved.Searchbar.Show || saved.Weather.Show || !saved.Dashboard.ShowSettingsText {
		t.Errorf("saved toggles = cal:%v clock:%v search:%v weather:%v text:%v",
			saved.Calendar.Show, saved.Clock.Show, saved.Searchbar.Show, saved.Weather.Show, saved.Dashboard.ShowSettingsText)
	}

	// Invalid layout / position: fail fast with 400, config unchanged.
	for _, body := range []string{
		"layout=diagonal&position=top",
		"layout=center&position=middle",
	} {
		rec = post(body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("post %q: status = %d, want 400", body, rec.Code)
		}
	}
	saved = userCfgSrv.Get("defaultuser")
	if saved.Tiles.Layout != "wide" {
		t.Errorf("failed save changed layout to %q", saved.Tiles.Layout)
	}
}

// --- Admin settings page (old app: settings/admin/+page.svelte) ---

func TestSettingsAdminPageRender(t *testing.T) {
	data := settingsTestData()
	data.ActiveTab = "admin"
	data.User = &user.Info{
		UserID:   "alice",
		Username: "Alice",
		Email:    "alice@example.org",
		Groups:   []string{"zeta", "alpha"},
		IsAdmin:  true,
		Lang:     "en",
	}
	data.AdminGroups = "alpha, zeta" // handler sorts before joining
	html := renderSettingsPage(t, "settings-admin", data)

	for _, want := range []string{
		`method="POST" action="./admin"`,
		"Reload application",
		"Reloads system configuration in config.yml",
		"Reloads user configurations",
		"Clears HTTP caches",
		"Your authentication data",
		`class="settings-data-value">alice</span>`,
		`class="settings-data-value">Alice</span>`,
		`class="settings-data-value">alice@example.org</span>`,
		`class="settings-data-value">alpha, zeta</span>`,
		`class="settings-data-value">true</span>`, // IsAdmin renders as true/false like the old app
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, `style="`) {
		t.Error("rendered HTML contains an inline style attribute — blocked by CSP")
	}
}

func TestSettingsAdminReload(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)

	cfgPath := filepath.Join(dir, "config.yml")
	writeCfg := func(title string) {
		content := "search_engines:\n  - title: " + title + "\n    search_url: https://example.org\n    allow: true\n"
		if err := os.WriteFile(cfgPath, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	writeCfg("Before")
	initial, err := sysconfig.Load(cfgPath)
	if err != nil {
		t.Fatalf("initial load: %v", err)
	}
	sysSrv := sysconfig.NewServer(initial)

	envCfg := &envconfig.Config{SingleUserMode: true, AppConfigFile: cfgPath}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	post := func(h http.Handler) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/settings/admin", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Admin reload picks up the changed file (old app: reloadSysConfig).
	writeCfg("After")
	rec := post(handler)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("reload: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/settings/admin?reloaded=1" {
		t.Errorf("reload: Location = %q", loc)
	}
	current := sysSrv.Current()
	if len(current.SearchEngines) != 1 || current.SearchEngines[0].Title != "After" {
		t.Errorf("sysconfig not reloaded: %+v", current.SearchEngines)
	}

	// Reload with a broken config fails with 500 and keeps the old config.
	if err := os.WriteFile(cfgPath, []byte("invalid: yaml: [unclosed"), 0644); err != nil {
		t.Fatal(err)
	}
	rec = post(handler)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("broken config reload: status = %d, want 500", rec.Code)
	}
	if current = sysSrv.Current(); current.SearchEngines[0].Title != "After" {
		t.Errorf("failed reload replaced the config: %+v", current.SearchEngines)
	}
	writeCfg("After")

	// Non-admin gets 403 (old app: error(403, 'user is not admin')).
	envCfg2 := &envconfig.Config{
		HTTPHeaderUserID: "Remote-User",
		Admins:           []string{"user:boss"},
		AppConfigFile:    cfgPath,
	}
	handler2 := user.Middleware(envCfg2, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg2))
	req := httptest.NewRequest(http.MethodPost, "/settings/admin", nil)
	req.Header.Set("Remote-User", "alice")
	rec = httptest.NewRecorder()
	handler2.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("non-admin reload: status = %d, want 403", rec.Code)
	}

	// The listed admin succeeds via forward-auth headers too.
	req = httptest.NewRequest(http.MethodPost, "/settings/admin", nil)
	req.Header.Set("Remote-User", "boss")
	rec = httptest.NewRecorder()
	handler2.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Errorf("admin reload: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}

	// Admin reload clears the calendar cache too (old app: the shared
	// cache.clear() covered calendar feeds). A cached feed must be
	// re-fetched after the reload.
	var feedHits int
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		feedHits++
		start := time.Now().UTC().AddDate(0, 0, 1)
		end := start.Add(time.Hour)
		f := func(t time.Time) string { return t.Format("20060102T150405Z") }
		_, _ = w.Write([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:ev\r\n" +
			"DTSTART:" + f(start) + "\r\nDTEND:" + f(end) + "\r\nSUMMARY:ev\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
	}))
	t.Cleanup(feed.Close)
	calendarClient := calendar.NewClient(time.Minute, 100, time.Second, time.Second)
	cals := []*sysconfig.Calendar{{URL: feed.URL, Allow: sysconfig.AccessRule{Bool: true}}}

	calMux := http.NewServeMux()
	calMux.HandleFunc("POST /settings/{page}", SettingsSaveHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, i18n.Load(), envCfg))
	calHandler := user.Middleware(envCfg, calMux)

	calendarClient.QueryEntries(context.Background(), cals)
	calendarClient.QueryEntries(context.Background(), cals)
	if feedHits != 1 {
		t.Fatalf("feed hits after two queries = %d, want 1 (second query should hit the cache)", feedHits)
	}
	rec = post(calHandler)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("reload: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	calendarClient.QueryEntries(context.Background(), cals)
	if feedHits != 2 {
		t.Errorf("feed hits after reload = %d, want 2 (reload must clear the calendar cache)", feedHits)
	}
}

// TestVisibleSettingsTabs covers the admin-tab gate: admins see all tabs,
// non-admins (nil user fails closed) never see admin.
func TestVisibleSettingsTabs(t *testing.T) {
	all := visibleSettingsTabs(&user.Info{IsAdmin: true})
	if len(all) != len(settingsTabs) {
		t.Errorf("admin: got %d tabs, want all %d", len(all), len(settingsTabs))
	}
	for _, u := range []*user.Info{{UserID: "alice"}, nil} {
		tabs := visibleSettingsTabs(u)
		if len(tabs) != len(settingsTabs)-1 {
			t.Errorf("non-admin %+v: got %d tabs, want %d", u, len(tabs), len(settingsTabs)-1)
		}
		for _, tab := range tabs {
			if tab.Key == "admin" {
				t.Errorf("non-admin %+v: admin tab leaked into visible tabs", u)
			}
		}
	}
}

// TestSettingsAdminTabGating guards the admin-tab UI gate end to end (old
// app: {#if data.isAdmin} in settings/+layout.svelte): non-admins get no
// admin tab link in the settings nav, and no page carries tab data in HTML.
func TestSettingsAdminTabGating(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{
		HTTPHeaderUserID: "Remote-User",
		Admins:           []string{"user:boss"},
	}
	mux := testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg)
	mux.HandleFunc("GET /{$}", DashboardHandler(userCfgSrv, sysSrv, weatherClient,
		calendar.NewClient(time.Minute, 100, time.Second, time.Second), i18n.Load()))
	handler := user.Middleware(envCfg, mux)

	get := func(userid, path string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Remote-User", userid)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s as %s: status = %d, want 200, body: %s", path, userid, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	// Non-admin: no admin tab link in the nav; the other tabs stay.
	body := get("alice", "/settings/system")
	if strings.Contains(body, `href="./admin"`) {
		t.Error("GET /settings/system as non-admin: admin tab link rendered in nav")
	}
	for _, tab := range []string{"background", "dashboard", "weather", "system", "about"} {
		if !strings.Contains(body, `href="./`+tab+`"`) {
			t.Errorf("GET /settings/system as non-admin: tab %q missing from nav", tab)
		}
	}

	// No page renders data-settings-tabs — the last-tab list is hardcoded
	// in the JS.
	for _, path := range []string{"/", "/settings", "/settings/system"} {
		if body := get("alice", path); strings.Contains(body, "data-settings-tabs") {
			t.Errorf("GET %s: HTML must not render data-settings-tabs", path)
		}
	}

	// Admin: admin tab link in the nav.
	if body := get("boss", "/settings/system"); !strings.Contains(body, `href="./admin"`) {
		t.Error("GET /settings/system as admin: admin tab link missing from nav")
	}
}

// TestSettingsAdminPageGating guards the direct-URL gate on the admin
// settings page (user decision — the old app rendered it for every user;
// nav tab gating alone left /settings/admin reachable by URL). Same 403
// as the admin reload POST. Single-user mode is unaffected: everyone is
// admin there (user.go).
func TestSettingsAdminPageGating(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{
		HTTPHeaderUserID: "Remote-User",
		Admins:           []string{"user:boss"},
	}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	get := func(userid, path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Remote-User", userid)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Non-admin: 403, no admin page content.
	if rec := get("alice", "/settings/admin"); rec.Code != http.StatusForbidden {
		t.Errorf("GET /settings/admin as non-admin: status = %d, want 403", rec.Code)
	} else if strings.Contains(rec.Body.String(), `action="./admin"`) {
		t.Error("GET /settings/admin as non-admin: admin page content rendered")
	}

	// Admin: 200 with the reload form.
	if rec := get("boss", "/settings/admin"); rec.Code != http.StatusOK {
		t.Errorf("GET /settings/admin as admin: status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	} else if !strings.Contains(rec.Body.String(), `action="./admin"`) {
		t.Error("GET /settings/admin as admin: reload form missing")
	}

	// Other tabs stay reachable for non-admins.
	if rec := get("alice", "/settings/system"); rec.Code != http.StatusOK {
		t.Errorf("GET /settings/system as non-admin: status = %d, want 200", rec.Code)
	}
}

// TestSettingsTabRecorderScript guards that every settings tab page loads
// settings.js, which records the opened tab in localStorage for the
// /settings interstitial redirect. The script tag lives in the shared
// settings-nav define, so all tabs get it.
func TestSettingsTabRecorderScript(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{SingleUserMode: true}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	for _, tab := range settingsTabs {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/"+tab.Key, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("/settings/%s: status = %d, want 200", tab.Key, rec.Code)
			continue
		}
		body := rec.Body.String()
		if !strings.Contains(body, `src="../static/js/settings.min.js"`) {
			t.Errorf("/settings/%s: settings.js tab recorder not loaded", tab.Key)
		}
		if !strings.Contains(body, `href="./`+tab.Key+`" class="settings-tab" aria-current="page"`) {
			t.Errorf("/settings/%s: tab not marked aria-current (settings.js finds the tab via it)", tab.Key)
		}
	}
}

// TestSettingsSaveBodyCap guards the security fix: settings form POSTs
// (except the background page, which caps its multipart body itself) are
// limited to 1MB — an oversized body is rejected with 413 instead of
// being read unbounded into memory (memory DoS).
func TestSettingsSaveBodyCap(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{SingleUserMode: true}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	body := strings.NewReader("theme=dark&pad=" + strings.Repeat("x", 2<<20))
	req := httptest.NewRequest(http.MethodPost, "/settings/system", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413, body: %s", rec.Code, rec.Body.String())
	}
}

// TestSettingsMessageFromQuery covers the query-param → banner mapping
// directly, including the branches the end-to-end tests don't reach
// (reloaded, weather errors, unknown params).
func TestSettingsMessageFromQuery(t *testing.T) {
	loc := newLocalizedData(i18n.Load(), "en")

	tests := []struct {
		query    string
		wantKind string // "" = no message expected
	}{
		{"saved=1", "success"},
		{"reloaded=1", "success"},
		{"error=language", "error"},
		{"error=weather-empty", "error"},
		{"error=weather-geolocation", "error"},
		{"", ""},
		{"error=bogus", ""},
		{"saved=", ""}, // empty value does not trigger
	}
	for _, tc := range tests {
		r := httptest.NewRequest(http.MethodGet, "/settings/system?"+tc.query, nil)
		msg := settingsMessageFromQuery(r, loc)
		if tc.wantKind == "" {
			if msg != nil {
				t.Errorf("query %q: got message %+v, want nil", tc.query, msg)
			}
			continue
		}
		if msg == nil {
			t.Errorf("query %q: got nil, want %s message", tc.query, tc.wantKind)
			continue
		}
		if msg.Kind != tc.wantKind {
			t.Errorf("query %q: kind = %q, want %q", tc.query, msg.Kind, tc.wantKind)
		}
		if msg.Text == "" {
			t.Errorf("query %q: empty message text", tc.query)
		}
	}
}

func TestFormValueHelpers(t *testing.T) {
	if got := languageValue(nil); got != "" {
		t.Errorf("languageValue(nil) = %q, want empty", got)
	}
	lang := "de"
	if got := languageValue(&lang); got != "de" {
		t.Errorf("languageValue(&de) = %q, want de", got)
	}
	if got := stringValue(nil); got != "" {
		t.Errorf("stringValue(nil) = %q, want empty", got)
	}
	s := "hello"
	if got := stringValue(&s); got != "hello" {
		t.Errorf("stringValue(&hello) = %q, want hello", got)
	}
	if got := floatValue(nil); got != "" {
		t.Errorf("floatValue(nil) = %q, want empty", got)
	}
	f := 52.5
	if got := floatValue(&f); got != "52.5" {
		t.Errorf("floatValue(&52.5) = %q, want 52.5", got)
	}
	i := 52.0
	if got := floatValue(&i); got != "52" {
		t.Errorf("floatValue(&52.0) = %q, want 52", got)
	}
}
