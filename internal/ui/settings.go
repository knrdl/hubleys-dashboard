package ui

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"hubleys/internal/calendar"
	"hubleys/internal/envconfig"
	"hubleys/internal/i18n"
	"hubleys/internal/response"
	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// Settings pages (/settings/{page}), ported from the old app's
// src/routes/settings/*: each tab is a path-based subpath sharing one
// layout with tab navigation (old app +layout.svelte). Templates live in
// templates/settings/ — one file per page plus shared.html with the
// shared defines (nav, message) and redirect.html with the interstitial.
// Tab set, interstitial and save mechanism: see AGENTS.md.

type settingsTab struct {
	Key  string // URL subpath segment and i18n key suffix (settings.nav.<key>)
	Icon string // icon template name
}

// settingsTabs lists all settings tabs in old-app nav order, plus about.
var settingsTabs = []settingsTab{
	{Key: "background", Icon: "image"},
	{Key: "dashboard", Icon: "table"},
	{Key: "weather", Icon: "cloud"},
	{Key: "system", Icon: "sliders"},
	{Key: "admin", Icon: "key"},
	{Key: "about", Icon: "circle-info"},
}

func findSettingsTab(key string) (settingsTab, bool) {
	for _, t := range settingsTabs {
		if t.Key == key {
			return t, true
		}
	}
	return settingsTab{}, false
}

// visibleSettingsTabs returns the tabs shown in the settings nav — the admin
// tab only for admins (old app: {#if data.isAdmin} in settings/+layout.svelte).
// A nil user fails closed.
func visibleSettingsTabs(u *user.Info) []settingsTab {
	if u != nil && u.IsAdmin {
		return settingsTabs
	}
	// Clone first — DeleteFunc shifts in place and must not touch the
	// shared settingsTabs backing array.
	return slices.DeleteFunc(slices.Clone(settingsTabs), func(t settingsTab) bool {
		return t.Key == "admin"
	})
}

// settingsMessage is a success/error banner rendered above the form
// (old app: settings/Message.svelte). Kind selects the color, Icon the
// leading icon.
type settingsMessage struct {
	Kind string
	Icon string
	Text string
}

// SettingsData is the template data for all settings pages. The header
// fields mirror ClockData so all pages share the page-header template;
// IsDashboard stays false (center link points home).
type SettingsData struct {
	User           *user.Info
	Settings       *userconfig.UserConfig
	Weather        *WeatherWidgetData
	Tabs           []settingsTab
	ActiveTab      string
	Theme          string // form value: current theme setting
	LanguageManual bool   // form value: manual language radio checked
	LanguageValue  string // form value: language text input
	Message        *settingsMessage
	Version        string // about page: app version (ldflags -X main.Version)
	BuildDate      string // about page: build date (ldflags -X main.BuildDate)

	// Weather page form values (old app: settings/weather/+page.svelte).
	WeatherProviderConfigured bool   // weatherClient.Enabled() — gates the form
	WeatherMode               string // "zip" | "lonlat" (defaults to zip)
	WeatherZip                string // form value: zip code input
	WeatherCountry            string // form value: country code input
	WeatherLon                string // form value: longitude input ("" when unset)
	WeatherLat                string // form value: latitude input ("" when unset)
	WeatherHasLonLat          bool   // saved config has both lon and lat
	WeatherUnits              string // "metric" | "imperial" (defaults to metric)

	// Admin page (old app: settings/admin/+page.svelte auth data card).
	AdminGroups string // user's groups, sorted and joined with ", "

	// Background page form values (old app: settings/background/+page.svelte).
	BgMode               string   // "triangles" | "static" | "random"
	BgStaticSource       string   // "upload" | "web"
	BgWebURL             string   // form value: static web image URL
	BgRandomProvider     string   // "unsplash" | "local"
	BgUnsplashQuery      string   // form value: unsplash query
	BgDuration           int      // form value: random image change interval (seconds)
	BgBlur               string   // "false" | "dark" | "light"
	BgDots               bool     // form value: dot matrix checkbox
	BgParticles          string   // "" = none, else particle name
	BgParticleList       []string // radio list: "" first, then the nine names
	BgHasUpload          bool     // saved config has an uploaded image
	BgUploadURL          string   // uploaded image slug (for the show-current link)
	BgHasUnsplash        bool     // UNSPLASH_API_KEY configured in envCfg
	BgHasLocalWallpapers bool     // wallpaper directory contains files

	ShowWeather      bool
	ShowClock        bool
	ShowSettingsText bool
	IsDashboard      bool
	localizedData
	shellData
}

