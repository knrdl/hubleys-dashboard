package ui

import (
	"net/http"

	"hubleys/internal/i18n"
	"hubleys/internal/response"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// ClockData is the template data for all clock pages (/clock, /stopwatch,
// /timer). ActiveTab selects the highlighted tab; the wrapper template
// name equals the page key ("clock", "stopwatch", "timer"). The header
// fields mirror DashboardData so all pages can share the page-header
// template; IsDashboard stays false (center link points home).
type ClockData struct {
	User             *user.Info
	Settings         *userconfig.UserConfig
	Weather          *WeatherWidgetData
	ActiveTab        string
	ShowWeather      bool
	ShowClock        bool
	ShowSettingsText bool
	IsDashboard      bool
	localizedData
	shellData
}

var clockPages = map[string]bool{"clock": true, "stopwatch": true, "timer": true}

// ClockHandler serves one clock page. The page key must be "clock",
// "stopwatch" or "timer" — anything else panics at startup (fail fast).
func ClockHandler(userCfgSrv *userconfig.Server, weatherClient *weather.Client, translator *i18n.Translator, page string) http.HandlerFunc {
	if !clockPages[page] {
		panic("ui: unknown clock page: " + page)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}

		settings := userCfgSrv.Get(u.UserID)
		showWeather, weatherNotConfigured := weatherHeaderState(settings, weatherClient)

		loc := newLocalizedData(translator, u.Lang)
		shell := newShellData()
		shell.ShowWeatherNotConfigured = weatherNotConfigured
		data := ClockData{
			User:             u,
			Settings:         settings,
			ActiveTab:        page,
			ShowWeather:      showWeather,
			ShowClock:        settings.Clock.Show,
			ShowSettingsText: settings.Dashboard.ShowSettingsText,
			localizedData:    loc,
			shellData:        shell,
		}

		// Same server-side weather attempt as the dashboard: embed the
		// widget on success, otherwise the client fetches it from
		// /weather/widget.html.
		if showWeather {
			if current, err := weatherClient.QueryCurrentWeatherFailfast(r.Context(), u.Lang, &settings.Weather); err == nil {
				data.Weather = &WeatherWidgetData{
					CurrentWeather: current,
					localizedData:  loc,
					shellData:      shell,
				}
			}
		}

		render(w, r, page, data)
	}
}
