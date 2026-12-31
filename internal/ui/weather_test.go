package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/i18n"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// Noon-UTC timestamps 10 minutes apart stay on the same local day in every
// real-world timezone; timestamps 2 days apart are always different days.
// This keeps the isNewDay tests independent of the test machine's TZ.
var (
	testTSNoon    = time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC).Unix()
	testTSSameDay = testTSNoon + 600
	testTSNextDay = testTSNoon + 2*24*3600
)

func TestIsNewDay(t *testing.T) {
	if isNewDay(testTSNoon, testTSSameDay) {
		t.Error("same-day timestamps reported as new day")
	}
	if !isNewDay(testTSNoon, testTSNextDay) {
		t.Error("timestamps 2 days apart not reported as new day")
	}
	if isNewDay(0, testTSNoon) || isNewDay(testTSNoon, 0) {
		t.Error("zero timestamp must not report a new day")
	}
}

func TestBuildChart(t *testing.T) {
	timestamps := []int64{testTSNoon, testTSSameDay, testTSNextDay}

	c := buildChart("Temp", []float64{10, 20, 30}, "", nil, "°", timestamps)

	if c.EntryW != 500.0/3.0 {
		t.Errorf("EntryW = %v, want %v", c.EntryW, 500.0/3.0)
	}
	if c.ValMax != "30°" || c.ValMin != "10°" || c.ValMid != "20°" {
		t.Errorf("labels = %q/%q/%q, want 30°/10°/20°", c.ValMax, c.ValMin, c.ValMid)
	}
	if c.Legend1 != "Temp" || c.Legend2 != "" {
		t.Errorf("legends = %q/%q", c.Legend1, c.Legend2)
	}

	// 3 points, first at x=40 (padL) with y=100 (valMin), last at y=0 (valMax)
	pts := strings.Split(c.Points1, " ")
	if len(pts) != 3 {
		t.Fatalf("Points1 has %d points, want 3: %q", len(pts), c.Points1)
	}
	if !strings.HasPrefix(pts[0], "40,100") {
		t.Errorf("first point = %q, want x=40 y=100", pts[0])
	}
	if !strings.HasSuffix(pts[2], ",0") {
		t.Errorf("last point = %q, want y=0", pts[2])
	}

	// One day boundary (index 2), label positioned at padL + 2*entryW
	if len(c.DayLabels) != 1 {
		t.Fatalf("DayLabels = %d, want 1", len(c.DayLabels))
	}
	if c.DayLabels[0].TS != testTSNextDay {
		t.Errorf("day label TS = %d, want %d", c.DayLabels[0].TS, testTSNextDay)
	}
	wantX := 40.0 + 2*(500.0/3.0)
	if c.DayLabels[0].X != wantX {
		t.Errorf("day label X = %v, want %v", c.DayLabels[0].X, wantX)
	}
}

func TestBuildChartTwoSeries(t *testing.T) {
	timestamps := []int64{testTSNoon, testTSSameDay}
	c := buildChart("Wind", []float64{5, 10}, "Gust", []float64{8, 20}, "", timestamps)

	if c.Legend2 != "Gust" || c.Points2 == "" {
		t.Error("second series missing")
	}
	// valMin/valMax span BOTH series: min 5, max 20
	if c.ValMin != "5" || c.ValMax != "20" {
		t.Errorf("labels = %q/%q, want 5/20 (span across both series)", c.ValMin, c.ValMax)
	}
	// mid = 5 + round(15/2) = 5 + 8 = 13 (JS Math.round(7.5) = 8)
	if c.ValMid != "13" {
		t.Errorf("ValMid = %q, want 13", c.ValMid)
	}
}

func TestBuildChartFlatSeries(t *testing.T) {
	// Flat series: must not emit NaN — a mid-height line is drawn instead.
	c := buildChart("H", []float64{7, 7, 7}, "", nil, "%", []int64{testTSNoon, testTSSameDay, testTSNextDay})
	if strings.Contains(c.Points1, "NaN") {
		t.Errorf("flat series emitted NaN: %q", c.Points1)
	}
	for _, p := range strings.Split(c.Points1, " ") {
		if !strings.HasSuffix(p, ",50") {
			t.Errorf("flat point = %q, want y=50 (mid height)", p)
		}
	}
}

func TestBuildChartEmpty(t *testing.T) {
	c := buildChart("X", nil, "", nil, "", nil)
	if c.Points1 != "" || c.EntryW != 0 || len(c.DayLabels) != 0 {
		t.Errorf("empty input produced non-empty chart: %+v", c)
	}
}

