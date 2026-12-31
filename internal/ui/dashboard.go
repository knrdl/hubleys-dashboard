package ui

import (
	"html/template"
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

// Dashboard page (/), ported from the old app's src/routes/+page.svelte
// with the search bar (src/routes/search/Widget.svelte), messages
// (src/routes/messages/Widget.svelte) and menu tile popups
// (src/routes/Tile.svelte + TileFolder.svelte). Templates live in
// templates/dashboard/ (dashboard.html + tile.html); derived config values
// are methods on the config types in sysconfig/render.go.

// tileContext pairs a tile with the request's translation support for the
// recursive tile templates. A {{template}} invocation rebinds $ to its
// pipeline value, so the root data is not reachable inside "tile" — this
// wrapper carries both: tile fields (.Title, .Menu, ...) and translations
// (.T) promote from the embedded types.
type tileContext struct {
	*sysconfig.Tile
	localizedData
}

// TileCtx wraps a tile for the recursive tile templates. Promoted from
// localizedData, so it is callable on the root data and on tileContext
// itself (which is what $ rebinds to inside the invoked templates).
func (d localizedData) TileCtx(t *sysconfig.Tile) tileContext {
	return tileContext{Tile: t, localizedData: d}
}

// allowedSearchEngines filters the configured search engines down to the
// ones the user is allowed to use (old app: getUserSearchEngines in
// src/lib/server/authz.ts).
func allowedSearchEngines(cfg *sysconfig.FileSysconfig, u *user.Info) []*sysconfig.SearchEngine {
	var engines []*sysconfig.SearchEngine
	for _, e := range cfg.SearchEngines {
		if authz.IsUserAllowed(e.Allow, e.Deny, u) {
			engines = append(engines, e)
		}
	}
	return engines
}

// MessageView is the template view of one sysconfig message (old app:
// src/routes/messages/Widget.svelte). HTML is emitted unescaped — trusted
// admin-configured content, not user input (see AGENTS.md).
type MessageView struct {
	HTML template.HTML
}

// newMessageViews filters the configured messages down to the ones the
// user is allowed to see (old app: getUserMessages in authz.ts).
func newMessageViews(cfg *sysconfig.FileSysconfig, u *user.Info) []MessageView {
	var views []MessageView
	for _, m := range cfg.Messages {
		if !authz.IsUserAllowed(m.Allow, m.Deny, u) {
			continue
		}
		views = append(views, MessageView{HTML: template.HTML(m.HTML)})
	}
	return views
}

// allowedSections filters the configured sections down to the ones the
// user is allowed to see, with their tiles filtered recursively (old app:
// getUserSections in src/lib/server/authz.ts).
//
//   - sections are filtered by their own allow/deny rules; sections left
//     with no visible tiles are dropped.
//   - menus carry their own allow/deny rules; a denied or emptied menu is
//     removed from its tile, and tiles with neither menu nor URL are
//     dropped.
func allowedSections(cfg *sysconfig.FileSysconfig, u *user.Info) []*sysconfig.Section {
	var sections []*sysconfig.Section
	for _, s := range cfg.Sections {
		if !authz.IsUserAllowed(s.Allow, s.Deny, u) {
			continue
		}
		tiles := allowedTiles(s.Tiles, u)
		if len(tiles) == 0 {
			continue
		}
		c := *s
		c.Tiles = tiles
		sections = append(sections, &c)
	}
	return sections
}

// allowedTiles is the recursive tile filter of the old app's
// getUserSections transformTiles.
func allowedTiles(tiles []*sysconfig.Tile, u *user.Info) []*sysconfig.Tile {
	var out []*sysconfig.Tile
	for _, t := range tiles {
		if !authz.IsUserAllowed(t.Allow, t.Deny, u) {
			continue
		}
		c := *t
		if t.Menu != nil && len(t.Menu.Tiles) > 0 && authz.IsUserAllowed(t.Menu.Allow, t.Menu.Deny, u) {
			if sub := allowedTiles(t.Menu.Tiles, u); len(sub) > 0 {
				mc := *t.Menu
				mc.Tiles = sub
				c.Menu = &mc
			} else {
				c.Menu = nil
			}
		} else {
			c.Menu = nil
		}
		if c.Menu == nil && c.URL == nil {
			continue
		}
		out = append(out, &c)
	}
	return out
}

type DashboardData struct {
	User             *user.Info
	Settings         *userconfig.UserConfig
	Sections         []*sysconfig.Section // authz-filtered, old app: getUserSections
	Weather          *WeatherWidgetData
	Calendar         *CalendarWidgetData       // nil = placeholder, client fetches /calendar/widget.html
	SearchEngines    []*sysconfig.SearchEngine // empty = no search bar (hidden or none allowed)
	Messages         []MessageView             // empty = no messages section
	ShowWeather      bool
	ShowCalendar     bool // calendar widget section (old app: userConfig.calendar.show && calendarEvents !== null)
	ShowClock        bool
	ShowSettingsText bool
	IsDashboard      bool // selects the settings link (vs home) in page-header
	localizedData
	shellData
}

func DashboardHandler(userCfgSrv *userconfig.Server, sysSrv *sysconfig.Server, weatherClient *weather.Client, calClient *calendar.Client, translator *i18n.Translator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}

		settings := userCfgSrv.Get(u.UserID)
		showWeather, weatherNotConfigured := weatherHeaderState(settings, weatherClient)

		cfg := sysSrv.Current()
		loc := newLocalizedData(translator, u.Lang)
		shell := newShellData()
		shell.ShowWeatherNotConfigured = weatherNotConfigured
		data := DashboardData{
			User:             u,
			Settings:         settings,
			Sections:         allowedSections(cfg, u),
			ShowWeather:      showWeather,
			ShowClock:        settings.Clock.Show,
			ShowSettingsText: settings.Dashboard.ShowSettingsText,
			IsDashboard:      true,
			localizedData:    loc,
			shellData:        shell,
		}

		// Search bar (old app: userConfig.searchbar.show && searchEngines.length > 0).
		if settings.Searchbar.Show {
			data.SearchEngines = allowedSearchEngines(cfg, u)
		}

		// Messages (old app: getUserMessages + MessagesWidget).
		data.Messages = newMessageViews(cfg, u)

		// Weather and calendar widgets: both failfast queries run
		// concurrently (old app: the layout's weather job and the page's
		// calendar job start in parallel), so the worst-case added render
		// latency is one failfast timeout, not two. On success each widget
		// is embedded in the page; on failure the client fetches the widget
		// HTML from /weather/widget.html resp. /calendar/widget.html.
		cals := allowedCalendars(cfg, u)
		showCalendar := settings.Calendar.Show && len(cals) > 0
		data.ShowCalendar = showCalendar

		var wg sync.WaitGroup
		var current *weather.CurrentWeather
		var calRes calendar.Result
		var calOK bool
		if showWeather {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if w, err := weatherClient.QueryCurrentWeatherFailfast(r.Context(), u.Lang, &settings.Weather); err == nil {
					current = w
				}
			}()
		}
		if showCalendar {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if res, err := calClient.QueryEntriesFailfast(r.Context(), cals); err == nil {
					calRes, calOK = res, true
				}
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
		if calOK {
			data.Calendar = calendarWidgetData(calRes, true, loc, shell)
		}

		render(w, r, "dashboard", data)
	}
}
