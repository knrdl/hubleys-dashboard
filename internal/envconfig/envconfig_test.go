package envconfig

import (
	"os"
	"testing"
)

// clearEnv unsets all known env vars so each test starts clean.
func clearEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"LOG_LEVEL", "APP_CONFIG_FILE", "FAVICON_FILE", "USERS_DIR",
		"LOGOS_DIR", "WALLPAPER_DIR", "BACKGROUND_IMG_MAX_UPLOAD_MB",
		"HTTP_HEADER_USERID", "HTTP_HEADER_USERNAME", "HTTP_HEADER_EMAIL",
		"HTTP_HEADER_GROUPS", "HTTP_HEADER_GROUPS_SEPARATOR",
		"SERVER_REQUEST_FAILFAST_TIMEOUT", "SERVER_REQUEST_MAX_TIMEOUT",
		"SERVER_REQUEST_CACHE_TTL", "SINGLE_USER_MODE",
		"ADMINS", "ADMIN_USERIDS", "UNSPLASH_API_KEY", "OPENWEATHERMAP_API_KEY",
	}
	for _, k := range keys {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearEnv(t)

	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if c.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want %q", c.LogLevel, "info")
	}
	if c.AppConfigFile != "/data/config.yml" {
		t.Errorf("AppConfigFile = %q, want %q", c.AppConfigFile, "/data/config.yml")
	}
	if c.FaviconFile != "/data/favicon.png" {
		t.Errorf("FaviconFile = %q, want %q", c.FaviconFile, "/data/favicon.png")
	}
	if c.UsersDir != "/data/users" {
		t.Errorf("UsersDir = %q, want %q", c.UsersDir, "/data/users")
	}
	if c.LogosDir != "/data/logos" {
		t.Errorf("LogosDir = %q, want %q", c.LogosDir, "/data/logos")
	}
	if c.WallpaperDir != "/data/wallpaper" {
		t.Errorf("WallpaperDir = %q, want %q", c.WallpaperDir, "/data/wallpaper")
	}
	if c.BackgroundImgMaxUploadMB != 10 {
		t.Errorf("BackgroundImgMaxUploadMB = %d, want 10", c.BackgroundImgMaxUploadMB)
	}
	if c.HTTPHeaderUserID != "Remote-User" {
		t.Errorf("HTTPHeaderUserID = %q, want %q", c.HTTPHeaderUserID, "Remote-User")
	}
	if c.HTTPHeaderUsername != "Remote-Name" {
		t.Errorf("HTTPHeaderUsername = %q, want %q", c.HTTPHeaderUsername, "Remote-Name")
	}
	if c.HTTPHeaderEmail != "Remote-Email" {
		t.Errorf("HTTPHeaderEmail = %q, want %q", c.HTTPHeaderEmail, "Remote-Email")
	}
	if c.HTTPHeaderGroups != "Remote-Groups" {
		t.Errorf("HTTPHeaderGroups = %q, want %q", c.HTTPHeaderGroups, "Remote-Groups")
	}
	if c.HTTPHeaderGroupsSep != "" {
		t.Errorf("HTTPHeaderGroupsSep = %q, want empty", c.HTTPHeaderGroupsSep)
	}
	if c.ServerRequestFailfastTimeout != 333 {
		t.Errorf("ServerRequestFailfastTimeout = %d, want 333", c.ServerRequestFailfastTimeout)
	}
	if c.ServerRequestMaxTimeout != 15000 {
		t.Errorf("ServerRequestMaxTimeout = %d, want 15000", c.ServerRequestMaxTimeout)
	}
	if c.ServerRequestCacheTTL != 10 {
		t.Errorf("ServerRequestCacheTTL = %d, want 10", c.ServerRequestCacheTTL)
	}
	if c.SingleUserMode {
		t.Error("SingleUserMode = true, want false")
	}
	if len(c.Admins) != 0 {
		t.Errorf("Admins = %v, want empty", c.Admins)
	}
	if c.UnsplashAPIKey != "" {
		t.Errorf("UnsplashAPIKey = %q, want empty", c.UnsplashAPIKey)
	}
	if c.OpenweathermapKey != "" {
		t.Errorf("OpenweathermapKey = %q, want empty", c.OpenweathermapKey)
	}
}