// SettingsRedirectData is the template data for the /settings
// interstitial — a minimal standalone page without the header and
// widgets.js (user decision; see AGENTS.md).
type SettingsRedirectData struct {
	User     *user.Info
	Settings *userconfig.UserConfig
	localizedData
	shellData
}

// SettingsRedirectHandler serves the /settings interstitial (user
// request): settings-redirect.js redirects to the last opened tab from
// localStorage, falling back to the first tab (details in AGENTS.md).
func SettingsRedirectHandler(userCfgSrv *userconfig.Server, translator *i18n.Translator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}
		settings := userCfgSrv.Get(u.UserID)
		loc := newLocalizedData(translator, u.Lang)
		shell := newShellData()
		shell.RelBase = relBaseFor(r.URL.Path)
		data := SettingsRedirectData{
			User:          u,
			Settings:      settings,
			localizedData: loc,
			shellData:     shell,
		}
		render(w, r, "settings-redirect", data)
	}
}

// SettingsHandler serves one settings page (GET /settings/{page}); unknown
// subpaths render the 404 page via renderNotFound (see AGENTS.md).
// version/buildDate feed the about page (set from main's ldflags values);
// envCfg feeds the background page (wallpaper dir scan) and its save
// handler.
func SettingsHandler(userCfgSrv *userconfig.Server, weatherClient *weather.Client, translator *i18n.Translator, version, buildDate string, envCfg *envconfig.Config) http.HandlerFunc {
	for _, t := range settingsTabs {
		if templates.Lookup("settings-"+t.Key) == nil {
			panic("ui: settings tab without template: " + t.Key)
		}
	}
	return func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}
		page := r.PathValue("page")
		if _, ok := findSettingsTab(page); !ok {
			renderNotFound(w, r, userCfgSrv, weatherClient, translator)
			return
		}
		// The admin page itself is admin-only (user decision — the old app
		// rendered it for every user; only the nav tab was hidden, leaving
		// /settings/admin reachable by direct URL). Same guard as the
		// admin reload POST.
		if page == "admin" && !u.IsAdmin {
			response.Error(w, http.StatusForbidden, "user is not admin")
			return
		}

		settings := userCfgSrv.Get(u.UserID)
		showWeather, weatherNotConfigured := weatherHeaderState(settings, weatherClient)

		loc := newLocalizedData(translator, u.Lang)
		shell := newShellData()
		shell.RelBase = "../"
		shell.ShowWeatherNotConfigured = weatherNotConfigured

		// Weather page form values. Fresh configs default to zip/metric
		// (userconfig default.json); anything unexpected falls back the
		// same way so a radio is always checked.
		wcfg := settings.Weather
		weatherMode := wcfg.Mode
		if weatherMode != "zip" && weatherMode != "lonlat" {
			weatherMode = "zip"
		}
		weatherUnits := wcfg.Units
		if weatherUnits != "metric" && weatherUnits != "imperial" {
			weatherUnits = "metric"
		}
		groups := append([]string(nil), u.Groups...)
		slices.Sort(groups)

		// Background page form values. Get guarantees exactly one
		// backgrounds entry (normalize); unexpected values fall back so a
		// radio is always checked. Access goes through the Background()
		// method — the single access pattern for the entry.
		var bgcfg userconfig.BackgroundConfig
		if bg := settings.Background(); bg != nil {
			bgcfg = *bg
		}
		bgMode := bgcfg.Background
		if bgMode != "triangles" && bgMode != "static" && bgMode != "random" {
			bgMode = "triangles"
		}
		bgSource := bgcfg.StaticImage.Source
		if bgSource != "upload" && bgSource != "web" {
			bgSource = "upload"
		}
		// Random provider availability (user request): unsplash only with
		// UNSPLASH_API_KEY in envCfg, local only with wallpaper files; the
		// random mode stays visible but disabled when neither is available.
		unsplashOK := envCfg.UnsplashAPIKey != ""
		localOK := hasLocalWallpapers(envCfg.WallpaperDir)
		randomOK := unsplashOK || localOK
		if bgMode == "random" && !randomOK {
			bgMode = "triangles" // random unavailable: fall back like an invalid mode
		}
		bgProvider := bgcfg.RandomImage.Provider
		if bgProvider != "unsplash" && bgProvider != "local" {
			bgProvider = "unsplash" // legacy "reddit" and unknown values
		}
		if bgProvider == "unsplash" && !unsplashOK && localOK {
			bgProvider = "local"
		} else if bgProvider == "local" && !localOK && unsplashOK {
			bgProvider = "unsplash"
		}

		data := SettingsData{
			User:                      u,
			Settings:                  settings,
			Tabs:                      visibleSettingsTabs(u),
			ActiveTab:                 page,
			Theme:                     settings.Theme,
			LanguageManual:            settings.Language != nil,
			LanguageValue:             languageValue(settings.Language),
			Message:                   settingsMessageFromQuery(r, loc),
			Version:                   version,
			BuildDate:                 buildDate,
			WeatherProviderConfigured: weatherClient.Enabled(),
			WeatherMode:               weatherMode,
			WeatherZip:                stringValue(wcfg.ZipCode),
			WeatherCountry:            stringValue(wcfg.CountryCode),
			WeatherLon:                floatValue(wcfg.Lon),
			WeatherLat:                floatValue(wcfg.Lat),
			WeatherHasLonLat:          wcfg.Lon != nil && wcfg.Lat != nil,
			WeatherUnits:              weatherUnits,
			AdminGroups:               strings.Join(groups, ", "),
			BgMode:                    bgMode,
			BgStaticSource:            bgSource,
			BgWebURL:                  bgcfg.StaticImage.WebURL,
			BgRandomProvider:          bgProvider,
			BgUnsplashQuery:           bgcfg.RandomImage.UnsplashQuery,
			BgDuration:                int(bgcfg.RandomImage.Duration),
			BgBlur:                    blurString(bgcfg.Blur),
			BgDots:                    bgcfg.Dots,
			BgParticles:               particlesString(bgcfg.Particles),
			BgParticleList:            bgParticleList,
			BgHasUpload:               bgcfg.StaticImage.UploadURL != "",
			BgUploadURL:               bgcfg.StaticImage.UploadURL,
			BgHasUnsplash:             unsplashOK,
			BgHasLocalWallpapers:      localOK,
			ShowWeather:               showWeather,
			ShowClock:                 settings.Clock.Show,
			ShowSettingsText:          settings.Dashboard.ShowSettingsText,
			localizedData:             loc,
			shellData:                 shell,
		}

		// Same server-side weather attempt as the other pages: embed the
		// widget on success, otherwise the client fetches it.
		if showWeather {
			if current, err := weatherClient.QueryCurrentWeatherFailfast(r.Context(), u.Lang, &settings.Weather); err == nil {
				data.Weather = &WeatherWidgetData{
					CurrentWeather: current,
					localizedData:  loc,
					shellData:      shell,
				}
			}
		}

		render(w, r, "settings-"+page, data)
	}
}

