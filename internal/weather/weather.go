package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"time"

	"hubleys/internal/httpclient"
	"hubleys/internal/httpclient/httpcache"
	"hubleys/internal/userconfig"
)

const apiBaseURL = "https://api.openweathermap.org/data/2.5"

// ErrFailfastSkipped is returned by QueryCurrentWeatherFailfast when the
// failfast timeout is 0 — the failfast path is disabled
// (SERVER_REQUEST_FAILFAST_TIMEOUT=0) and no API request is made.
var ErrFailfastSkipped = errors.New("failfast path skipped (failfast timeout is 0)")

// Client queries the OpenWeatherMap API and caches responses.
type Client struct {
	apiKey          string
	cache           *httpcache.Cache
	httpClient      *http.Client
	failfastTimeout time.Duration
	maxTimeout      time.Duration
}

// NewClient creates a weather API client with its own internal cache.
//   - apiKey: OpenWeatherMap API key
//   - cacheTTL: how long to cache API responses
//   - cacheMaxEntries: maximum cache entries (0 = unlimited)
//   - failfastTimeout: timeout for failfast requests (e.g. dashboard widgets);
//     0 skips the failfast path entirely
//   - maxTimeout: timeout for non-failfast requests (e.g. settings page)
func NewClient(apiKey string, cacheTTL time.Duration, cacheMaxEntries int, failfastTimeout, maxTimeout time.Duration) *Client {
	return &Client{
		apiKey:          apiKey,
		cache:           httpcache.New(cacheTTL, cacheMaxEntries),
		httpClient:      &http.Client{},
		failfastTimeout: failfastTimeout,
		maxTimeout:      maxTimeout,
	}
}

// Enabled returns true if an API key is configured.
func (c *Client) Enabled() bool {
	return c.apiKey != ""
}

// ClearCache empties the response cache.
func (c *Client) ClearCache() {
	c.cache.Clear()
}

// buildSearchParams constructs the OpenWeatherMap query string from the
// user's weather configuration. Returns an error if the location is not
// properly configured.
func buildSearchParams(lang string, cfg *userconfig.WeatherConfig, apiKey string) (string, error) {
	if apiKey == "" {
		return "", fmt.Errorf("no api key given")
	}

	params := url.Values{}
	params.Set("appid", apiKey)
	params.Set("lang", lang)
	params.Set("units", cfg.Units)

	if cfg.Mode == "zip" && cfg.ZipCode != nil && *cfg.ZipCode != "" && cfg.CountryCode != nil && *cfg.CountryCode != "" {
		params.Set("zip", *cfg.ZipCode+","+*cfg.CountryCode)
	} else if cfg.Mode == "lonlat" && cfg.Lon != nil && cfg.Lat != nil {
		params.Set("lon", fmt.Sprintf("%g", *cfg.Lon))
		params.Set("lat", fmt.Sprintf("%g", *cfg.Lat))
	} else {
		return "", fmt.Errorf("weather for user not configured")
	}

	return params.Encode(), nil
}

// QueryCurrentWeather fetches the current weather using the max timeout.
// Results are cached by request URL.
func (c *Client) QueryCurrentWeather(ctx context.Context, lang string, cfg *userconfig.WeatherConfig) (*CurrentWeather, error) {
	return c.queryCurrentWeather(ctx, lang, cfg, c.maxTimeout)
}

// QueryCurrentWeatherFailfast fetches the current weather using the short
// failfast timeout. Used for dashboard widgets where a slow API should not
// block page rendering. With a zero failfastTimeout the failfast path is
// skipped: ErrFailfastSkipped is returned immediately without querying the
// API, so callers fall back to client-side fetching.
func (c *Client) QueryCurrentWeatherFailfast(ctx context.Context, lang string, cfg *userconfig.WeatherConfig) (*CurrentWeather, error) {
	if c.failfastTimeout == 0 {
		return nil, ErrFailfastSkipped
	}
	return c.queryCurrentWeather(ctx, lang, cfg, c.failfastTimeout)
}