func TestLoad_CustomValues(t *testing.T) {
	clearEnv(t)
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("APP_CONFIG_FILE", "/custom/config.yml")
	t.Setenv("USERS_DIR", "/custom/users")
	t.Setenv("LOGOS_DIR", "/custom/logos")
	t.Setenv("WALLPAPER_DIR", "/custom/wallpaper")
	t.Setenv("BACKGROUND_IMG_MAX_UPLOAD_MB", "25")
	t.Setenv("HTTP_HEADER_USERID", "X-User")
	t.Setenv("HTTP_HEADER_GROUPS_SEPARATOR", ";")
	t.Setenv("SERVER_REQUEST_FAILFAST_TIMEOUT", "500")
	t.Setenv("SERVER_REQUEST_MAX_TIMEOUT", "30000")
	t.Setenv("SERVER_REQUEST_CACHE_TTL", "60")
	t.Setenv("SINGLE_USER_MODE", "true")
	t.Setenv("UNSPLASH_API_KEY", "unsplash-key-123")
	t.Setenv("OPENWEATHERMAP_API_KEY", "owm-key-456")

	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if c.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", c.LogLevel, "debug")
	}
	if c.AppConfigFile != "/custom/config.yml" {
		t.Errorf("AppConfigFile = %q, want %q", c.AppConfigFile, "/custom/config.yml")
	}
	if c.UsersDir != "/custom/users" {
		t.Errorf("UsersDir = %q, want %q", c.UsersDir, "/custom/users")
	}
	if c.BackgroundImgMaxUploadMB != 25 {
		t.Errorf("BackgroundImgMaxUploadMB = %d, want 25", c.BackgroundImgMaxUploadMB)
	}
	if c.HTTPHeaderUserID != "X-User" {
		t.Errorf("HTTPHeaderUserID = %q, want %q", c.HTTPHeaderUserID, "X-User")
	}
	if c.HTTPHeaderGroupsSep != ";" {
		t.Errorf("HTTPHeaderGroupsSep = %q, want %q", c.HTTPHeaderGroupsSep, ";")
	}
	if c.ServerRequestFailfastTimeout != 500 {
		t.Errorf("ServerRequestFailfastTimeout = %d, want 500", c.ServerRequestFailfastTimeout)
	}
	if c.ServerRequestMaxTimeout != 30000 {
		t.Errorf("ServerRequestMaxTimeout = %d, want 30000", c.ServerRequestMaxTimeout)
	}
	if c.ServerRequestCacheTTL != 60 {
		t.Errorf("ServerRequestCacheTTL = %d, want 60", c.ServerRequestCacheTTL)
	}
	if !c.SingleUserMode {
		t.Error("SingleUserMode = false, want true")
	}
	if c.UnsplashAPIKey != "unsplash-key-123" {
		t.Errorf("UnsplashAPIKey = %q, want %q", c.UnsplashAPIKey, "unsplash-key-123")
	}
	if c.OpenweathermapKey != "owm-key-456" {
		t.Errorf("OpenweathermapKey = %q, want %q", c.OpenweathermapKey, "owm-key-456")
	}
}

func TestLoad_InvalidLogLevel(t *testing.T) {
	clearEnv(t)
	t.Setenv("LOG_LEVEL", "trace")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for invalid log level, got nil")
	}
}

func TestLoad_ValidLogLevels(t *testing.T) {
	for _, level := range []string{"debug", "info", "warn", "error"} {
		t.Run(level, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("LOG_LEVEL", level)
			_, err := Load()
			if err != nil {
				t.Errorf("unexpected error for level %q: %v", level, err)
			}
		})
	}
}

func TestLoad_InvalidBackgroundUploadMB(t *testing.T) {
	clearEnv(t)
	t.Setenv("BACKGROUND_IMG_MAX_UPLOAD_MB", "not-a-number")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for non-integer BACKGROUND_IMG_MAX_UPLOAD_MB, got nil")
	}
}

func TestLoad_ZeroBackgroundUploadMB(t *testing.T) {
	clearEnv(t)
	t.Setenv("BACKGROUND_IMG_MAX_UPLOAD_MB", "0")

	c, err := Load()
	if err != nil {
		t.Fatalf("expected no error for zero BACKGROUND_IMG_MAX_UPLOAD_MB (uploads disabled), got %v", err)
	}
	if c.BackgroundImgMaxUploadMB != 0 {
		t.Errorf("BackgroundImgMaxUploadMB = %d, want 0", c.BackgroundImgMaxUploadMB)
	}
}