func languageValue(l *string) string {
	if l == nil {
		return ""
	}
	return *l
}

// stringValue dereferences an optional string config field for form
// prefilling ("" when unset).
func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// floatValue formats an optional float config field for form prefilling
// ("" when unset). 'g' format matches the old app's raw number display.
func floatValue(f *float64) string {
	if f == nil {
		return ""
	}
	return strconv.FormatFloat(*f, 'g', -1, 64)
}

// settingsMessageFromQuery maps the post-save redirect query params to a
// banner (old app: ActionData form?.message rendered by Message.svelte).
func settingsMessageFromQuery(r *http.Request, loc localizedData) *settingsMessage {
	q := r.URL.Query()
	if q.Get("saved") != "" {
		return &settingsMessage{Kind: "success", Icon: "circle-check", Text: loc.T("settings.msg.saved")}
	}
	if q.Get("reloaded") != "" {
		return &settingsMessage{Kind: "success", Icon: "circle-check", Text: loc.T("settings.admin.reload-success")}
	}
	if q.Get("error") == "language" {
		return &settingsMessage{Kind: "error", Icon: "circle-xmark", Text: loc.T("settings.system.language-error")}
	}
	if q.Get("error") == "weather-empty" {
		return &settingsMessage{Kind: "error", Icon: "circle-xmark", Text: loc.T("settings.weather.error-empty")}
	}
	if q.Get("error") == "weather-geolocation" {
		return &settingsMessage{Kind: "error", Icon: "circle-xmark", Text: loc.T("settings.weather.error-geolocation")}
	}
	return nil
}

// maxSettingsFormBytes caps the body of settings form POSTs (except the
// background page, which caps its multipart body itself) — settings forms
// are small, 1MB is generous (security finding: unbounded ParseForm).
const maxSettingsFormBytes = 1 << 20

