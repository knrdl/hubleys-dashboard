package ui

import (
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"hubleys/internal/i18n"
	"hubleys/internal/response"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// Weather detail page (/weather), ported from the old app's
// src/routes/weather/+page.svelte + LineChart.svelte + +page.server.ts.
//
// The old app formats dates, times and thousands separators via
// toLocaleString at render time. This port emits the raw values as data
// attributes and formats them client-side (js/weather.js) with the
// browser's ICU — no Go locale dependency.

// Chart geometry constants — exact port of LineChart.svelte:
// diaW 500, diaH 100, padL 40, padB 60 (viewBox "0 0 540 160").
const (
	chartDiaW = 500.0
	chartDiaH = 100.0
	chartPadL = 40.0
)

// visibilityMax mirrors the old app's `visibility === 10_000 ? true : ...`:
// OWM caps visibility at 10km; the old app treats that as "no data" and
// hides the visibility line.
const visibilityMax = 10000

// ChartDayLabel is one day-boundary label on a chart. The x position is
// precomputed server-side; the text is formatted client-side from TS.
type ChartDayLabel struct {
	X  float64
	TS int64
}

// ChartData holds the precomputed geometry for one line chart.
type ChartData struct {
	Legend1   string
	Legend2   string // empty = single-series chart
	Points1   string
	Points2   string
	ValMax    string // label incl. unit
	ValMid    string
	ValMin    string
	EntryW    float64
	DayLabels []ChartDayLabel
}

// ForecastRow is one precomputed forecast table row.
type ForecastRow struct {
	Idx       int
	Timestamp int64
	IconURL   string
	Text      string
	Temp      int
	FeelsLike int
	WindSpeed uint
	WindGust  uint
	Humidity  uint
	Pressure  uint
	ShowVis   bool // false when visibility is capped at 10km (old app: === true)
	VisKM     uint // floor(visibility/1000); 0 → show raw meters instead
	VisM      uint
	NewDay    bool // 8px top border, like the old app's border-t-8
}

// WeatherPageData is the template data for /weather. The header fields
// mirror ClockData so all pages share the page-header template.
// NotConfigured renders the not-configured state instead of the forecast
// (no API key or no location) — Current/Rows/Charts stay nil then and
// ShowWeather is false, so the header shows no weather widget (with an
// API key but no location it shows the wrench link to the weather
// settings instead — ShowWeatherNotConfigured).
type WeatherPageData struct {
	User             *user.Info
	Settings         *userconfig.UserConfig
	Current          *weather.CurrentWeather
	Weather          *WeatherWidgetData // header weather widget
	Rows             []ForecastRow
	Charts           []ChartData
	TempUnit         string
	SpeedUnit        string
	NotConfigured    bool
	ShowWeather      bool
	ShowClock        bool
	ShowSettingsText bool
	IsDashboard      bool
	localizedData
	shellData
}

// isNewDay reports whether two epochs fall on different days (server-local
// time, like the old app's Date.getDay() comparison at SSR time).
func isNewDay(oldTS, newTS int64) bool {
	if oldTS == 0 || newTS == 0 {
		return false
	}
	oldDay := time.Unix(oldTS, 0).Local().YearDay()
	newDay := time.Unix(newTS, 0).Local().YearDay()
	return oldDay != newDay
}

// buildChart precomputes one chart's geometry. Direct port of
// LineChart.svelte: valMin/valMax span both series, entryW = diaW/count,
// point y = diaH - (e-valMin)*diaH/(valMax-valMin), mid label =
// valMin + round((valMax-valMin)/2).
func buildChart(legend1 string, data1 []float64, legend2 string, data2 []float64, unit string, timestamps []int64) ChartData {
	c := ChartData{Legend1: legend1, Legend2: legend2}
	if len(data1) == 0 || len(timestamps) == 0 {
		return c
	}

	// data1 is non-empty (guard above); data2 may be nil — Concat handles that
	both := slices.Concat(data1, data2)
	valMin, valMax := slices.Min(both), slices.Max(both)

	c.EntryW = chartDiaW / float64(len(timestamps))
	span := valMax - valMin

	points := func(data []float64) string {
		var sb strings.Builder
		for i, e := range data {
			x := chartPadL + float64(i)*c.EntryW
			var y float64
			if span == 0 {
				// Flat series: the old app emits NaN points (renders
				// nothing). Draw a mid-height line instead.
				y = chartDiaH / 2
			} else {
				y = chartDiaH - (e-valMin)*chartDiaH/span
			}
			if i > 0 {
				sb.WriteByte(' ')
			}
			sb.WriteString(strconv.FormatFloat(x, 'f', -1, 64))
			sb.WriteByte(',')
			sb.WriteString(strconv.FormatFloat(y, 'f', -1, 64))
		}
		return sb.String()
	}

	mid := valMin + math.Round(span/2)
	c.Points1 = points(data1)
	c.Points2 = points(data2)
	c.ValMax = fmt.Sprintf("%d%s", int64(valMax), unit)
	c.ValMid = fmt.Sprintf("%d%s", int64(mid), unit)
	c.ValMin = fmt.Sprintf("%d%s", int64(valMin), unit)

	for i := 1; i < len(timestamps); i++ {
		if isNewDay(timestamps[i-1], timestamps[i]) {
			c.DayLabels = append(c.DayLabels, ChartDayLabel{
				X:  chartPadL + float64(i)*c.EntryW,
				TS: timestamps[i],
			})
		}
	}
	return c
}

// WeatherPageHandler serves GET /weather. Like the old app's
// +page.server.ts, it loads forecast + current weather server-side. When
// weather is not configured (no API key or no location) it renders a
// not-configured state instead of querying — the old app queries
// unconditionally and 500s, which helps nobody (user request). Upstream
// failures send a generic message to the client and log details via slog
// (no-leak rule, see AGENTS.md).
// weatherHeaderState computes the shell header's weather state (old app:
// +layout.server.ts currentWeather): showWidget when the weather widget or
// its client-fetch placeholder renders; showNotConfigured when the wrench
// link to the weather settings renders instead (old app: NOT_CONFIGURED).
// Without an API key or with weather disabled the header shows nothing
// (old app: NOT_ENABLED).
func weatherHeaderState(settings *userconfig.UserConfig, weatherClient *weather.Client) (showWidget, showNotConfigured bool) {
	if !settings.Weather.Show || !weatherClient.Enabled() {
		return false, false
	}
	configured := settings.Weather.IsConfigured()
	return configured, !configured
}

func WeatherPageHandler(userCfgSrv *userconfig.Server, weatherClient *weather.Client, translator *i18n.Translator) http.HandlerFunc {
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

		if !weatherClient.Enabled() || !settings.Weather.IsConfigured() {
			render(w, r, "weather", WeatherPageData{
				User:             u,
				Settings:         settings,
				NotConfigured:    true,
				ShowClock:        settings.Clock.Show,
				ShowSettingsText: settings.Dashboard.ShowSettingsText,
				localizedData:    loc,
				shellData:        shell,
			})
			return
		}

		// Forecast and current weather are independent upstream calls — run
		// them concurrently so the page waits for one max timeout, not two.
		var wg sync.WaitGroup
		var forecast []weather.WeatherForecast
		var current *weather.CurrentWeather
		var forecastErr, currentErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			forecast, forecastErr = weatherClient.QueryWeatherForecast(r.Context(), u.Lang, &settings.Weather)
		}()
		go func() {
			defer wg.Done()
			current, currentErr = weatherClient.QueryCurrentWeather(r.Context(), u.Lang, &settings.Weather)
		}()
		wg.Wait()
		if forecastErr != nil {
			slog.Error("weather forecast query failed", "err", forecastErr)
			response.Error(w, http.StatusInternalServerError, "weather service unavailable")
			return
		}
		if currentErr != nil {
			slog.Error("current weather query failed", "err", currentErr)
			response.Error(w, http.StatusInternalServerError, "weather service unavailable")
			return
		}

		data, err := newWeatherPageData(u, settings, current, forecast, loc, shell, showWeather)
		if err != nil {
			slog.Error("building weather page data failed", "err", err)
			response.Error(w, http.StatusInternalServerError, "weather service unavailable")
			return
		}
		render(w, r, "weather", data)
	}
}