func (c *Client) queryCurrentWeather(ctx context.Context, lang string, cfg *userconfig.WeatherConfig, timeout time.Duration) (*CurrentWeather, error) {
	search, err := buildSearchParams(lang, cfg, c.apiKey)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBaseURL+"/weather?"+search, nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}

	return httpclient.FetchCached(c.httpClient, c.cache, req.URL.String(), req, timeout, func(r io.Reader) (*CurrentWeather, error) {
		var apiResp owmCurrentResponse
		if err := json.NewDecoder(r).Decode(&apiResp); err != nil {
			return nil, fmt.Errorf("decoding response: %w", err)
		}
		if err := apiResp.validate(); err != nil {
			return nil, fmt.Errorf("invalid api response: %w", err)
		}
		if len(apiResp.Weather) == 0 {
			return nil, fmt.Errorf("weather api returned no weather data")
		}
		return transformCurrent(&apiResp, cfg.Units), nil
	})
}

// QueryWeatherForecast fetches the weather forecast for the given user config.
// Results are cached by request URL.
func (c *Client) QueryWeatherForecast(ctx context.Context, lang string, cfg *userconfig.WeatherConfig) ([]WeatherForecast, error) {
	search, err := buildSearchParams(lang, cfg, c.apiKey)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBaseURL+"/forecast?"+search, nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}

	return httpclient.FetchCached(c.httpClient, c.cache, req.URL.String(), req, c.maxTimeout, func(r io.Reader) ([]WeatherForecast, error) {
		var apiResp owmForecastResponse
		if err := json.NewDecoder(r).Decode(&apiResp); err != nil {
			return nil, fmt.Errorf("decoding response: %w", err)
		}
		return transformForecast(&apiResp, cfg.Units)
	})
}

// transformCurrent converts an OWM current weather response to our result type.
func transformCurrent(apiResp *owmCurrentResponse, units string) *CurrentWeather {
	isMetric := units == "metric"
	w := apiResp.Weather[0]

	windSpeed, windGust := apiResp.Wind.Speed, apiResp.Wind.Gust
	if isMetric {
		windSpeed *= 3.6
		windGust *= 3.6
	}

	return &CurrentWeather{
		weatherBase: weatherBase{
			WeatherType:    w.Main,
			WeatherText:    w.Description,
			WeatherIconURL: "https://openweathermap.org/img/wn/" + w.Icon + ".png",
			Temp:           int(math.Round(apiResp.Main.Temp)),
			FeelsLikeTemp:  int(math.Round(apiResp.Main.FeelsLike)),
			WindSpeed:      uint(math.Round(windSpeed)),
			WindGust:       uint(math.Round(windGust)),
			Visibility:     apiResp.Visibility,
			Units:          units,
		},
		SunriseEpoch: apiResp.Sys.Sunrise,
		SunsetEpoch:  apiResp.Sys.Sunset,
	}
}

// transformForecast converts an OWM forecast response to our result type.
// Entries with empty weather arrays or invalid data are skipped.
func transformForecast(apiResp *owmForecastResponse, units string) ([]WeatherForecast, error) {
	isMetric := units == "metric"
	forecast := make([]WeatherForecast, 0, len(apiResp.List))

	for _, item := range apiResp.List {
		if err := item.validate(); err != nil {
			return nil, fmt.Errorf("invalid forecast entry: %w", err)
		}
		if len(item.Weather) == 0 {
			continue
		}
		w := item.Weather[0]

		windSpeed, windGust := item.Wind.Speed, item.Wind.Gust
		if isMetric {
			windSpeed *= 3.6
			windGust *= 3.6
		}

		forecast = append(forecast, WeatherForecast{
			weatherBase: weatherBase{
				WeatherType:    w.Main,
				WeatherText:    w.Description,
				WeatherIconURL: "https://openweathermap.org/img/wn/" + w.Icon + ".png",
				Temp:           int(math.Round(item.Main.Temp)),
				FeelsLikeTemp:  int(math.Round(item.Main.FeelsLike)),
				WindSpeed:      uint(math.Round(windSpeed)),
				WindGust:       uint(math.Round(windGust)),
				Visibility:     item.Visibility,
				Units:          units,
			},
			Timestamp: item.Dt,
			Humidity:  uint(math.Round(item.Main.Humidity)),
			Pressure:  uint(math.Round(item.Main.Pressure)),
		})
	}

	return forecast, nil
}
