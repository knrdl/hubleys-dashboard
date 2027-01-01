package ui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hubleys/internal/calendar"
	"hubleys/internal/envconfig"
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
	mux.HandleFunc("POST /settings/{page}", SettingsSaveHandler(userCfgSrv, sysSrv, weatherClient, calendar.NewClient(time.Minute, 100, time.Second, time.Second), i18n.Load(), envCfg))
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
	// Generic client message only: the ParseForm detail (invalid URL
	// escape "%zz") must not reach the response.
	body := rec.Body.String()
	if !strings.Contains(body, "invalid form") {
		t.Errorf("body should carry the generic message, got %s", body)
	}
	for _, detail := range []string{"%zz", "escape"} {
		if strings.Contains(body, detail) {
			t.Errorf("body leaks the form error detail %q: %s", detail, body)
		}
	}
}

// TestSettingsAdminReloadErrorNoLeak guards the generic-client-error rule
// on the admin reload: a load failure whose error chain embeds a configured
// calendar URL (basic-auth credentials included — sysconfig/parse.go wraps
// calendar validation errors with cal.URL) must never reach the client
// response. The detail goes to the debug log only (URLs may only appear in
// debug logs, user decision).
func TestSettingsAdminReloadErrorNoLeak(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})

	cfgPath := filepath.Join(dir, "config.yml")
	cfg := "calendars:\n  - url: https://user:secretpw@cal.example.com/dav\n    allow:\n      - bogusrule\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}

	// Self-check: the load error must actually embed the credential URL,
	// otherwise this test would pass vacuously.
	if _, err := sysconfig.Load(cfgPath); err == nil || !strings.Contains(err.Error(), "secretpw") {
		t.Fatalf("test setup: load error should embed the credential URL, got %v", err)
	}

	envCfg := &envconfig.Config{SingleUserMode: true, AppConfigFile: cfgPath}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/settings/admin", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "reloading sysconfig failed") {
		t.Errorf("body should carry the generic message, got %s", body)
	}
	for _, secret := range []string{"secretpw", "cal.example.com", "bogusrule", "user:secretpw@"} {
		if strings.Contains(body, secret) {
			t.Errorf("body leaks %q: %s", secret, body)
		}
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
