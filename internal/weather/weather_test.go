package weather

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"hubleys/internal/userconfig"
)

// --- buildSearchParams tests ---

func strptr(s string) *string     { return &s }
func floatptr(f float64) *float64 { return &f }

func TestBuildSearchParams_ZipMode(t *testing.T) {
	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	got, err := buildSearchParams("en", cfg, "testkey")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	params, _ := url.ParseQuery(got)
	if params.Get("appid") != "testkey" {
		t.Errorf("appid = %q, want testkey", params.Get("appid"))
	}
	if params.Get("lang") != "en" {
		t.Errorf("lang = %q, want en", params.Get("lang"))
	}
	if params.Get("units") != "metric" {
		t.Errorf("units = %q, want metric", params.Get("units"))
	}
	if params.Get("zip") != "10115,de" {
		t.Errorf("zip = %q, want 10115,de", params.Get("zip"))
	}
}

func TestBuildSearchParams_LonLatMode(t *testing.T) {
	cfg := &userconfig.WeatherConfig{
		Mode:  "lonlat",
		Lon:   floatptr(13.4),
		Lat:   floatptr(52.5),
		Units: "imperial",
	}

	got, err := buildSearchParams("de", cfg, "testkey")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	params, _ := url.ParseQuery(got)
	if params.Get("lon") != "13.4" {
		t.Errorf("lon = %q, want 13.4", params.Get("lon"))
	}
	if params.Get("lat") != "52.5" {
		t.Errorf("lat = %q, want 52.5", params.Get("lat"))
	}
	if params.Get("units") != "imperial" {
		t.Errorf("units = %q, want imperial", params.Get("units"))
	}
}

func TestBuildSearchParams_NoAPIKey(t *testing.T) {
	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := buildSearchParams("en", cfg, "")
	if err == nil {
		t.Fatal("expected error for missing API key")
	}
	if !strings.Contains(err.Error(), "no api key") {
		t.Errorf("error %q should mention api key", err.Error())
	}
}

func TestBuildSearchParams_ZipModeMissingZip(t *testing.T) {
	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := buildSearchParams("en", cfg, "testkey")
	if err == nil {
		t.Fatal("expected error for missing zip code")
	}
	if !strings.Contains(err.Error(), "not configured") {
		t.Errorf("error %q should mention not configured", err.Error())
	}
}

func TestBuildSearchParams_ZipModeMissingCountry(t *testing.T) {
	cfg := &userconfig.WeatherConfig{
		Mode:    "zip",
		ZipCode: strptr("10115"),
		Units:   "metric",
	}

	_, err := buildSearchParams("en", cfg, "testkey")
	if err == nil {
		t.Fatal("expected error for missing country code")
	}
}

func TestBuildSearchParams_LonLatModeMissingCoords(t *testing.T) {
	cfg := &userconfig.WeatherConfig{
		Mode:  "lonlat",
		Lon:   floatptr(13.4),
		Units: "metric",
	}

	_, err := buildSearchParams("en", cfg, "testkey")
	if err == nil {
		t.Fatal("expected error for missing lat")
	}
}

func TestBuildSearchParams_EmptyZipString(t *testing.T) {
	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr(""),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := buildSearchParams("en", cfg, "testkey")
	if err == nil {
		t.Fatal("expected error for empty zip code string")
	}
}

// --- QueryCurrentWeather tests ---

const mockOWMResponse = `{
	"weather": [{"main": "Clouds", "description": "scattered clouds", "icon": "03d"}],
	"main": {"temp": 22.5, "feels_like": 21.3},
	"wind": {"speed": 5.5, "gust": 8.2},
	"visibility": 10000,
	"sys": {"sunrise": 1720000000, "sunset": 1720050000}
}`

func newMockServer(t *testing.T, response string, statusCode int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(response))
	}))
}

