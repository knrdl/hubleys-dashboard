package weather

import "fmt"

// --- Shared OWM API response types ---

// owmWeather is a single weather condition entry in OWM API responses.
type owmWeather struct {
	Main        string `json:"main"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

// owmWind holds wind speed and gust from OWM API responses.
type owmWind struct {
	Speed float64 `json:"speed"`
	Gust  float64 `json:"gust"`
}

func (w owmWind) validate() error {
	if w.Speed < 0 {
		return fmt.Errorf("wind speed must be non-negative, got %f", w.Speed)
	}
	if w.Gust < 0 {
		return fmt.Errorf("wind gust must be non-negative, got %f", w.Gust)
	}
	return nil
}

// --- Shared result base ---

// weatherBase holds fields common to CurrentWeather and WeatherForecast.
// Embedded in both; JSON fields are flattened by encoding/json.
type weatherBase struct {
	WeatherType    string `json:"weather_type"`
	WeatherText    string `json:"weather_text"`
	WeatherIconURL string `json:"weather_icon_url"`

	Temp          int `json:"temp"`            // can be negative (below freezing)
	FeelsLikeTemp int `json:"feels_like_temp"` // can be negative

	WindSpeed uint `json:"wind_speed"` // km/h (metric) or mph (imperial), always >= 0
	WindGust  uint `json:"wind_gust"`  // always >= 0

	// Visibility in meters. 10000 means "max" (10km+) — clients can interpret this.
	Visibility uint `json:"visibility"`

	Units string `json:"units"`
}

// CurrentWeather holds current weather data for a location.
type CurrentWeather struct {
	weatherBase
	SunriseEpoch int64 `json:"sunrise_epoch"`
	SunsetEpoch  int64 `json:"sunset_epoch"`
}

// WeatherForecast is a single forecast entry returned by QueryWeatherForecast.
type WeatherForecast struct {
	weatherBase
	Timestamp int64 `json:"timestamp"`
	Humidity  uint  `json:"humidity"` // 0-100
	Pressure  uint  `json:"pressure"` // hPa, always > 0
}

// --- OpenWeatherMap API response types ---
// Numeric fields use float64 for raw JSON parsing. Validation happens
// after decoding, before converting to the unsigned result types.

// owmCurrentResponse matches the OpenWeatherMap /data/2.5/weather response.
type owmCurrentResponse struct {
	Weather []owmWeather `json:"weather"`
	Main    struct {
		Temp      float64 `json:"temp"`
		FeelsLike float64 `json:"feels_like"`
	} `json:"main"`
	Wind       owmWind `json:"wind"`
	Visibility uint    `json:"visibility"`
	Sys        struct {
		Sunrise int64 `json:"sunrise"`
		Sunset  int64 `json:"sunset"`
	} `json:"sys"`
}

// validate checks that all numeric fields are within valid ranges.
// Returns an error describing the first invalid field found.
// Visibility is uint so the JSON decoder already rejects negative values.
func (r *owmCurrentResponse) validate() error {
	if err := r.Wind.validate(); err != nil {
		return err
	}
	if r.Sys.Sunrise <= 0 {
		return fmt.Errorf("sunrise epoch must be positive, got %d", r.Sys.Sunrise)
	}
	if r.Sys.Sunset <= 0 {
		return fmt.Errorf("sunset epoch must be positive, got %d", r.Sys.Sunset)
	}
	return nil
}

// owmForecastResponse matches the OpenWeatherMap /data/2.5/forecast response.
type owmForecastResponse struct {
	List []owmForecastItem `json:"list"`
}

// owmForecastItem is a single entry in the forecast list.
type owmForecastItem struct {
	Dt      int64        `json:"dt"`
	Weather []owmWeather `json:"weather"`
	Main    struct {
		Temp      float64 `json:"temp"`
		FeelsLike float64 `json:"feels_like"`
		Humidity  float64 `json:"humidity"`
		Pressure  float64 `json:"pressure"`
	} `json:"main"`
	Wind       owmWind `json:"wind"`
	Visibility uint    `json:"visibility"`
}

// validate checks that all numeric fields are within valid ranges.
// Visibility is uint so the JSON decoder already rejects negative values.
func (item *owmForecastItem) validate() error {
	if item.Dt <= 0 {
		return fmt.Errorf("timestamp must be positive, got %d", item.Dt)
	}
	if err := item.Wind.validate(); err != nil {
		return err
	}
	if item.Main.Humidity < 0 || item.Main.Humidity > 100 {
		return fmt.Errorf("humidity must be 0-100, got %f", item.Main.Humidity)
	}
	if item.Main.Pressure <= 0 {
		return fmt.Errorf("pressure must be positive, got %f", item.Main.Pressure)
	}
	return nil
}
