package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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

// icsNow builds a VCALENDAR with one VEVENT dayOffset days from now (inside
// the ListUpcoming window).
func icsNow(summary string, dayOffset int) string {
	start := time.Now().UTC().AddDate(0, 0, dayOffset)
	end := start.Add(time.Hour)
	f := func(t time.Time) string { return t.Format("20060102T150405Z") }
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:" + summary + "\r\n" +
		"DTSTART:" + f(start) + "\r\nDTEND:" + f(end) + "\r\nSUMMARY:" + summary +
		"\r\nLOCATION:Room 1\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

// calendarTestEnv wires userconfig, sysconfig (with the given calendars; nil
// = one default allow-all calendar) and a calendar client against a local ICS
// server.
func calendarTestEnv(t *testing.T, failfast time.Duration, cals []*sysconfig.Calendar) (*userconfig.Server, *sysconfig.Server, *calendar.Client, *httptest.Server) {
	t.Helper()
	icsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, icsNow("Team sync", 1))
	}))
	t.Cleanup(icsSrv.Close)

	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	if cals == nil {
		cals = []*sysconfig.Calendar{{URL: icsSrv.URL + "/cal.ics", Allow: sysconfig.AccessRule{Bool: true}}}
	}
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{Calendars: cals})
	calClient := calendar.NewClient(time.Minute, 100, failfast, 5*time.Second)
	return userCfgSrv, sysSrv, calClient, icsSrv
}

func TestCalendarPageRender(t *testing.T) {
	userCfgSrv, sysSrv, calClient, _ := calendarTestEnv(t, 333*time.Millisecond, nil)
	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, CalendarPageHandler(userCfgSrv, sysSrv, weatherClient, calClient, i18n.Load()))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/calendar", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<title>Calendar</title>`,
		`id="calendar-root"`,
		"calendar.min.css",
		"calendar.min.js",
		"Team sync",
		`data-dtstart=`,
		"calendar-list",
		"Room 1", // location (full mode)
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}
}

func TestCalendarPageNoCalendars(t *testing.T) {
	userCfgSrv, sysSrv, calClient, _ := calendarTestEnv(t, 333*time.Millisecond, []*sysconfig.Calendar{})
	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, CalendarPageHandler(userCfgSrv, sysSrv, weatherClient, calClient, i18n.Load()))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/calendar", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "No upcoming events") {
		t.Errorf("page should show the no-events message")
	}
	if strings.Contains(body, "calendar-list") {
		t.Errorf("page should not render a list without calendars")
	}
}

func TestCalendarPagePartialError(t *testing.T) {
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, icsNow("Good event", 1))
	}))
	t.Cleanup(good.Close)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(bad.Close)

	userCfgSrv, sysSrv, calClient, _ := calendarTestEnv(t, 333*time.Millisecond, []*sysconfig.Calendar{
		{URL: bad.URL, Allow: sysconfig.AccessRule{Bool: true}},
		{URL: good.URL, Allow: sysconfig.AccessRule{Bool: true}},
	})
	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, CalendarPageHandler(userCfgSrv, sysSrv, weatherClient, calClient, i18n.Load()))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/calendar", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (per-feed failures must not fail the page)", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Some calendars missing") {
		t.Errorf("page missing the errors indicator")
	}
	if !strings.Contains(body, "Good event") {
		t.Errorf("page missing the good feed's entry")
	}
}

func TestCalendarWidgetNoContent(t *testing.T) {
	t.Run("show disabled", func(t *testing.T) {
		userCfgSrv, sysSrv, calClient, _ := calendarTestEnv(t, 333*time.Millisecond, nil)
		cfg := userCfgSrv.Get("defaultuser")
		cfg.Calendar.Show = false
		if err := userCfgSrv.Set("defaultuser", cfg); err != nil {
			t.Fatalf("setting user config: %v", err)
		}
		envCfg := &envconfig.Config{SingleUserMode: true}
		handler := user.Middleware(envCfg, CalendarWidgetHandler(userCfgSrv, sysSrv, calClient, i18n.Load()))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/calendar/widget.html", nil))
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Errorf("status = %d body = %q, want 204 empty", rec.Code, rec.Body.String())
		}
	})
	t.Run("no calendars allowed", func(t *testing.T) {
		userCfgSrv, sysSrv, calClient, _ := calendarTestEnv(t, 333*time.Millisecond, []*sysconfig.Calendar{})
		envCfg := &envconfig.Config{SingleUserMode: true}
		handler := user.Middleware(envCfg, CalendarWidgetHandler(userCfgSrv, sysSrv, calClient, i18n.Load()))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/calendar/widget.html", nil))
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Errorf("status = %d body = %q, want 204 empty", rec.Code, rec.Body.String())
		}
	})
}

