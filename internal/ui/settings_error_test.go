package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hubleys/internal/calendar"
	"hubleys/internal/envconfig"
	"hubleys/internal/httpclient/httpcache"
	"hubleys/internal/i18n"
	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

func settingsErrEnv(t *testing.T) (http.Handler, *userconfig.Server) {
	t.Helper()
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{SingleUserMode: true, UsersDir: dir}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /settings/{page}", SettingsHandler(userCfgSrv, weatherClient, i18n.Load(), "test", "test-date", envCfg))
	mux.HandleFunc("POST /settings/{page}", SettingsSaveHandler(userCfgSrv, sysSrv, weatherClient, calendar.NewClient(time.Minute, 100, time.Second, time.Second), httpcache.New(time.Minute, 100), i18n.Load(), envCfg))
	return user.Middleware(envCfg, mux), userCfgSrv
}

func TestSettingsSaveUnknownPage(t *testing.T) {
	handler, _ := settingsErrEnv(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/settings/nonexistent", strings.NewReader("x=y"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 (no save handler for unknown page)", rec.Code)
	}
}

func TestSettingsSaveInvalidForm(t *testing.T) {
	handler, _ := settingsErrEnv(t)
	// invalid percent-escaping in the urlencoded body makes ParseForm fail
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/settings/system", strings.NewReader("=%zz"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (invalid form), body: %s", rec.Code, rec.Body.String())
	}
}

// TestSettingsPageRenderNormalizesGarbageConfig pins the fallback
// normalization: unexpected stored values fall back to defaults so a radio
// is always checked, and the page still renders.
func TestSettingsPageRenderNormalizesGarbageConfig(t *testing.T) {
	handler, userCfgSrv := settingsErrEnv(t)

	cfg := userCfgSrv.Get("defaultuser")
	cfg.Weather.Mode = "kelvin-mode"
	cfg.Weather.Units = "fahrenheit"
	cfg.Backgrounds[0].Background = "hologram"
	cfg.Backgrounds[0].StaticImage.Source = "telekinesis"
	if err := userCfgSrv.Set("defaultuser", cfg); err != nil {
		t.Fatalf("setting config: %v", err)
	}

	for _, page := range []string{"background", "weather"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/"+page, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200, body: %s", page, rec.Code, rec.Body.String())
		}
	}
	// (the normalization branches in SettingsHandler run on every render of
	// these pages; the radios themselves only show when weather is
	// configured, so 200 is the observable contract here)
}
