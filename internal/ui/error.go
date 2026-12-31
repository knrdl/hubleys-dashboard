package ui

import (
	"net/http"
	"strings"

	"hubleys/internal/i18n"
	"hubleys/internal/response"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// ErrorData is the template data for the 404 page. The header fields
// mirror ClockData so the page can share the page-header template;
// IsDashboard stays false (center link points home).
type ErrorData struct {
	User             *user.Info
	Settings         *userconfig.UserConfig
	Weather          *WeatherWidgetData
	ShowWeather      bool
	ShowClock        bool
	ShowSettingsText bool
	IsDashboard      bool
	localizedData
	shellData
}

// relBaseFor returns the RelBase prefix for a request path so the page
// shell's relative URLs resolve from any depth: "" for "/" and "/foo",
// "../" for "/foo/bar" and "/foo/", "../../" for "/a/b/c". The base a
// browser resolves relative URLs against is the path itself when it ends
// in "/", otherwise the path up to and including the last "/"; RelBase
// climbs from that base directory to the root, one "../" per segment.
func relBaseFor(path string) string {
	base := path
	if !strings.HasSuffix(base, "/") {
		base = base[:strings.LastIndex(base, "/")+1]
	}
	depth := 0
	for _, seg := range strings.Split(base, "/") {
		if seg != "" {
			depth++
		}
	}
	return strings.Repeat("../", depth)
}

// NotFoundHandler renders the 404 page with the standard page shell
// (header + widgets) for every unmatched path — it is wired as the mux
// catch-all "/" route in main.go.
func NotFoundHandler(userCfgSrv *userconfig.Server, weatherClient *weather.Client, translator *i18n.Translator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		renderNotFound(w, r, userCfgSrv, weatherClient, translator)
	}
}

// renderNotFound renders the 404 page, shared by the mux catch-all and the
// settings handlers (see AGENTS.md). Unlike the other pages it does not
// attempt a server-side weather query: error pages can be hit at high rate
// by scanners, and widgets.js fetches the widget client-side anyway.
func renderNotFound(w http.ResponseWriter, r *http.Request, userCfgSrv *userconfig.Server, weatherClient *weather.Client, translator *i18n.Translator) {
	u := user.FromContext(r.Context())
	if u == nil {
		response.Error(w, http.StatusInternalServerError, "user middleware not installed")
		return
	}
	settings := userCfgSrv.Get(u.UserID)
	loc := newLocalizedData(translator, u.Lang)
	shell := newShellData()
	shell.RelBase = relBaseFor(r.URL.Path)
	showWeather, weatherNotConfigured := weatherHeaderState(settings, weatherClient)
	shell.ShowWeatherNotConfigured = weatherNotConfigured
	data := ErrorData{
		User:             u,
		Settings:         settings,
		ShowWeather:      showWeather,
		ShowClock:        settings.Clock.Show,
		ShowSettingsText: settings.Dashboard.ShowSettingsText,
		localizedData:    loc,
		shellData:        shell,
	}
	renderStatus(w, r, http.StatusNotFound, "error-page", data)
}
