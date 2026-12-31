package ui

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/i18n"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// TestClockPagesRender renders all three clock pages and checks the shared
// invariants: exactly one active tab, the page's own external script, the
// shared page header with its home link and widgets script, no inline
// scripts (CSP script-src 'self' would block them silently).
func TestClockPagesRender(t *testing.T) {
	translator := i18n.Load()
	activeLink := map[string]string{
		"clock":     `href="clock" class="clock-tab" aria-current="page"`,
		"stopwatch": `href="stopwatch" class="clock-tab" aria-current="page"`,
		"timer":     `href="timer" class="clock-tab" aria-current="page"`,
	}
	pageScript := map[string]string{
		"clock":     `src="static/js/clock.min.js"`,
		"stopwatch": `src="static/js/stopwatch.min.js"`,
		"timer":     `src="static/js/timer.min.js"`,
	}
	// Each clock page links one stylesheet: its bundle includes the shared
	// clock styles (panel/tabs/face base) plus the page-specific rules.
	pageStyle := map[string]string{
		"clock":     `href="static/css/clock.min.css"`,
		"stopwatch": `href="static/css/stopwatch.min.css"`,
		"timer":     `href="static/css/timer.min.css"`,
	}
	for _, page := range []string{"clock", "stopwatch", "timer"} {
		data := ClockData{
			User:             &user.Info{Lang: "en"},
			Settings:         &userconfig.UserConfig{},
			ActiveTab:        page,
			ShowClock:        true,
			ShowSettingsText: true,
			localizedData:    newLocalizedData(translator, "en"),
		}
		var buf strings.Builder
		if err := templates.ExecuteTemplate(&buf, page, data); err != nil {
			t.Fatalf("%s: render: %v", page, err)
		}
		html := buf.String()

		if n := strings.Count(html, `aria-current="page"`); n != 1 {
			t.Errorf("%s: active tabs = %d, want 1", page, n)
		}
		if !strings.Contains(html, activeLink[page]) {
			t.Errorf("%s: active tab link not marked: %s", page, activeLink[page])
		}
		if !strings.Contains(html, pageScript[page]) {
			t.Errorf("%s: missing %s script", page, pageScript[page])
		}
		if strings.Contains(html, "clock-shared.min.css") {
			t.Errorf("%s: must not link clock-shared.min.css separately — it is bundled into the page stylesheet", page)
		}
		if !strings.Contains(html, pageStyle[page]) {
			t.Errorf("%s: missing %s stylesheet", page, pageStyle[page])
		}
		if !strings.Contains(html, `src="static/js/widgets.min.js"`) {
			t.Errorf("%s: missing widgets.js script", page)
		}
		if !strings.Contains(html, `<header class="header">`) {
			t.Errorf("%s: missing page header", page)
		}
		// Off-dashboard pages get the home link, not the settings link.
		if !strings.Contains(html, `href="./" class="header-link"`) {
			t.Errorf("%s: missing home link in header", page)
		}
		if strings.Contains(html, `id="header-settings-link"`) {
			t.Errorf("%s: settings link must not appear off-dashboard", page)
		}
		if !strings.Contains(html, `id="clock-widget"`) {
			t.Errorf("%s: missing clock widget (ShowClock=true)", page)
		}
		if n := strings.Count(html, "<script>"); n != 0 {
			t.Errorf("%s: %d inline scripts, want 0 (CSP)", page, n)
		}
		if !strings.Contains(html, "<title>") {
			t.Errorf("%s: missing title", page)
		}
	}
}

func TestClockHandler(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, ClockHandler(userCfgSrv, weatherClient, i18n.Load(), "stopwatch"))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stopwatch", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `href="stopwatch" class="clock-tab" aria-current="page"`) {
		t.Error("stopwatch tab not marked active")
	}
}

// TestClockTabHrefsResolve extracts the tab hrefs from each rendered clock
// page and proves they are relative and resolve to the right flat paths
// from every page, using the same RFC 3986 resolution the browser applies.
func TestClockTabHrefsResolve(t *testing.T) {
	translator := i18n.Load()
	pages := map[string]string{
		"clock":     "http://example.com/clock",
		"stopwatch": "http://example.com/stopwatch",
		"timer":     "http://example.com/timer",
	}
	wantPath := map[string]string{
		"clock":     "/clock",
		"stopwatch": "/stopwatch",
		"timer":     "/timer",
	}
	hrefRe := regexp.MustCompile(`href="([^"]+)" class="clock-tab"`)
	for page, pageURL := range pages {
		data := ClockData{
			User:          &user.Info{Lang: "en"},
			Settings:      &userconfig.UserConfig{},
			ActiveTab:     page,
			localizedData: newLocalizedData(translator, "en"),
		}
		var buf strings.Builder
		if err := templates.ExecuteTemplate(&buf, page, data); err != nil {
			t.Fatalf("%s: render: %v", page, err)
		}
		matches := hrefRe.FindAllStringSubmatch(buf.String(), -1)
		if len(matches) != 3 {
			t.Fatalf("%s: found %d tab links, want 3", page, len(matches))
		}
		base, err := url.Parse(pageURL)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range matches {
			href := m[1]
			if strings.HasPrefix(href, "/") {
				t.Errorf("page %s: href %q is absolute, want relative", page, href)
			}
			ref, err := url.Parse(href)
			if err != nil {
				t.Fatal(err)
			}
			got := base.ResolveReference(ref).Path
			if want, ok := wantPath[href]; !ok || got != want {
				t.Errorf("page %s: href %q resolves to %s, want %s", page, href, got, wantPath[href])
			}
		}
	}
}

func TestClockHandlerInvalidPagePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic for invalid clock page")
		}
	}()
	ClockHandler(nil, nil, nil, "bogus")
}