func TestQueryCurrentWeather_Success(t *testing.T) {
	server := newMockServer(t, mockOWMResponse, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	result, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.WeatherType != "Clouds" {
		t.Errorf("WeatherType = %q, want Clouds", result.WeatherType)
	}
	if result.WeatherText != "scattered clouds" {
		t.Errorf("WeatherText = %q, want scattered clouds", result.WeatherText)
	}
	if result.WeatherIconURL != "https://openweathermap.org/img/wn/03d.png" {
		t.Errorf("WeatherIconURL = %q, want .../03d.png", result.WeatherIconURL)
	}
	if result.Temp != 23 { // 22.5 rounds to 23
		t.Errorf("Temp = %d, want 23", result.Temp)
	}
	if result.FeelsLikeTemp != 21 { // 21.3 rounds to 21
		t.Errorf("FeelsLikeTemp = %d, want 21", result.FeelsLikeTemp)
	}
	// Metric: m/s → km/h (× 3.6)
	if result.WindSpeed != 20 { // 5.5 * 3.6 = 19.8 → 20
		t.Errorf("WindSpeed = %v, want 20", result.WindSpeed)
	}
	if result.WindGust != 30 { // 8.2 * 3.6 = 29.52 → 30
		t.Errorf("WindGust = %v, want 30", result.WindGust)
	}
	if result.Visibility != 10000 {
		t.Errorf("Visibility = %v, want 10000", result.Visibility)
	}
	if result.SunriseEpoch != 1720000000 {
		t.Errorf("SunriseEpoch = %d, want 1720000000", result.SunriseEpoch)
	}
	if result.SunsetEpoch != 1720050000 {
		t.Errorf("SunsetEpoch = %d, want 1720050000", result.SunsetEpoch)
	}
	if result.Units != "metric" {
		t.Errorf("Units = %q, want metric", result.Units)
	}
}

func TestQueryCurrentWeather_ImperialUnits(t *testing.T) {
	server := newMockServer(t, mockOWMResponse, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "imperial",
	}

	result, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Imperial: no conversion, raw mph values
	if result.WindSpeed != 6 { // 5.5 rounds to 6
		t.Errorf("WindSpeed = %v, want 6 (no conversion for imperial)", result.WindSpeed)
	}
	if result.WindGust != 8 { // 8.2 rounds to 8
		t.Errorf("WindGust = %v, want 8 (no conversion for imperial)", result.WindGust)
	}
}

func TestQueryCurrentWeather_VisibilityBelow10km(t *testing.T) {
	response := `{
		"weather": [{"main": "Fog", "description": "fog", "icon": "50d"}],
		"main": {"temp": 10.0, "feels_like": 9.0},
		"wind": {"speed": 1.0, "gust": 2.0},
		"visibility": 500,
		"sys": {"sunrise": 1720000000, "sunset": 1720050000}
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	result, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Visibility != 500 {
		t.Errorf("Visibility = %v, want 500", result.Visibility)
	}
}

func TestQueryCurrentWeather_CacheHit(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(mockOWMResponse))
	}))
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("first call failed: %v", err)
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1", callCount)
	}

	_, err = client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1 (cache should prevent second request)", callCount)
	}
}

func TestQueryCurrentWeather_APIError(t *testing.T) {
	server := newMockServer(t, `{"message":"Invalid API key"}`, http.StatusUnauthorized)
	defer server.Close()

	client := NewClient("badkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for 401 response")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error %q should mention status 401", err.Error())
	}
}

func TestQueryCurrentWeather_NotConfigured(t *testing.T) {

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)

	cfg := &userconfig.WeatherConfig{
		Mode:  "zip",
		Units: "metric",
		// No zip code or country code
	}

	_, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for unconfigured location")
	}
}

func TestQueryCurrentWeather_NoAPIKey(t *testing.T) {

	client := NewClient("", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for missing API key")
	}
}

func TestQueryCurrentWeather_EmptyWeatherArray(t *testing.T) {
	response := `{
		"weather": [],
		"main": {"temp": 22.5, "feels_like": 21.3},
		"wind": {"speed": 5.5, "gust": 8.2},
		"visibility": 10000,
		"sys": {"sunrise": 1720000000, "sunset": 1720050000}
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for empty weather array")
	}
	if !strings.Contains(err.Error(), "no weather data") {
		t.Errorf("error %q should mention no weather data", err.Error())
	}
}

// --- Forecast tests ---

const mockOWMForecastResponse = `{
	"list": [
		{
			"dt": 1798502400,
			"main": {"temp": 6.14, "feels_like": 2.44, "humidity": 92, "pressure": 1012},
			"weather": [{"main": "Rain", "description": "light rain", "icon": "10n"}],
			"wind": {"speed": 5.75, "gust": 11.91},
			"visibility": 10000
		},
		{
			"dt": 1798513200,
			"main": {"temp": 8.5, "feels_like": 5.1, "humidity": 78, "pressure": 1015},
			"weather": [{"main": "Clouds", "description": "scattered clouds", "icon": "03d"}],
			"wind": {"speed": 3.2, "gust": 6.1},
			"visibility": 8000
		}
	]
}`

func TestQueryWeatherForecast_Success(t *testing.T) {
	server := newMockServer(t, mockOWMForecastResponse, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	result, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 forecast entries, got %d", len(result))
	}

	f0 := result[0]
	if f0.Timestamp != 1798502400 {
		t.Errorf("Timestamp = %d, want 1798502400", f0.Timestamp)
	}
	if f0.WeatherType != "Rain" {
		t.Errorf("WeatherType = %q, want Rain", f0.WeatherType)
	}
	if f0.WeatherText != "light rain" {
		t.Errorf("WeatherText = %q, want light rain", f0.WeatherText)
	}
	if f0.Temp != 6 {
		t.Errorf("Temp = %d, want 6", f0.Temp)
	}
	if f0.FeelsLikeTemp != 2 {
		t.Errorf("FeelsLikeTemp = %d, want 2", f0.FeelsLikeTemp)
	}
	// Metric: 5.75 m/s * 3.6 = 20.7 → 21 km/h
	if f0.WindSpeed != 21 {
		t.Errorf("WindSpeed = %v, want 21", f0.WindSpeed)
	}
	// Metric: 11.91 m/s * 3.6 = 42.876 → 43 km/h
	if f0.WindGust != 43 {
		t.Errorf("WindGust = %v, want 43", f0.WindGust)
	}
	if f0.Visibility != 10000 {
		t.Errorf("Visibility = %d, want 10000", f0.Visibility)
	}
	if f0.Humidity != 92 {
		t.Errorf("Humidity = %d, want 92", f0.Humidity)
	}
	if f0.Pressure != 1012 {
		t.Errorf("Pressure = %d, want 1012", f0.Pressure)
	}
	if f0.Units != "metric" {
		t.Errorf("Units = %q, want metric", f0.Units)
	}

	f1 := result[1]
	if f1.Timestamp != 1798513200 {
		t.Errorf("Timestamp = %d, want 1798513200", f1.Timestamp)
	}
	if f1.WeatherType != "Clouds" {
		t.Errorf("WeatherType = %q, want Clouds", f1.WeatherType)
	}
	if f1.Visibility != 8000 {
		t.Errorf("Visibility = %d, want 8000", f1.Visibility)
	}
}

func TestQueryWeatherForecast_ImperialUnits(t *testing.T) {
	server := newMockServer(t, mockOWMForecastResponse, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "imperial",
	}

	result, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Imperial: no conversion, raw mph values
	f0 := result[0]
	if f0.WindSpeed != 6 { // 5.75 rounds to 6
		t.Errorf("WindSpeed = %v, want 6 (no conversion for imperial)", f0.WindSpeed)
	}
	if f0.WindGust != 12 { // 11.91 rounds to 12
		t.Errorf("WindGust = %v, want 12 (no conversion for imperial)", f0.WindGust)
	}
}

func TestQueryWeatherForecast_CacheHit(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(mockOWMForecastResponse))
	}))
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("first call failed: %v", err)
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1", callCount)
	}

	_, err = client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1 (cache should prevent second request)", callCount)
	}
}

