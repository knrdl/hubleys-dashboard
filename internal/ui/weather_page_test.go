package ui

import (
	"strings"
	"testing"

	"hubleys/internal/i18n"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

func testWeatherForecast(ts int64, temp int, vis uint) weather.WeatherForecast {
	fc := weather.WeatherForecast{Timestamp: ts, Humidity: 80, Pressure: 1013}
	fc.Temp = temp
	fc.FeelsLikeTemp = temp - 2
	fc.WindSpeed = 10
	fc.WindGust = 20
	fc.Visibility = vis
	fc.WeatherType = "Clear"
	fc.WeatherText = "clear sky"
	fc.WeatherIconURL = "https://openweathermap.org/img/wn/01d.png"
	return fc
}

func TestNewWeatherPageDataErrors(t *testing.T) {
	u := &user.Info{UserID: "defaultuser", Lang: "en"}
	settings := &userconfig.UserConfig{}
	loc := newLocalizedData(i18n.Load(), "en")
	shell := newShellData()

	if _, err := newWeatherPageData(u, settings, &weather.CurrentWeather{}, nil, loc, shell, false); err == nil {
		t.Error("empty forecast: want error, got nil")
	}
}

func TestNewWeatherPageDataUnitsAndWidget(t *testing.T) {
	u := &user.Info{UserID: "defaultuser", Lang: "en"}
	loc := newLocalizedData(i18n.Load(), "en")
	shell := newShellData()
	forecast := []weather.WeatherForecast{testWeatherForecast(1798502400, 20, 8000)}

	settings := &userconfig.UserConfig{}
	settings.Weather.Units = "imperial"
	data, err := newWeatherPageData(u, settings, &weather.CurrentWeather{}, forecast, loc, shell, true)
	if err != nil {
		t.Fatalf("newWeatherPageData: %v", err)
	}
	if data.TempUnit != "°F" || data.SpeedUnit != "mph" {
		t.Errorf("units = %q/%q, want °F/mph", data.TempUnit, data.SpeedUnit)
	}
	if data.Weather == nil {
		t.Error("showWeather=true: header widget data should be set")
	}

	settings.Weather.Units = "metric"
	data, err = newWeatherPageData(u, settings, &weather.CurrentWeather{}, forecast, loc, shell, false)
	if err != nil {
		t.Fatalf("newWeatherPageData: %v", err)
	}
	if data.TempUnit != "°C" || data.SpeedUnit != "km/h" {
		t.Errorf("units = %q/%q, want °C/km/h", data.TempUnit, data.SpeedUnit)
	}
	if data.Weather != nil {
		t.Error("showWeather=false: header widget data should be nil")
	}
	if len(data.Rows) != 1 || len(data.Charts) != 4 {
		t.Errorf("rows = %d, charts = %d, want 1, 4", len(data.Rows), len(data.Charts))
	}
}

func TestForecastRowVisibilityAndNewDay(t *testing.T) {
	u := &user.Info{UserID: "defaultuser", Lang: "en"}
	settings := &userconfig.UserConfig{}
	loc := newLocalizedData(i18n.Load(), "en")
	shell := newShellData()
	// two entries on different local days; second has visibility capped at 10km
	day1 := int64(1798502400) // 2026-12-27
	day2 := day1 + 26*3600    // next local day
	forecast := []weather.WeatherForecast{
		testWeatherForecast(day1, 20, visibilityMax),
		testWeatherForecast(day2, 21, 8000),
	}
	data, err := newWeatherPageData(u, settings, &weather.CurrentWeather{}, forecast, loc, shell, false)
	if err != nil {
		t.Fatalf("newWeatherPageData: %v", err)
	}
	if data.Rows[0].ShowVis {
		t.Error("visibility == 10000 should hide the visibility line")
	}
	if !data.Rows[1].ShowVis || data.Rows[1].VisKM != 8 || data.Rows[1].VisM != 8000 {
		t.Errorf("row[1] vis = %+v, want ShowVis with 8km/8000m", data.Rows[1])
	}
	if data.Rows[0].NewDay || !data.Rows[1].NewDay {
		t.Errorf("NewDay = %v, %v, want false, true", data.Rows[0].NewDay, data.Rows[1].NewDay)
	}
}

func TestBuildChartEdgeCases(t *testing.T) {
	// empty data: no points, no panic
	c := buildChart("l1", nil, "l2", nil, "°", nil)
	if c.Points1 != "" || c.EntryW != 0 {
		t.Errorf("empty chart = %+v, want empty points and zero EntryW", c)
	}
	// flat series (span == 0): mid-height line
	c = buildChart("l1", []float64{5, 5, 5}, "", nil, "°", []int64{1, 2, 3})
	if !strings.Contains(c.Points1, "50") { // chartDiaH/2 = 50
		t.Errorf("flat series points = %q, want y=50 mid-height", c.Points1)
	}
	if c.ValMax != "5°" || c.ValMin != "5°" || c.ValMid != "5°" {
		t.Errorf("flat series labels = %q/%q/%q, want 5° each", c.ValMax, c.ValMid, c.ValMin)
	}
	// normal series: first point at top when it is the max
	c = buildChart("l1", []float64{10, 0}, "", nil, "°", []int64{1, 2})
	if !strings.HasPrefix(c.Points1, "40,") { // padL=40, y=0 at max
		t.Errorf("points = %q, want first point x=40,y=0", c.Points1)
	}
	// day labels: a label is emitted at each local-day boundary
	ts := []int64{1798502400, 1798502400 + 3600, 1798502400 + 26*3600}
	c = buildChart("l1", []float64{1, 2, 3}, "", nil, "", ts)
	if len(c.DayLabels) != 1 || c.DayLabels[0].TS != ts[2] {
		t.Errorf("day labels = %+v, want one at ts[2]", c.DayLabels)
	}
}