func TestLoad_ZeroFailfastTimeout(t *testing.T) {
	clearEnv(t)
	t.Setenv("SERVER_REQUEST_FAILFAST_TIMEOUT", "0")

	c, err := Load()
	if err != nil {
		t.Fatalf("expected no error for zero SERVER_REQUEST_FAILFAST_TIMEOUT (failfast path skipped), got %v", err)
	}
	if c.ServerRequestFailfastTimeout != 0 {
		t.Errorf("ServerRequestFailfastTimeout = %d, want 0", c.ServerRequestFailfastTimeout)
	}
}

func TestLoad_NegativeBackgroundUploadMB(t *testing.T) {
	clearEnv(t)
	t.Setenv("BACKGROUND_IMG_MAX_UPLOAD_MB", "-5")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for negative BACKGROUND_IMG_MAX_UPLOAD_MB, got nil")
	}
}

func TestLoad_InvalidTimeout(t *testing.T) {
	clearEnv(t)
	t.Setenv("SERVER_REQUEST_MAX_TIMEOUT", "abc")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for non-integer SERVER_REQUEST_MAX_TIMEOUT, got nil")
	}
}

func TestLoad_SingleUserModeTruthy(t *testing.T) {
	truthy := []string{"1", "true", "TRUE", "True", "yes", "YES", "Yes", " true ", "  yes  "}
	for _, v := range truthy {
		t.Run(v, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("SINGLE_USER_MODE", v)
			c, err := Load()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !c.SingleUserMode {
				t.Errorf("SingleUserMode = false for %q, want true", v)
			}
		})
	}
}

func TestLoad_SingleUserModeFalsy(t *testing.T) {
	falsy := []string{"0", "false", "FALSE", "no", "", "off", "random"}
	for _, v := range falsy {
		t.Run(v, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("SINGLE_USER_MODE", v)
			c, err := Load()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if c.SingleUserMode {
				t.Errorf("SingleUserMode = true for %q, want false", v)
			}
		})
	}
}

func TestLoad_AdminsFromEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("ADMINS", "user:alice,group:admins,user:bob")

	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"user:alice", "group:admins", "user:bob"}
	if len(c.Admins) != len(want) {
		t.Fatalf("Admins = %v, want %v", c.Admins, want)
	}
	for i, w := range want {
		if c.Admins[i] != w {
			t.Errorf("Admins[%d] = %q, want %q", i, c.Admins[i], w)
		}
	}
}

func TestLoad_AdminsFromUserIDs(t *testing.T) {
	clearEnv(t)
	t.Setenv("ADMIN_USERIDS", "alice,bob,charlie")

	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"user:alice", "user:bob", "user:charlie"}
	if len(c.Admins) != len(want) {
		t.Fatalf("Admins = %v, want %v", c.Admins, want)
	}
	for i, w := range want {
		if c.Admins[i] != w {
			t.Errorf("Admins[%d] = %q, want %q", i, c.Admins[i], w)
		}
	}
}

func TestLoad_AdminsCombined(t *testing.T) {
	clearEnv(t)
	t.Setenv("ADMINS", "group:admins")
	t.Setenv("ADMIN_USERIDS", "alice")

	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"group:admins", "user:alice"}
	if len(c.Admins) != len(want) {
		t.Fatalf("Admins = %v, want %v", c.Admins, want)
	}
	for i, w := range want {
		if c.Admins[i] != w {
			t.Errorf("Admins[%d] = %q, want %q", i, c.Admins[i], w)
		}
	}
}

func TestLoad_AdminsInvalidEntriesFail(t *testing.T) {
	clearEnv(t)
	t.Setenv("ADMINS", "user:alice,invalid-entry,group:admins")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for invalid admin entry, got nil")
	}
}

func TestLoad_AdminsvariousSeparators(t *testing.T) {
	clearEnv(t)
	t.Setenv("ADMINS", "user:alice;group:admins|user:bob,user:charlie")

	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"user:alice", "group:admins", "user:bob", "user:charlie"}
	if len(c.Admins) != len(want) {
		t.Fatalf("Admins = %v, want %v", c.Admins, want)
	}
}

func TestIsTruthy(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"1", true},
		{"true", true},
		{"TRUE", true},
		{"True", true},
		{"yes", true},
		{"YES", true},
		{" true ", true},
		{"0", false},
		{"false", false},
		{"no", false},
		{"", false},
		{"off", false},
		{"random", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := isTruthy(tt.input); got != tt.want {
				t.Errorf("isTruthy(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