func TestQueryWeatherForecast_APIError(t *testing.T) {
	server := newMockServer(t, `{"message":"Invalid API key"}`, http.StatusUnauthorized)
	defer server.Close()

	client := NewClient("badkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for 401 response")
	}
}

func TestQueryWeatherForecast_SkipsEmptyWeather(t *testing.T) {
	response := `{
		"list": [
			{
				"dt": 1798502400,
				"main": {"temp": 6.14, "feels_like": 2.44, "humidity": 92, "pressure": 1012},
				"weather": [],
				"wind": {"speed": 5.75, "gust": 11.91},
				"visibility": 10000
			},
			{
				"dt": 1798513200,
				"main": {"temp": 8.5, "feels_like": 5.1, "humidity": 78, "pressure": 1015},
				"weather": [{"main": "Clouds", "description": "scattered clouds", "icon": "03d"}],
				"wind": {"speed": 3.2, "gust": 6.1},
				"visibility": 8000
			}
		]
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	result, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != 1 {
		t.Errorf("expected 1 forecast entry (empty weather skipped), got %d", len(result))
	}
	if result[0].WeatherType != "Clouds" {
		t.Errorf("WeatherType = %q, want Clouds", result[0].WeatherType)
	}
}

// --- Validation tests ---

func TestQueryCurrentWeather_NegativeWindSpeed(t *testing.T) {
	response := `{
		"weather": [{"main": "Clear", "description": "clear sky", "icon": "01d"}],
		"main": {"temp": 20.0, "feels_like": 19.0},
		"wind": {"speed": -5.0, "gust": 10.0},
		"visibility": 10000,
		"sys": {"sunrise": 1720000000, "sunset": 1720050000}
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for negative wind speed")
	}
	if !strings.Contains(err.Error(), "wind speed") {
		t.Errorf("error %q should mention wind speed", err.Error())
	}
}