func TestWeatherPageRender(t *testing.T) {
	translator := i18n.Load()
	timestamps := []int64{testTSNoon, testTSSameDay, testTSNextDay}

	// ShowWeather=true exercises the page-header's .Weather evaluation.
	var headerCurrent weather.CurrentWeather
	headerJSON := `{"temp": 21, "feels_like_temp": 19, "weather_text": "scattered clouds", "weather_icon_url": "https://example.com/03d.png", "units": "metric", "wind_speed": 15, "visibility": 10000, "sunrise_epoch":` + strconv.FormatInt(testTSNoon, 10) + `, "sunset_epoch":` + strconv.FormatInt(testTSNextDay, 10) + `}`
	if err := json.Unmarshal([]byte(headerJSON), &headerCurrent); err != nil {
		t.Fatalf("unmarshal header current: %v", err)
	}

	data := WeatherPageData{
		User:     &user.Info{Lang: "en"},
		Settings: &userconfig.UserConfig{},
		Current: &weather.CurrentWeather{
			SunriseEpoch: testTSNoon,
			SunsetEpoch:  testTSNextDay,
		},
		Weather: &WeatherWidgetData{
			CurrentWeather: &headerCurrent,
			localizedData:  newLocalizedData(translator, "en"),
		},
		Rows: []ForecastRow{
			{Idx: 0, Timestamp: testTSNoon, IconURL: "https://example.com/01d.png", Text: "clear sky",
				Temp: 5, FeelsLike: 3, WindSpeed: 10, WindGust: 20, Humidity: 80, Pressure: 1013,
				ShowVis: true, VisKM: 10, VisM: 10000},
			{Idx: 1, Timestamp: testTSNextDay, IconURL: "https://example.com/02d.png", Text: "few clouds",
				Temp: 6, FeelsLike: 4, WindSpeed: 11, WindGust: 21, Humidity: 81, Pressure: 1014,
				ShowVis: true, VisKM: 0, VisM: 500, NewDay: true},
		},
		Charts: []ChartData{
			buildChart("Temperature", []float64{5, 6, 7}, "Feels like", []float64{3, 4, 5}, "°", timestamps),
			buildChart("Wind", []float64{10, 11, 12}, "Gust", []float64{20, 21, 22}, "", timestamps),
			buildChart("Humidity", []float64{80, 81, 82}, "", nil, "%", timestamps),
			buildChart("Pressure", []float64{1013, 1014, 1015}, "", nil, "", timestamps),
		},
		TempUnit:      "°C",
		SpeedUnit:     "km/h",
		ShowWeather:   true,
		ShowClock:     true,
		localizedData: newLocalizedData(translator, "en"),
	}

	var buf strings.Builder
	if err := templates.ExecuteTemplate(&buf, "weather", data); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()

	checks := []struct {
		name string
		want string
	}{
		{"title", "<title>Weather</title>"},
		{"header", `<header class="header">`},
		{"html lang", `<html lang="en"`},
		{"tbody", `id="weather-forecast-body"`},
		{"widgets.min.js", `src="static/js/widgets.min.js"`},
		{"weather.min.js", `src="static/js/weather.min.js"`},
		{"sunrise ts", `data-ts="` + strconv.FormatInt(testTSNoon, 10) + `"`},
		{"pressure attr", `data-pressure="1013"`},
		{"visibility km attr", `data-km="10"`},
		{"visibility meters", `500<span class="weather-unit-bold">m</span>`},
		{"new day row", "weather-row-newday"},
		{"temp unit", "°C"},
		{"speed unit", "km/h"},
		{"translated legend", ">Temperature</text>"},
		{"translated header", ">humidity</div>"},
		{"chart cursor", "weather-chart-cursor"},
		{"day label", "weather-day-label"},
		{"header weather widget", `class="weather-icon"`},
		{"header widget temp", ">21°"},
	}
	for _, c := range checks {
		if !strings.Contains(html, c.want) {
			t.Errorf("missing %s: %q", c.name, c.want)
		}
	}

	if n := strings.Count(html, `viewBox="0 0 540 160"`); n != 4 {
		t.Errorf("charts = %d, want 4", n)
	}
	if n := strings.Count(html, `class="weather-row`); n != 2 {
		t.Errorf("rows = %d, want 2", n)
	}
	if n := strings.Count(html, "<script>"); n != 0 {
		t.Errorf("inline scripts = %d, want 0 (CSP)", n)
	}
	if n := strings.Count(html, `data-entryw="`); n != 4 {
		t.Errorf("charts with data-entryw = %d, want 4", n)
	}
}