// newWeatherPageData assembles the template data from the fetched weather.
// Extracted from the handler so the row/chart building is unit-testable
// without network access.
func newWeatherPageData(u *user.Info, settings *userconfig.UserConfig, current *weather.CurrentWeather, forecast []weather.WeatherForecast, loc localizedData, shell shellData, showWeather bool) (WeatherPageData, error) {
	if len(forecast) == 0 {
		return WeatherPageData{}, fmt.Errorf("weather api returned empty forecast")
	}

	tempUnit, speedUnit := "°C", "km/h"
	if settings.Weather.Units == "imperial" {
		tempUnit, speedUnit = "°F", "mph"
	}

	timestamps := make([]int64, len(forecast))
	temps := make([]float64, len(forecast))
	feels := make([]float64, len(forecast))
	winds := make([]float64, len(forecast))
	gusts := make([]float64, len(forecast))
	hums := make([]float64, len(forecast))
	press := make([]float64, len(forecast))
	rows := make([]ForecastRow, len(forecast))

	for i, fc := range forecast {
		timestamps[i] = fc.Timestamp
		temps[i] = float64(fc.Temp)
		feels[i] = float64(fc.FeelsLikeTemp)
		winds[i] = float64(fc.WindSpeed)
		gusts[i] = float64(fc.WindGust)
		hums[i] = float64(fc.Humidity)
		press[i] = float64(fc.Pressure)
		rows[i] = ForecastRow{
			Idx:       i,
			Timestamp: fc.Timestamp,
			IconURL:   fc.WeatherIconURL,
			Text:      fc.WeatherText,
			Temp:      fc.Temp,
			FeelsLike: fc.FeelsLikeTemp,
			WindSpeed: fc.WindSpeed,
			WindGust:  fc.WindGust,
			Humidity:  fc.Humidity,
			Pressure:  fc.Pressure,
			ShowVis:   fc.Visibility != visibilityMax,
			VisKM:     fc.Visibility / 1000,
			VisM:      fc.Visibility,
			NewDay:    i > 0 && isNewDay(forecast[i-1].Timestamp, fc.Timestamp),
		}
	}

	// Chart stack, same order/series/units as the old app's +page.svelte.
	charts := []ChartData{
		buildChart(loc.T("weather.temperature"), temps, loc.T("weather.feelslike"), feels, "°", timestamps),
		buildChart(loc.T("weather.wind"), winds, loc.T("weather.gust"), gusts, "", timestamps),
		buildChart(loc.T("weather.humidity"), hums, "", nil, "%", timestamps),
		buildChart(loc.T("weather.pressure"), press, "", nil, "", timestamps),
	}

	data := WeatherPageData{
		User:             u,
		Settings:         settings,
		Current:          current,
		Rows:             rows,
		Charts:           charts,
		TempUnit:         tempUnit,
		SpeedUnit:        speedUnit,
		ShowWeather:      showWeather,
		ShowClock:        settings.Clock.Show,
		ShowSettingsText: settings.Dashboard.ShowSettingsText,
		localizedData:    loc,
		shellData:        shell,
	}
	if showWeather {
		// The header renders the weather widget from the same current
		// weather the page already fetched.
		data.Weather = &WeatherWidgetData{
			CurrentWeather: current,
			localizedData:  loc,
			shellData:      shell,
		}
	}
	return data, nil
}

type WeatherWidgetData struct {
	*weather.CurrentWeather
	localizedData
	shellData
}

// WeatherWidgetHandler renders the weather widget HTML fragment.
// Returns 204 No Content if weather is not enabled or not configured.
// The client swaps this HTML into the dashboard placeholder.
func WeatherWidgetHandler(weatherClient *weather.Client, userCfgSrv *userconfig.Server, translator *i18n.Translator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}

		settings := userCfgSrv.Get(u.UserID)
		if !settings.Weather.Show || !weatherClient.Enabled() || !settings.Weather.IsConfigured() {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		current, err := weatherClient.QueryCurrentWeather(r.Context(), u.Lang, &settings.Weather)
		if err != nil {
			slog.Error("weather widget query failed", "err", err)
			response.Error(w, http.StatusInternalServerError, "weather service unavailable")
			return
		}

		data := &WeatherWidgetData{
			CurrentWeather: current,
			localizedData:  newLocalizedData(translator, u.Lang),
		}

		render(w, r, "weather-widget", data)
	}
}