func TestCalendarWidgetRender(t *testing.T) {
	// 7 events in the feed; the compact widget caps the list at 5
	many := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var sb strings.Builder
		sb.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n")
		for i := 1; i <= 7; i++ {
			start := time.Now().UTC().AddDate(0, 0, i)
			sb.WriteString("BEGIN:VEVENT\r\nUID:ev" + fmt.Sprint(i) + "\r\n")
			sb.WriteString("DTSTART:" + start.Format("20060102T150405Z") + "\r\n")
			sb.WriteString("DTEND:" + start.Add(time.Hour).Format("20060102T150405Z") + "\r\n")
			sb.WriteString("SUMMARY:Event " + fmt.Sprint(i) + "\r\nEND:VEVENT\r\n")
		}
		sb.WriteString("END:VCALENDAR\r\n")
		_, _ = fmt.Fprint(w, sb.String())
	}))
	t.Cleanup(many.Close)

	userCfgSrv, sysSrv, calClient, _ := calendarTestEnv(t, 333*time.Millisecond, []*sysconfig.Calendar{
		{URL: many.URL, Allow: sysconfig.AccessRule{Bool: true}},
	})
	envCfg := &envconfig.Config{SingleUserMode: true}
	handler := user.Middleware(envCfg, CalendarWidgetHandler(userCfgSrv, sysSrv, calClient, i18n.Load()))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/calendar/widget.html", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="calendar-widget"`) {
		t.Errorf("widget missing its root id")
	}
	if !strings.Contains(body, "Event 1") || strings.Contains(body, "Event 6") {
		t.Errorf("compact widget should show the first 5 events only")
	}
	if n := strings.Count(body, `<li class="calendar-entry">`); n != 5 {
		t.Errorf("entry count = %d, want 5 (compact cap)", n)
	}
	if strings.Contains(body, "calendar-location") {
		t.Errorf("compact widget must not render the location")
	}
}

func TestDashboardCalendarWidget(t *testing.T) {
	userCfgSrv, sysSrv, calClient, _ := calendarTestEnv(t, 333*time.Millisecond, nil)
	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, DashboardHandler(userCfgSrv, sysSrv, weatherClient, calClient, i18n.Load()))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`class="calendar-section"`, `id="calendar-widget"`, "Team sync", "calendar.min.css", "calendar.min.js"} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
	if strings.Contains(body, "calendar-loading") {
		t.Errorf("dashboard should embed the widget server-side (failfast succeeded), not the placeholder")
	}
}

func TestDashboardCalendarPlaceholder(t *testing.T) {
	// failfast disabled (timeout 0) -> ErrFailfastSkipped -> placeholder;
	// the client then fetches /calendar/widget.html
	userCfgSrv, sysSrv, calClient, _ := calendarTestEnv(t, 0, nil)
	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, DashboardHandler(userCfgSrv, sysSrv, weatherClient, calClient, i18n.Load()))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "calendar-loading") {
		t.Errorf("dashboard should render the loading placeholder when the failfast query is skipped")
	}
	if !strings.Contains(body, `id="calendar-widget"`) {
		t.Errorf("placeholder missing its root id")
	}
}

func TestAllowedCalendars(t *testing.T) {
	cfg := &sysconfig.FileSysconfig{Calendars: []*sysconfig.Calendar{
		{URL: "https://a.example.com/cal.ics", Allow: sysconfig.AccessRule{Bool: true}},
		{URL: "https://b.example.com/cal.ics", Allow: sysconfig.AccessRule{Bool: true}, Deny: sysconfig.AccessRule{Rules: []string{"user:defaultuser"}}},
		{URL: "https://c.example.com/cal.ics"}, // no allow rule: fail-closed
	}}
	u := &user.Info{UserID: "defaultuser"}
	got := allowedCalendars(cfg, u)
	if len(got) != 1 || got[0].URL != "https://a.example.com/cal.ics" {
		t.Errorf("allowedCalendars = %v, want only the allow:true, not-denied calendar", got)
	}
}
