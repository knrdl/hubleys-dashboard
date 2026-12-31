package ui

import (
	"net/http"
	"sync"

	"hubleys/internal/authz"
	"hubleys/internal/calendar"
	"hubleys/internal/i18n"
	"hubleys/internal/response"
	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// Calendar page (/calendar) and widget fragment (/calendar/widget.html),
// ported from the old app's src/routes/calendar/ (+page.svelte, Widget.svelte,
// CalendarList.svelte) on top of src/lib/server/calendar.ts queryCalendar.
// (The old app's /calendar/entries JSON endpoint is intentionally not ported:
// the client refreshes via the rendered widget.html fragment instead.)
// Templates live in templates/calendar/, the client side in js/calendar.js.
//
// The dashboard embeds the widget server-side via the failfast timeout when
// the feeds answer in time (old app: queryCalendar with failfast: true for
// the dashboard load); otherwise the client fetches the rendered
// /calendar/widget.html fragment and swaps it in — the same pattern as the
// weather widget (/weather/widget.html).

// allowedCalendars filters the configured calendars down to the ones the
// user may read (old app: getUserCalendars in src/lib/server/authz.ts).
func allowedCalendars(cfg *sysconfig.FileSysconfig, u *user.Info) []*sysconfig.Calendar {
	var out []*sysconfig.Calendar
	for _, cal := range cfg.Calendars {
		if authz.IsUserAllowed(cal.Allow, cal.Deny, u) {
			out = append(out, cal)
		}
	}
	return out
}

// CalendarWidgetData is the template/JSON view of one queryCalendar result.
// Compact caps the list at 5 entries (old app CalendarList:
// {#if idx < 5 || !compactMode}).
type CalendarWidgetData struct {
	Entries []calendar.Entry
	Errors  bool
	Compact bool
	localizedData
	shellData
}

// calendarEntryCtx pairs an entry with the widget's compact flag and
// translations for the "calendar-entry" template ({{template}} rebinds dot, so
// the root data is not reachable inside — same trick as TileCtx).
type calendarEntryCtx struct {
	calendar.Entry
	Compact bool
	localizedData
}

// EntryCtx wraps an entry for the recursive entry template.
func (d CalendarWidgetData) EntryCtx(e calendar.Entry) calendarEntryCtx {
	return calendarEntryCtx{Entry: e, Compact: d.Compact, localizedData: d.localizedData}
}

func calendarWidgetData(res calendar.Result, compact bool, loc localizedData, shell shellData) *CalendarWidgetData {
	entries := res.Entries
	if compact && len(entries) > 5 {
		entries = entries[:5]
	}
	return &CalendarWidgetData{
		Entries:       entries,
		Errors:        res.Errors,
		Compact:       compact,
		localizedData: loc,
		shellData:     shell,
	}
}

// CalendarPageData is the /calendar page's template data.
type CalendarPageData struct {
	User             *user.Info
	Settings         *userconfig.UserConfig
	Weather          *WeatherWidgetData  // header weather widget (nil = placeholder)
	Events           *CalendarWidgetData // nil = no calendars allowed (old app: null)
	ShowWeather      bool
	ShowClock        bool
	ShowSettingsText bool
	IsDashboard      bool // stays false: the header's center link points home
	localizedData
	shellData
}

// CalendarPageHandler renders the /calendar page (old app:
// routes/calendar/+page.svelte + +page.server.ts). The feed query uses the
// max timeout (old app: failfast: false) and never fails the page — per-feed
// failures surface through the errors indicator.
func CalendarPageHandler(userCfgSrv *userconfig.Server, sysSrv *sysconfig.Server, weatherClient *weather.Client, calClient *calendar.Client, translator *i18n.Translator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}

		settings := userCfgSrv.Get(u.UserID)
		loc := newLocalizedData(translator, u.Lang)
		shell := newShellData()
		showWeather, weatherNotConfigured := weatherHeaderState(settings, weatherClient)
		shell.ShowWeatherNotConfigured = weatherNotConfigured

		data := CalendarPageData{
			User:             u,
			Settings:         settings,
			ShowWeather:      showWeather,
			ShowClock:        settings.Clock.Show,
			ShowSettingsText: settings.Dashboard.ShowSettingsText,
			localizedData:    loc,
			shellData:        shell,
		}

		// Header weather widget (failfast, client-fetched fallback) and the
		// page's calendar entries (max timeout) are independent — run them
		// concurrently, same as the dashboard runs both failfast queries
		// (old app: layout and page loads start in parallel).
		cals := allowedCalendars(sysSrv.Current(), u)
		hasCals := len(cals) > 0
		var wg sync.WaitGroup
		var current *weather.CurrentWeather
		var res calendar.Result
		if showWeather {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if w, err := weatherClient.QueryCurrentWeatherFailfast(r.Context(), u.Lang, &settings.Weather); err == nil {
					current = w
				}
			}()
		}
		if hasCals {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res = calClient.QueryEntries(r.Context(), cals)
			}()
		}
		wg.Wait()

		if current != nil {
			data.Weather = &WeatherWidgetData{
				CurrentWeather: current,
				localizedData:  loc,
				shellData:      shell,
			}
		}
		if hasCals {
			data.Events = calendarWidgetData(res, false, loc, shell)
		}
		render(w, r, "calendar", data)
	}
}

// CalendarWidgetHandler renders the calendar widget HTML fragment that the
// client swaps into the dashboard placeholder (same pattern as
// WeatherWidgetHandler). Returns 204 No Content when the widget is disabled
// or the user has no allowed calendars (old app: calendarEvents === null
// hides the widget section).
func CalendarWidgetHandler(userCfgSrv *userconfig.Server, sysSrv *sysconfig.Server, calClient *calendar.Client, translator *i18n.Translator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}

		settings := userCfgSrv.Get(u.UserID)
		cals := allowedCalendars(sysSrv.Current(), u)
		if !settings.Calendar.Show || len(cals) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		res := calClient.QueryEntries(r.Context(), cals)
		data := calendarWidgetData(res, true, newLocalizedData(translator, u.Lang), shellData{})
		render(w, r, "calendar-widget", data)
	}
}