func TestQueryCurrentWeather_NegativeWindGust(t *testing.T) {
	response := `{
		"weather": [{"main": "Clear", "description": "clear sky", "icon": "01d"}],
		"main": {"temp": 20.0, "feels_like": 19.0},
		"wind": {"speed": 5.0, "gust": -3.0},
		"visibility": 10000,
		"sys": {"sunrise": 1720000000, "sunset": 1720050000}
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for negative wind gust")
	}
	if !strings.Contains(err.Error(), "wind gust") {
		t.Errorf("error %q should mention wind gust", err.Error())
	}
}

func TestQueryCurrentWeather_NegativeVisibility(t *testing.T) {
	response := `{
		"weather": [{"main": "Clear", "description": "clear sky", "icon": "01d"}],
		"main": {"temp": 20.0, "feels_like": 19.0},
		"wind": {"speed": 5.0, "gust": 10.0},
		"visibility": -100,
		"sys": {"sunrise": 1720000000, "sunset": 1720050000}
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for negative visibility")
	}
	if !strings.Contains(err.Error(), "visibility") {
		t.Errorf("error %q should mention visibility", err.Error())
	}
}

func TestQueryCurrentWeather_InvalidSunrise(t *testing.T) {
	response := `{
		"weather": [{"main": "Clear", "description": "clear sky", "icon": "01d"}],
		"main": {"temp": 20.0, "feels_like": 19.0},
		"wind": {"speed": 5.0, "gust": 10.0},
		"visibility": 10000,
		"sys": {"sunrise": 0, "sunset": 1720050000}
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryCurrentWeather(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for zero sunrise")
	}
	if !strings.Contains(err.Error(), "sunrise") {
		t.Errorf("error %q should mention sunrise", err.Error())
	}
}

func TestQueryWeatherForecast_NegativeWindSpeed(t *testing.T) {
	response := `{
		"list": [{
			"dt": 1798502400,
			"main": {"temp": 6.14, "feels_like": 2.44, "humidity": 92, "pressure": 1012},
			"weather": [{"main": "Rain", "description": "light rain", "icon": "10n"}],
			"wind": {"speed": -1.0, "gust": 5.0},
			"visibility": 10000
		}]
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for negative wind speed in forecast")
	}
	if !strings.Contains(err.Error(), "wind speed") {
		t.Errorf("error %q should mention wind speed", err.Error())
	}
}

func TestQueryWeatherForecast_InvalidHumidity(t *testing.T) {
	response := `{
		"list": [{
			"dt": 1798502400,
			"main": {"temp": 6.14, "feels_like": 2.44, "humidity": 150, "pressure": 1012},
			"weather": [{"main": "Rain", "description": "light rain", "icon": "10n"}],
			"wind": {"speed": 5.0, "gust": 10.0},
			"visibility": 10000
		}]
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for humidity > 100")
	}
	if !strings.Contains(err.Error(), "humidity") {
		t.Errorf("error %q should mention humidity", err.Error())
	}
}

func TestQueryWeatherForecast_InvalidPressure(t *testing.T) {
	response := `{
		"list": [{
			"dt": 1798502400,
			"main": {"temp": 6.14, "feels_like": 2.44, "humidity": 92, "pressure": 0},
			"weather": [{"main": "Rain", "description": "light rain", "icon": "10n"}],
			"wind": {"speed": 5.0, "gust": 10.0},
			"visibility": 10000
		}]
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for zero pressure")
	}
	if !strings.Contains(err.Error(), "pressure") {
		t.Errorf("error %q should mention pressure", err.Error())
	}
}

