package userconfig

// UserConfig holds a single user's dashboard preferences.
// Matches the TypeScript UserConfig interface from the original implementation.
type UserConfig struct {
	// Version is the config schema version (see CurrentVersion for the
	// check/stamp semantics).
	Version     uint               `json:"version"`
	Theme       string             `json:"theme"`    // "system" | "light" | "dark"
	Language    *string            `json:"language"` // nil = auto-detect
	Weather     WeatherConfig      `json:"weather"`
	Clock       ClockConfig        `json:"clock"`
	Calendar    CalendarConfig     `json:"calendar"`
	Searchbar   SearchbarConfig    `json:"searchbar"`
	Dashboard   DashboardConfig    `json:"dashboard"`
	Tiles       TilesConfig        `json:"tiles"`
	Backgrounds []BackgroundConfig `json:"backgrounds"`
}

type WeatherConfig struct {
	ZipCode     *string  `json:"zip_code"`
	CountryCode *string  `json:"country_code"`
	Lon         *float64 `json:"lon"`
	Lat         *float64 `json:"lat"`
	Mode        string   `json:"mode"` // "zip" | "lonlat"
	Show        bool     `json:"show"`
	Units       string   `json:"units"` // "metric" | "imperial"
}

// IsConfigured returns true if the weather location is fully specified.
func (c *WeatherConfig) IsConfigured() bool {
	if c.Mode == "zip" {
		return c.ZipCode != nil && *c.ZipCode != "" &&
			c.CountryCode != nil && *c.CountryCode != ""
	}
	if c.Mode == "lonlat" {
		return c.Lon != nil && c.Lat != nil
	}
	return false
}

type ClockConfig struct {
	Show bool `json:"show"`
}

type CalendarConfig struct {
	Show bool `json:"show"`
}

type SearchbarConfig struct {
	Show bool `json:"show"`
}

type DashboardConfig struct {
	ShowSettingsText bool `json:"show_settings_text"`
}

type TilesConfig struct {
	Layout   string `json:"layout"`   // "center" | "wide"
	Position string `json:"position"` // "top" | "bottom" | "split"
}

type BackgroundConfig struct {
	StaticImage StaticImageConfig `json:"static_image"`
	RandomImage RandomImageConfig `json:"random_image"`
	Background  string            `json:"background"` // "triangles" | "static" | "random"
	Blur        any               `json:"blur"`       // false | "dark" | "light"
	Dots        bool              `json:"dots"`
	Particles   any               `json:"particles"` // false | particles name
}

type StaticImageConfig struct {
	Source    string `json:"source"` // "upload" | "web"
	UploadURL string `json:"upload_url"`
	WebURL    string `json:"web_url"`
}

type RandomImageConfig struct {
	Provider      string `json:"provider"` // "unsplash" | "local"
	UnsplashQuery string `json:"unsplash_query"`
	Duration      uint   `json:"duration"`
}

// CurrentVersion is the user config schema version. Load checks that a
// file's version matches it (mismatches fall back to the default config);
// Set stamps it onto every saved config.
const CurrentVersion uint = 2

// normalize ensures invariants on the config:
//   - Backgrounds always has exactly one entry
func (c *UserConfig) normalize(fallback BackgroundConfig) {
	if len(c.Backgrounds) == 0 {
		c.Backgrounds = []BackgroundConfig{fallback}
	} else if len(c.Backgrounds) > 1 {
		c.Backgrounds = c.Backgrounds[:1]
	}
}

// Background returns the single background config entry. Load/Get
// normalize to exactly one entry; nil when absent (hand-built configs in
// tests) or when the receiver itself is nil, so templates can guard with
// {{with .Settings.Background}} without erroring.
func (c *UserConfig) Background() *BackgroundConfig {
	if c == nil || len(c.Backgrounds) == 0 {
		return nil
	}
	return &c.Backgrounds[0]
}

// BlurModeOf maps a raw Blur any-field (false | "dark" | "light") to
// "dark" | "light" | "" (no overlay); anything unexpected means no
// effect. This is the single canonical blur mapping — the method below
// and ui's blurString both delegate here.
func BlurModeOf(blur any) string {
	if s, ok := blur.(string); ok && (s == "dark" || s == "light") {
		return s
	}
	return ""
}

// BlurMode renders the Blur any-field (false | "dark" | "light") as
// "dark" | "light" | "" (no overlay); anything unexpected means no effect.
func (c *BackgroundConfig) BlurMode() string {
	return BlurModeOf(c.Blur)
}

// ParticlesNames lists the valid particle effect names (old app:
// ParticlesName in src/lib/backgrounds/particles/types.d.ts, order from
// src/lib/backgrounds/particles/index.ts). ui's bgParticleList prefixes
// "" (none) for the settings radio list.
var ParticlesNames = []string{"bubbles", "circles", "drizzle", "leaves", "rain", "snow", "squares", "stars", "triangles"}

// ParticlesName renders the Particles any-field (false | effect name) as
// the validated effect name, or "" for none/unknown — mirrors BlurMode.
func (c *BackgroundConfig) ParticlesName() string {
	if c == nil {
		return ""
	}
	if s, ok := c.Particles.(string); ok {
		for _, name := range ParticlesNames {
			if s == name {
				return s
			}
		}
	}
	return ""
}

// StaticImageURL returns the root-absolute URL of the static background
// image — "/background/<upload id>" for an uploaded image (served by
// ui.BackgroundImageHandler), the configured URL for a web image — or ""
// when the mode is not "static" or no image is configured.
func (c *BackgroundConfig) StaticImageURL() string {
	if c == nil || c.Background != "static" {
		return ""
	}
	switch c.StaticImage.Source {
	case "upload":
		if c.StaticImage.UploadURL != "" {
			return "/background/" + c.StaticImage.UploadURL
		}
	case "web":
		return c.StaticImage.WebURL
	}
	return ""
}
