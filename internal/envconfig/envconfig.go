package envconfig

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"hubleys/internal/strutil"
)

// Config holds all environment-driven settings for the application.
type Config struct {
	LogLevel string

	AppConfigFile    string
	FaviconFile      string
	UsersDir         string
	LogosDir         string
	FallbackLogosDir string
	WallpaperDir     string

	BackgroundImgMaxUploadMB uint // 0 = uploads disabled

	HTTPHeaderUserID    string
	HTTPHeaderUsername  string
	HTTPHeaderEmail     string
	HTTPHeaderGroups    string
	HTTPHeaderGroupsSep string

	ServerRequestFailfastTimeout uint // milliseconds; 0 = skip the failfast path
	ServerRequestMaxTimeout      uint // milliseconds
	ServerRequestCacheTTL        uint // minutes

	SingleUserMode bool

	Admins            []string
	UnsplashAPIKey    string
	OpenweathermapKey string
}

// Load reads all configuration from environment variables, applying defaults.
func Load() (*Config, error) {
	c := &Config{
		LogLevel:            getEnv("LOG_LEVEL", "info"),
		AppConfigFile:       getEnv("APP_CONFIG_FILE", "/data/config.yml"),
		FaviconFile:         getEnv("FAVICON_FILE", "/data/favicon.png"),
		UsersDir:            getEnv("USERS_DIR", "/data/users"),
		LogosDir:            getEnv("LOGOS_DIR", "/data/logos"),
		FallbackLogosDir:    getEnv("FALLBACK_LOGOS_DIR", ""),
		WallpaperDir:        getEnv("WALLPAPER_DIR", "/data/wallpaper"),
		HTTPHeaderUserID:    getEnv("HTTP_HEADER_USERID", "Remote-User"),
		HTTPHeaderUsername:  getEnv("HTTP_HEADER_USERNAME", "Remote-Name"),
		HTTPHeaderEmail:     getEnv("HTTP_HEADER_EMAIL", "Remote-Email"),
		HTTPHeaderGroups:    getEnv("HTTP_HEADER_GROUPS", "Remote-Groups"),
		HTTPHeaderGroupsSep: getEnv("HTTP_HEADER_GROUPS_SEPARATOR", ""),
		UnsplashAPIKey:      os.Getenv("UNSPLASH_API_KEY"),
		OpenweathermapKey:   os.Getenv("OPENWEATHERMAP_API_KEY"),
	}

	var err error

	c.BackgroundImgMaxUploadMB, err = getEnvUint("BACKGROUND_IMG_MAX_UPLOAD_MB", 10)
	if err != nil {
		return nil, fmt.Errorf("BACKGROUND_IMG_MAX_UPLOAD_MB: %w", err)
	}

	c.ServerRequestFailfastTimeout, err = getEnvUint("SERVER_REQUEST_FAILFAST_TIMEOUT", 333)
	if err != nil {
		return nil, fmt.Errorf("SERVER_REQUEST_FAILFAST_TIMEOUT: %w", err)
	}

	c.ServerRequestMaxTimeout, err = getEnvUint("SERVER_REQUEST_MAX_TIMEOUT", 15000)
	if err != nil {
		return nil, fmt.Errorf("SERVER_REQUEST_MAX_TIMEOUT: %w", err)
	}
	if c.ServerRequestMaxTimeout == 0 {
		return nil, fmt.Errorf("SERVER_REQUEST_MAX_TIMEOUT must be positive, got %d", c.ServerRequestMaxTimeout)
	}

	c.ServerRequestCacheTTL, err = getEnvUint("SERVER_REQUEST_CACHE_TTL", 10)
	if err != nil {
		return nil, fmt.Errorf("SERVER_REQUEST_CACHE_TTL: %w", err)
	}

	c.SingleUserMode = isTruthy(getEnv("SINGLE_USER_MODE", "false"))

	c.Admins, err = parseAdmins(os.Getenv("ADMINS"), os.Getenv("ADMIN_USERIDS"))
	if err != nil {
		return nil, err
	}

	if err := validateLogLevel(c.LogLevel); err != nil {
		return nil, err
	}

	return c, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvUint(key string, fallback uint) (uint, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid unsigned integer %q", v)
	}
	return uint(n), nil
}

func isTruthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes":
		return true
	}
	return false
}

func validateLogLevel(level string) error {
	switch level {
	case "debug", "info", "warn", "error":
		return nil
	}
	return fmt.Errorf("invalid LOG_LEVEL %q: must be one of debug, info, warn, error", level)
}

// parseAdmins combines ADMINS and ADMIN_USERIDS into a single list of
// "user:x" or "group:y" identifiers.
// ADMINS entries are split on comma, semicolon, or pipe (not colon, since
// entries themselves contain colons like "user:alice").
// ADMIN_USERIDS entries are split on comma, semicolon, colon, or pipe.
// Returns an error if any ADMINS entry lacks a "user:" or "group:" prefix.
func parseAdmins(adminsEnv, adminUserIDsEnv string) ([]string, error) {
	admins := strutil.SplitOn(adminsEnv, ',', ';', '|')
	userIDs := strutil.SplitOn(adminUserIDsEnv, ',', ';', ':', '|')

	result := make([]string, 0, len(admins)+len(userIDs))
	for _, a := range admins {
		if !strings.HasPrefix(a, "user:") && !strings.HasPrefix(a, "group:") {
			return nil, fmt.Errorf("invalid admin identifier %q: must start with \"user:\" or \"group:\"", a)
		}
		result = append(result, a)
	}
	for _, id := range userIDs {
		result = append(result, "user:"+id)
	}
	return result, nil
}