// TestWeatherPageHandlerNotConfigured covers the security finding "weather
// 500s without an API key": without a key (or location) the page renders
// the not-configured state instead of querying and failing.
func TestWeatherPageHandlerNotConfigured(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, WeatherPageHandler(userCfgSrv, weatherClient, i18n.Load()))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/weather", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Weather service is not configured") {
		t.Error("not-configured message missing")
	}
	if strings.Contains(body, `id="weather-root"`) {
		t.Error("forecast content must not render when not configured")
	}
}

// TestWeatherPageHandlerErrorNoLeak guards the API-key-leak security fix:
// when the upstream query fails, the client gets a generic message — the
// error chain embeds the request URL with appid=<key> and the user's
// location, which must never reach the response. A cancelled request
// context fails the query deterministically (no network): http.Client.Do
// returns a *url.Error containing the full URL.
func TestWeatherPageHandlerErrorNoLeak(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	// Configured location so the handler queries instead of rendering the
	// not-configured state (single-user mode → user "defaultuser").
	zip, country := "10115", "de"
	cfg := userCfgSrv.Get("defaultuser")
	cfg.Weather.Mode = "zip"
	cfg.Weather.ZipCode = &zip
	cfg.Weather.CountryCode = &country
	if err := userCfgSrv.Set("defaultuser", cfg); err != nil {
		t.Fatalf("setting user config: %v", err)
	}

	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("SECRET-API-KEY", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, WeatherPageHandler(userCfgSrv, weatherClient, i18n.Load()))

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // fail the upstream query deterministically, before any network
	req := httptest.NewRequest(http.MethodGet, "/weather", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "weather service unavailable") {
		t.Errorf("body should carry the generic message, got: %s", body)
	}
	for _, leak := range []string{"SECRET-API-KEY", "appid", "10115"} {
		if strings.Contains(body, leak) {
			t.Errorf("body leaks %q: %s", leak, body)
		}
	}
}

