package weather

import (
	"context"
	"net/http"
	"testing"
	"time"

	"hubleys/internal/userconfig"
)

func TestQueryWeatherForecast_NotConfigured(t *testing.T) {
	client := NewClient("testkey", 5*time.Minute, 0, 500*time.Millisecond, 5*time.Second)
	// zip mode without zip code: buildSearchParams fails before any request
	cfg := &userconfig.WeatherConfig{Mode: "zip", Units: "metric"}
	if _, err := client.QueryWeatherForecast(context.Background(), "en", cfg); err == nil {
		t.Fatal("expected error for unconfigured forecast, got nil")
	}
}

func TestQueryWeatherForecast_InvalidJSON(t *testing.T) {
	server := newMockServer(t, `not json at all`, http.StatusOK)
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
		t.Fatal("expected decode error for invalid JSON, got nil")
	}
}

func TestQueryWeatherForecast_EmptyList(t *testing.T) {
	server := newMockServer(t, `{"list":[]}`, http.StatusOK)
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
	forecast, err := client.QueryWeatherForecast(context.Background(), "en", cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(forecast) != 0 {
		t.Errorf("forecast = %d entries, want 0", len(forecast))
	}
}
