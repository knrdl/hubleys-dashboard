package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"hubleys/internal/calendar"
	"hubleys/internal/envconfig"
	"hubleys/internal/health"
	"hubleys/internal/httpclient/httpcache"
	"hubleys/internal/i18n"
	"hubleys/internal/logos"
	"hubleys/internal/search"
	"hubleys/internal/securityheaders"
	"hubleys/internal/sysconfig"
	"hubleys/internal/ui"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// Build-time values, set via -ldflags:
//
//	go build -ldflags "-X main.Version=1.0.0 -X main.BuildDate=2026-01-01"
var (
	Version   = "dev"
	BuildDate = "unknown"
)

func main() {
	envCfg, err := envconfig.Load()
	if err != nil {
		slog.Error("config error", "err", err)
		os.Exit(1)
	}

	slog.SetLogLoggerLevel(parseLevel(envCfg.LogLevel))

	if err := ensureDirs(envCfg); err != nil {
		slog.Error("startup error", "err", err)
		os.Exit(1)
	}

	sysCfg, err := sysconfig.Load(envCfg.AppConfigFile)
	if err != nil {
		slog.Error("sysconfig error", "err", err)
		os.Exit(1)
	}
	sysSrv := sysconfig.NewServer(sysCfg)
	slog.Debug("loaded sysconfig",
		"sections", len(sysCfg.Sections),
		"search_engines", len(sysCfg.SearchEngines),
		"messages", len(sysCfg.Messages),
	)

	userCfgSrv, err := userconfig.NewServer(envCfg.UsersDir)
	if err != nil {
		slog.Error("userconfig error", "err", err)
		os.Exit(1)
	}
	slog.Debug("userconfig server ready", "users_dir", envCfg.UsersDir)

	translator := i18n.Load()
	slog.Debug("translations loaded", "locales", translator.Locales())

	// Weather API client (creates its own internal cache)
	weatherClient := weather.NewClient(
		envCfg.OpenweathermapKey,
		time.Duration(envCfg.ServerRequestCacheTTL)*time.Minute,
		1000, // max cache entries
		time.Duration(envCfg.ServerRequestFailfastTimeout)*time.Millisecond,
		time.Duration(envCfg.ServerRequestMaxTimeout)*time.Millisecond,
	)

	// Calendar feed client (own cache), same timeout knobs as weather
	calendarClient := calendar.NewClient(
		time.Duration(envCfg.ServerRequestCacheTTL)*time.Minute,
		1000, // max cache entries
		time.Duration(envCfg.ServerRequestFailfastTimeout)*time.Millisecond,
		time.Duration(envCfg.ServerRequestMaxTimeout)*time.Millisecond,
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthcheck", health.Handler(envCfg.LogosDir, envCfg.UsersDir))
	mux.HandleFunc("GET /favicon", ui.FaviconHandler(envCfg, BuildDate))
	mux.HandleFunc("GET /{$}", ui.DashboardHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, translator))
	mux.Handle("GET /static/", ui.StaticHandler(BuildDate))
	mux.HandleFunc("GET /background", ui.BackgroundRandomHandler(userCfgSrv, envCfg))
	mux.HandleFunc("GET /logo/{slug}", logos.Handler(envCfg.LogosDir, envCfg.FallbackLogosDir))
	mux.HandleFunc("GET /background/{slug}", ui.BackgroundImageHandler(userCfgSrv, envCfg))
	mux.HandleFunc("GET /background/wallpaper/{wallpaper...}", ui.WallpaperHandler(envCfg))
	mux.HandleFunc("GET /weather/widget.html", ui.WeatherWidgetHandler(weatherClient, userCfgSrv, translator))
	mux.HandleFunc("GET /weather", ui.WeatherPageHandler(userCfgSrv, weatherClient, translator))
	mux.HandleFunc("GET /calendar/widget.html", ui.CalendarWidgetHandler(userCfgSrv, sysSrv, calendarClient, translator))
	mux.HandleFunc("GET /calendar", ui.CalendarPageHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, translator))
	mux.HandleFunc("GET /clock", ui.ClockHandler(userCfgSrv, weatherClient, translator, "clock"))
	mux.HandleFunc("GET /stopwatch", ui.ClockHandler(userCfgSrv, weatherClient, translator, "stopwatch"))
	mux.HandleFunc("GET /timer", ui.ClockHandler(userCfgSrv, weatherClient, translator, "timer"))
	mux.HandleFunc("GET /settings", ui.SettingsRedirectHandler(userCfgSrv, translator))
	mux.HandleFunc("GET /settings/{page}", ui.SettingsHandler(userCfgSrv, weatherClient, translator, Version, BuildDate, envCfg))
	searchCache := httpcache.New(time.Duration(envCfg.ServerRequestCacheTTL)*time.Minute, 1000)
	mux.HandleFunc("POST /settings/{page}", ui.SettingsSaveHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, searchCache, translator, envCfg))
	mux.HandleFunc("GET /search/autocomplete", search.Handler(sysSrv, searchCache, nil))
	mux.HandleFunc("/", ui.NotFoundHandler(userCfgSrv, weatherClient, translator))

	handler := securityheaders.Middleware(user.Middleware(envCfg, user.LanguageMiddleware(userCfgSrv, mux)))

	addr := ":3000"
	slog.Info("listening", "addr", addr, "version", Version, "build_date", BuildDate)
	if err := http.ListenAndServe(addr, handler); err != nil {
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
}

// ensureDirs creates the runtime data directories when they do not exist
// yet (old app: onServerStartup → ensureDirExists in hooks.server.ts):
// uploaded user backgrounds, per-user configs and the logos directory.
// The healthcheck requires the logos directory, so without this a fresh
// install fails the Docker healthcheck and restart-loops.
func ensureDirs(envCfg *envconfig.Config) error {
	dirs := []string{
		ui.BackgroundsDir(envCfg.UsersDir),
		userconfig.ConfigDir(envCfg.UsersDir),
		envCfg.LogosDir,
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("creating directory %s: %w", dir, err)
		}
	}
	return nil
}

func parseLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