// TestNewWeatherPageData covers the handler's data assembly: row building
// (visibility semantics, new-day borders), units, and the chart stack.
// Forecast values are constructed via encoding/json, which populates the
// exported fields of the unexported embedded weatherBase.
func TestNewWeatherPageData(t *testing.T) {
	translator := i18n.Load()
	loc := newLocalizedData(translator, "en")

	var forecast []weather.WeatherForecast
	raw := `[
		{"timestamp":` + strconv.FormatInt(testTSNoon, 10) + `, "temp": 5, "feels_like_temp": 3, "wind_speed": 10, "wind_gust": 20, "visibility": 10000, "humidity": 80, "pressure": 1013, "units": "metric", "weather_text": "clear sky", "weather_icon_url": "https://example.com/01d.png"},
		{"timestamp":` + strconv.FormatInt(testTSSameDay, 10) + `, "temp": 6, "feels_like_temp": 4, "wind_speed": 11, "wind_gust": 21, "visibility": 500, "humidity": 81, "pressure": 1014, "units": "metric", "weather_text": "few clouds", "weather_icon_url": "https://example.com/02d.png"},
		{"timestamp":` + strconv.FormatInt(testTSNextDay, 10) + `, "temp": 7, "feels_like_temp": 5, "wind_speed": 12, "wind_gust": 22, "visibility": 9000, "humidity": 82, "pressure": 1015, "units": "metric", "weather_text": "rain", "weather_icon_url": "https://example.com/10d.png"}
	]`
	if err := json.Unmarshal([]byte(raw), &forecast); err != nil {
		t.Fatalf("unmarshal forecast: %v", err)
	}
	if forecast[0].Temp != 5 || forecast[0].WeatherText != "clear sky" {
		t.Fatalf("json did not populate embedded weatherBase: %+v", forecast[0])
	}

	var current weather.CurrentWeather
	rawCurrent := `{"temp": 5, "feels_like_temp": 3, "weather_text": "clear sky", "weather_icon_url": "https://example.com/01d.png", "units": "metric", "wind_speed": 10, "visibility": 10000, "sunrise_epoch":` + strconv.FormatInt(testTSNoon, 10) + `, "sunset_epoch":` + strconv.FormatInt(testTSNextDay, 10) + `}`
	if err := json.Unmarshal([]byte(rawCurrent), &current); err != nil {
		t.Fatalf("unmarshal current: %v", err)
	}

	settings := &userconfig.UserConfig{}
	settings.Weather.Units = "metric"

	data, err := newWeatherPageData(&user.Info{Lang: "en"}, settings, &current, forecast, loc, newShellData(), true)
	if err != nil {
		t.Fatalf("newWeatherPageData: %v", err)
	}

	if len(data.Rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(data.Rows))
	}
	if data.Rows[0].ShowVis {
		t.Error("visibility 10000 (capped) must hide the visibility line")
	}
	if !data.Rows[1].ShowVis || data.Rows[1].VisKM != 0 || data.Rows[1].VisM != 500 {
		t.Errorf("row 1 visibility = show:%v km:%d m:%d, want show:true km:0 m:500",
			data.Rows[1].ShowVis, data.Rows[1].VisKM, data.Rows[1].VisM)
	}
	if data.Rows[2].VisKM != 9 {
		t.Errorf("row 2 VisKM = %d, want 9", data.Rows[2].VisKM)
	}
	if data.Rows[0].NewDay || data.Rows[1].NewDay {
		t.Error("same-day rows must not get the new-day border")
	}
	if !data.Rows[2].NewDay {
		t.Error("row 2 days later must get the new-day border")
	}
	if data.Rows[1].Temp != 6 || data.Rows[1].Text != "few clouds" || data.Rows[1].Pressure != 1014 {
		t.Errorf("row 1 fields wrong: %+v", data.Rows[1])
	}

	if data.TempUnit != "°C" || data.SpeedUnit != "km/h" {
		t.Errorf("units = %q/%q, want °C/km/h", data.TempUnit, data.SpeedUnit)
	}

	if len(data.Charts) != 4 {
		t.Fatalf("charts = %d, want 4", len(data.Charts))
	}
	if data.Charts[0].Legend1 != "temperature" || data.Charts[0].Legend2 != "feels like" {
		t.Errorf("chart 1 legends = %q/%q", data.Charts[0].Legend1, data.Charts[0].Legend2)
	}
	if !strings.HasSuffix(data.Charts[0].ValMax, "°") {
		t.Errorf("chart 1 labels missing ° unit: %q", data.Charts[0].ValMax)
	}
	if data.Charts[2].Legend2 != "" || data.Charts[2].Points2 != "" {
		t.Error("humidity chart must be single-series")
	}
	if !strings.HasSuffix(data.Charts[2].ValMax, "%") {
		t.Errorf("humidity chart labels missing %%: %q", data.Charts[2].ValMax)
	}

	if !data.ShowWeather {
		t.Error("ShowWeather not propagated")
	}
	if data.Weather == nil {
		t.Error("Weather widget data must be set when ShowWeather is true")
	} else if data.Weather.Temp != 5 {
		t.Errorf("Weather widget temp = %d, want 5 (from current weather)", data.Weather.Temp)
	}

	imperial := &userconfig.UserConfig{}
	imperial.Weather.Units = "imperial"
	dataImp, err := newWeatherPageData(&user.Info{Lang: "en"}, imperial, &current, forecast, loc, newShellData(), false)
	if err != nil {
		t.Fatalf("imperial: %v", err)
	}
	if dataImp.TempUnit != "°F" || dataImp.SpeedUnit != "mph" {
		t.Errorf("imperial units = %q/%q, want °F/mph", dataImp.TempUnit, dataImp.SpeedUnit)
	}

	if _, err := newWeatherPageData(&user.Info{Lang: "en"}, settings, &current, nil, loc, newShellData(), false); err == nil {
		t.Error("empty forecast must return an error")
	}
}