// SettingsSaveHandler saves one settings page's form (POST /settings/{page}).
//
// sysSrv/envCfg feed the admin reload action (old app: reloadSysConfig
// re-reads config.yml); weatherClient/calendarClient are the feed caches the
// admin reload clears (old app: one shared cache.clear() also covered search
// autocomplete, which is no longer cached). translator feeds the 404 page
// rendered for unknown subpaths (same as the GET handler).
func SettingsSaveHandler(userCfgSrv *userconfig.Server, sysSrv *sysconfig.Server, weatherClient *weather.Client, calendarClient *calendar.Client, translator *i18n.Translator, envCfg *envconfig.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}
		page := r.PathValue("page")
		if _, ok := findSettingsTab(page); !ok {
			renderNotFound(w, r, userCfgSrv, weatherClient, translator)
			return
		}
		// Cap the form body (memory DoS — security finding). The background
		// page is excluded: saveBackgroundSettings caps the multipart body
		// itself with the upload-size budget, and a blanket cap here would
		// break legitimate image uploads.
		if page != "background" {
			r.Body = http.MaxBytesReader(w, r.Body, maxSettingsFormBytes)
		}
		if err := r.ParseForm(); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				response.Error(w, http.StatusRequestEntityTooLarge, "form too large")
				return
			}
			slog.Error("parsing settings form failed", "err", err)
			response.Error(w, http.StatusBadRequest, "invalid form")
			return
		}

		switch page {
		case "system":
			saveSystemSettings(w, r, u, userCfgSrv)
		case "weather":
			saveWeatherSettings(w, r, u, userCfgSrv)
		case "dashboard":
			saveDashboardSettings(w, r, u, userCfgSrv)
		case "admin":
			saveAdminReload(w, r, u, userCfgSrv, sysSrv, weatherClient, calendarClient, envCfg)
		case "background":
			saveBackgroundSettings(w, r, u, userCfgSrv, envCfg)
		default:
			response.Error(w, http.StatusNotFound, "no save handler for settings page: "+page)
		}
	}
}

// saveSystemSettings saves the system page form (theme + language).
func saveSystemSettings(w http.ResponseWriter, r *http.Request, u *user.Info, userCfgSrv *userconfig.Server) {
	theme := r.Form.Get("theme")
	if theme != "system" && theme != "light" && theme != "dark" {
		// Cannot happen via the rendered form — fail fast on crafted requests.
		response.Error(w, http.StatusBadRequest, "invalid theme: "+theme)
		return
	}

	var lang *string
	if r.Form.Get("language-mode") == "manual" {
		l := r.Form.Get("language")
		if len(l) != 2 {
			// Old app: client-side check "Language code must be 2
			// characters." shown as an error banner without saving.
			http.Redirect(w, r, r.PathValue("page")+"?error=language", http.StatusSeeOther)
			return
		}
		lang = &l
	}

	// The shallow copy is safe here — only scalar/pointer fields are
	// replaced, and Set's normalize only touches the Backgrounds slice
	// header.
	next := *userCfgSrv.Get(u.UserID)
	next.Theme = theme
	next.Language = lang
	if err := userCfgSrv.Set(u.UserID, &next); err != nil {
		slog.Error("saving settings failed", "page", r.PathValue("page"), "err", err)
		response.Error(w, http.StatusInternalServerError, "saving settings failed")
		return
	}
	http.Redirect(w, r, r.PathValue("page")+"?saved=1", http.StatusSeeOther)
}