func TestQueryWeatherForecast_InvalidTimestamp(t *testing.T) {
	response := `{
		"list": [{
			"dt": 0,
			"main": {"temp": 6.14, "feels_like": 2.44, "humidity": 92, "pressure": 1012},
			"weather": [{"main": "Rain", "description": "light rain", "icon": "10n"}],
			"wind": {"speed": 5.0, "gust": 10.0},
			"visibility": 10000
		}]
	}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for zero timestamp")
	}
	if !strings.Contains(err.Error(), "timestamp") {
		t.Errorf("error %q should mention timestamp", err.Error())
	}
}

// rewriteTransport redirects all requests to the mock server URL.
type rewriteTransport struct {
	target string
}

func (t *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	targetURL, err := url.Parse(t.target)
	if err != nil {
		return nil, err
	}
	req.URL.Scheme = targetURL.Scheme
	req.URL.Host = targetURL.Host
	return http.DefaultTransport.RoundTrip(req)
}

func TestQueryCurrentWeatherFailfast_ZeroTimeoutSkips(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(mockOWMResponse))
	}))
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 0, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	// Failfast path is skipped: sentinel error without any API request.
	_, err := client.QueryCurrentWeatherFailfast(context.Background(), "en", cfg)
	if !errors.Is(err, ErrFailfastSkipped) {
		t.Fatalf("expected ErrFailfastSkipped, got %v", err)
	}
	if callCount != 0 {
		t.Errorf("callCount = %d, want 0 (failfast path must not query the API)", callCount)
	}

	// The max-timeout path still works.
	if _, err := client.QueryCurrentWeather(context.Background(), "en", cfg); err != nil {
		t.Fatalf("max-timeout query failed: %v", err)
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1", callCount)
	}
}

func TestQueryCurrentWeatherFailfast_CacheAndClear(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(mockOWMResponse))
	}))
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	if !client.Enabled() {
		t.Error("Enabled() = false with api key set, want true")
	}
	if NewClient("", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second).Enabled() {
		t.Error("Enabled() = true without api key, want false")
	}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	result, err := client.QueryCurrentWeatherFailfast(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("first failfast call failed: %v", err)
	}
	if result.Temp == 0 {
		t.Error("Temp = 0, want parsed value from mockOWMResponse")
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1", callCount)
	}

	// Second call — cache hit, no new request (failfast shares the cache).
	if _, err := client.QueryCurrentWeatherFailfast(context.Background(), "en", cfg); err != nil {
		t.Fatalf("second failfast call failed: %v", err)
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1 (cache should prevent second request)", callCount)
	}

	client.ClearCache()
	if _, err := client.QueryCurrentWeatherFailfast(context.Background(), "en", cfg); err != nil {
		t.Fatalf("call after ClearCache failed: %v", err)
	}
	if callCount != 2 {
		t.Errorf("callCount after ClearCache = %d, want 2", callCount)
	}
}

func TestQueryWeatherForecast_InvalidEntry(t *testing.T) {
	// dt: 0 fails entry validation → the whole query errors.
	response := `{"list": [{"dt": 0, "main": {"temp": 6.14, "feels_like": 2.44, "humidity": 92, "pressure": 1012}, "weather": [{"main": "Rain", "description": "light rain", "icon": "10n"}], "wind": {"speed": 5.75, "gust": 11.91}, "visibility": 10000}]}`
	server := newMockServer(t, response, http.StatusOK)
	defer server.Close()

	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	client.httpClient = server.Client()
	client.httpClient.Transport = &rewriteTransport{target: server.URL}

	cfg := &userconfig.WeatherConfig{
		Mode:        "zip",
		ZipCode:     strptr("10115"),
		CountryCode: strptr("de"),
		Units:       "metric",
	}

	_, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err == nil {
		t.Fatal("expected error for invalid forecast entry, got nil")
	}
	if !strings.Contains(err.Error(), "invalid forecast entry") {
		t.Errorf("error = %v, want invalid forecast entry", err)
	}
}