// TestWeatherWidgetHandlerNoContent covers the widget handler's 204 paths:
// weather hidden by the user, no API key, or no location configured. Each
// subtest isolates one condition so a regression in any single check fails.
func TestWeatherWidgetHandlerNoContent(t *testing.T) {
	setLocation := func(t *testing.T, srv *userconfig.Server) {
		t.Helper()
		zip, country := "10115", "de"
		cfg := srv.Get("defaultuser")
		cfg.Weather.Mode = "zip"
		cfg.Weather.ZipCode = &zip
		cfg.Weather.CountryCode = &country
		if err := srv.Set("defaultuser", cfg); err != nil {
			t.Fatalf("setting user config: %v", err)
		}
	}

	tests := []struct {
		name   string
		apiKey string
		setup  func(t *testing.T, srv *userconfig.Server)
	}{
		{"show disabled", "key", func(t *testing.T, srv *userconfig.Server) {
			setLocation(t, srv)
			cfg := srv.Get("defaultuser")
			cfg.Weather.Show = false
			if err := srv.Set("defaultuser", cfg); err != nil {
				t.Fatalf("setting user config: %v", err)
			}
		}},
		{"no api key", "", setLocation},
		{"no location", "key", func(t *testing.T, srv *userconfig.Server) {}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			userCfgSrv, err := userconfig.NewServer(dir)
			if err != nil {
				t.Fatalf("userconfig server: %v", err)
			}
			tc.setup(t, userCfgSrv)

			envCfg := &envconfig.Config{SingleUserMode: true}
			weatherClient := weather.NewClient(tc.apiKey, time.Minute, 100, time.Second, time.Second)
			handler := user.Middleware(envCfg, WeatherWidgetHandler(weatherClient, userCfgSrv, i18n.Load()))

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/weather/widget", nil))

			if rec.Code != http.StatusNoContent {
				t.Errorf("status = %d, want 204", rec.Code)
			}
			if rec.Body.Len() != 0 {
				t.Errorf("body = %q, want empty", rec.Body.String())
			}
		})
	}
}

// TestWeatherWidgetHandlerErrorNoLeak guards the API-key-leak security fix
// on the widget path: an upstream failure returns a generic 500 message —
// the error chain embeds the request URL with appid=<key> and the user's
// location. A cancelled context fails the query deterministically.
func TestWeatherWidgetHandlerErrorNoLeak(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	zip, country := "10115", "de"
	cfg := userCfgSrv.Get("defaultuser")
	cfg.Weather.Mode = "zip"
	cfg.Weather.ZipCode = &zip
	cfg.Weather.CountryCode = &country
	if err := userCfgSrv.Set("defaultuser", cfg); err != nil {
		t.Fatalf("setting user config: %v", err)
	}

	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("SECRET-API-KEY", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, WeatherWidgetHandler(weatherClient, userCfgSrv, i18n.Load()))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/weather/widget", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "weather service unavailable") {
		t.Errorf("body should carry the generic message, got: %s", body)
	}
	for _, leak := range []string{"SECRET-API-KEY", "appid", "10115"} {
		if strings.Contains(body, leak) {
			t.Errorf("body leaks %q: %s", leak, body)
		}
	}
}

// TestWeatherHeaderNotConfigured covers the old app's header tri-state
// (+layout.server.ts currentWeather): API key present but no location →
// wrench link to the weather settings (NOT_CONFIGURED); no API key →
// nothing (NOT_ENABLED); configured → widget (covered by other tests).
func TestWeatherHeaderNotConfigured(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	envCfg := &envconfig.Config{SingleUserMode: true}

	// Key present, location missing (default config) → wrench link.
	weatherClient := weather.NewClient("test-key", time.Minute, 100, time.Second, time.Second)
	handler := user.Middleware(envCfg, WeatherPageHandler(userCfgSrv, weatherClient, i18n.Load()))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/weather", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `class="header-link weather-not-configured"`) {
		t.Error("header wrench link missing")
	}
	if !strings.Contains(body, `href="settings/weather"`) {
		t.Error("wrench link must point at settings/weather (flat page: no RelBase)")
	}
	if strings.Contains(body, `id="weather-widget"`) {
		t.Error("widget placeholder must not render when unconfigured")
	}

	// Nested path → RelBase prefix on the wrench link (via renderNotFound).
	nested := user.Middleware(envCfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		renderNotFound(w, r, userCfgSrv, weatherClient, i18n.Load())
	}))
	rec = httptest.NewRecorder()
	nested.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/foo/bar", nil))
	if !strings.Contains(rec.Body.String(), `href="../settings/weather"`) {
		t.Error("nested wrench link missing the RelBase prefix")
	}

	// No API key → old app NOT_ENABLED: the header shows nothing.
	noKeyClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	handler = user.Middleware(envCfg, WeatherPageHandler(userCfgSrv, noKeyClient, i18n.Load()))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/weather", nil))
	if strings.Contains(rec.Body.String(), "weather-not-configured") {
		t.Error("header must show nothing without an API key (NOT_ENABLED)")
	}
	if strings.Contains(rec.Body.String(), `id="weather-widget"`) {
		t.Error("widget placeholder must not render without an API key")
	}
}