// saveWeatherSettings saves the weather page form (location mode + units)
// (old app: settings/weather/+page.svelte). Only the active mode's fields
// are updated; the other mode's saved values are kept. Weather.Show is
// owned by the dashboard page and stays untouched.
//
// User decision (deviation from the old app, which rejected empty fields
// in its client-side submit check): the active mode's fields may be
// either both filled or both empty — saving with both empty clears the
// saved location. Exactly one filled field is still an error.
func saveWeatherSettings(w http.ResponseWriter, r *http.Request, u *user.Info, userCfgSrv *userconfig.Server) {
	mode := r.Form.Get("mode")
	if mode != "zip" && mode != "lonlat" {
		// Cannot happen via the rendered form — fail fast on crafted requests.
		response.Error(w, http.StatusBadRequest, "invalid weather mode: "+mode)
		return
	}
	units := r.Form.Get("units")
	if units != "metric" && units != "imperial" {
		response.Error(w, http.StatusBadRequest, "invalid units: "+units)
		return
	}

	next := *userCfgSrv.Get(u.UserID)
	next.Weather.Mode = mode
	next.Weather.Units = units

	switch mode {
	case "zip":
		zip := r.Form.Get("zip_code")
		country := r.Form.Get("country_code")
		if (zip == "") != (country == "") {
			http.Redirect(w, r, r.PathValue("page")+"?error=weather-empty", http.StatusSeeOther)
			return
		}
		if zip == "" {
			next.Weather.ZipCode = nil
			next.Weather.CountryCode = nil
		} else {
			next.Weather.ZipCode = &zip
			next.Weather.CountryCode = &country
		}
	case "lonlat":
		lonStr := r.Form.Get("lon")
		latStr := r.Form.Get("lat")
		if (lonStr == "") != (latStr == "") {
			http.Redirect(w, r, r.PathValue("page")+"?error=weather-geolocation", http.StatusSeeOther)
			return
		}
		if lonStr == "" {
			next.Weather.Lon = nil
			next.Weather.Lat = nil
		} else {
			lon, errLon := strconv.ParseFloat(lonStr, 64)
			lat, errLat := strconv.ParseFloat(latStr, 64)
			if errLon != nil || errLat != nil {
				http.Redirect(w, r, r.PathValue("page")+"?error=weather-geolocation", http.StatusSeeOther)
				return
			}
			// Deviation from the old app: its client check `!lon || !lat`
			// rejects 0 as falsy; the port accepts valid 0 coordinates.
			next.Weather.Lon = &lon
			next.Weather.Lat = &lat
		}
	}

	if err := userCfgSrv.Set(u.UserID, &next); err != nil {
		slog.Error("saving settings failed", "page", r.PathValue("page"), "err", err)
		response.Error(w, http.StatusInternalServerError, "saving settings failed")
		return
	}
	http.Redirect(w, r, r.PathValue("page")+"?saved=1", http.StatusSeeOther)
}

// saveDashboardSettings saves the dashboard page form (tile layout/
// position + feature toggles). Old app: settings/dashboard/+page.svelte.
// Unchecked checkboxes submit nothing, so a missing field means false.
// Note: Tiles.Layout/Position are saved here but not yet consumed by the
// dashboard rendering (separate TODO, same as the old app's visuals).
func saveDashboardSettings(w http.ResponseWriter, r *http.Request, u *user.Info, userCfgSrv *userconfig.Server) {
	layout := r.Form.Get("layout")
	if layout != "center" && layout != "wide" {
		response.Error(w, http.StatusBadRequest, "invalid layout: "+layout)
		return
	}
	position := r.Form.Get("position")
	if position != "top" && position != "bottom" && position != "split" {
		response.Error(w, http.StatusBadRequest, "invalid position: "+position)
		return
	}

	next := *userCfgSrv.Get(u.UserID)
	next.Tiles.Layout = layout
	next.Tiles.Position = position
	next.Calendar.Show = r.Form.Get("calendar-show") == "on"
	next.Clock.Show = r.Form.Get("clock-show") == "on"
	next.Searchbar.Show = r.Form.Get("searchbar-show") == "on"
	next.Weather.Show = r.Form.Get("weather-show") == "on"
	next.Dashboard.ShowSettingsText = r.Form.Get("show-settings-text") == "on"
	if err := userCfgSrv.Set(u.UserID, &next); err != nil {
		slog.Error("saving settings failed", "page", r.PathValue("page"), "err", err)
		response.Error(w, http.StatusInternalServerError, "saving settings failed")
		return
	}
	http.Redirect(w, r, r.PathValue("page")+"?saved=1", http.StatusSeeOther)
}

// saveAdminReload reloads the application config (old app:
// admin/+page.server.ts reload action). Admin-gated (403); a config parse
// error fails the reload with 500 and leaves the previous config in place
// (fail-fast). All feed caches are cleared too (old app: the single shared
// cache.clear() also covered search, whose autocomplete is no longer
// cached).
func saveAdminReload(w http.ResponseWriter, r *http.Request, u *user.Info, userCfgSrv *userconfig.Server, sysSrv *sysconfig.Server, weatherClient *weather.Client, calendarClient *calendar.Client, envCfg *envconfig.Config) {
	if !u.IsAdmin {
		response.Error(w, http.StatusForbidden, "user is not admin")
		return
	}
	cfg, err := sysconfig.Load(envCfg.AppConfigFile)
	if err != nil {
		// Debug level, not Error: sysconfig errors can embed configured
		// calendar URLs (sysconfig/parse.go) including basic-auth
		// credentials, and URLs may only appear in debug logs
		// (user decision). The generic client message stays either way.
		slog.Debug("reloading sysconfig failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "reloading sysconfig failed")
		return
	}
	sysSrv.Store(cfg)
	userCfgSrv.ReloadAll()
	weatherClient.ClearCache()
	calendarClient.ClearCache()
	http.Redirect(w, r, r.PathValue("page")+"?reloaded=1", http.StatusSeeOther)
}
