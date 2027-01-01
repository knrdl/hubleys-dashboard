package ui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/securityheaders"
	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// backgroundSaveEnv builds the settings-save test environment with the given
// upload cap; returns the user-wrapped handler and the env config.
func backgroundSaveEnv(t *testing.T, maxUploadMB uint) (http.Handler, *envconfig.Config) {
	t.Helper()
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	envCfg := &envconfig.Config{
		SingleUserMode:           true,
		UsersDir:                 dir,
		WallpaperDir:             filepath.Join(dir, "wallpaper"),
		BackgroundImgMaxUploadMB: maxUploadMB,
		UnsplashAPIKey:           "test-key",
	}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))
	return handler, envCfg
}

func TestSettingsSaveBackgroundFieldErrors(t *testing.T) {
	handler, _ := backgroundSaveEnv(t, 1)
	base := map[string]string{"blur": "false", "particles": ""}

	cases := []struct {
		name   string
		fields map[string]string
	}{
		{"invalid mode", map[string]string{"background": "hologram", "blur": "false", "particles": ""}},
		{"static bad source", func() map[string]string {
			m := map[string]string{"background": "static", "static-source": "usb", "blur": "false", "particles": ""}
			return m
		}()},
		{"random bad provider", map[string]string{"background": "random", "random-provider": "bing", "duration": "60", "blur": "false", "particles": ""}},
		{"random bad duration", map[string]string{"background": "random", "random-provider": "unsplash", "duration": "soon", "blur": "false", "particles": ""}},
		{"invalid blur", map[string]string{"background": "triangles", "blur": "frosted", "particles": ""}},
		{"invalid particles", map[string]string{"background": "triangles", "blur": "false", "particles": "unicorns"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postSettingsForm(t, handler, tc.fields, "", "", nil)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400, body: %s", rec.Code, rec.Body.String())
			}
		})
	}
	_ = base
}

func TestSettingsSaveBackgroundNonMultipart(t *testing.T) {
	handler, _ := backgroundSaveEnv(t, 1)
	// urlencoded body: ParseMultipartForm fails -> 400
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/settings/background", strings.NewReader("background=triangles"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400, body: %s", rec.Code, rec.Body.String())
	}
	// Generic client message only: the ParseMultipartForm detail must not
	// reach the response.
	body := rec.Body.String()
	if !strings.Contains(body, "invalid multipart form") {
		t.Errorf("body should carry the generic message, got %s", body)
	}
	for _, detail := range []string{"Content-Type", "boundary", "multipart/form-data"} {
		if strings.Contains(body, detail) {
			t.Errorf("body leaks the form error detail %q: %s", detail, body)
		}
	}
}

func TestSettingsSaveBackgroundUploadErrors(t *testing.T) {
	fields := map[string]string{"background": "triangles", "blur": "false", "particles": ""}

	t.Run("uploads disabled", func(t *testing.T) {
		handler, _ := backgroundSaveEnv(t, 0) // maxMB = 0
		rec := postSettingsForm(t, handler, fields, "bgImg", "bg.png", pngTestData)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400 (uploads disabled), body: %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("empty file", func(t *testing.T) {
		handler, _ := backgroundSaveEnv(t, 1)
		rec := postSettingsForm(t, handler, fields, "bgImg", "bg.png", nil)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400 (empty), body: %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("too large", func(t *testing.T) {
		handler, _ := backgroundSaveEnv(t, 1) // 1 MiB cap
		big := make([]byte, 2<<20)
		rec := postSettingsForm(t, handler, fields, "bgImg", "bg.png", big)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("status = %d, want 413, body: %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("not an image", func(t *testing.T) {
		handler, _ := backgroundSaveEnv(t, 1)
		rec := postSettingsForm(t, handler, fields, "bgImg", "bg.png", []byte("definitely not an image"))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400 (sniff fails), body: %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("extension does not match content", func(t *testing.T) {
		handler, _ := backgroundSaveEnv(t, 1)
		// PNG magic bytes but .jpg name: mime image/png has no .jpg ext
		rec := postSettingsForm(t, handler, fields, "bgImg", "bg.jpg", pngTestData)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400 (ext/mime mismatch), body: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestBackgroundImageHandlerNotFound(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	envCfg := &envconfig.Config{SingleUserMode: true, UsersDir: dir}
	if err := os.MkdirAll(filepath.Join(dir, "backgrounds"), 0755); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /background/{slug}", BackgroundImageHandler(userCfgSrv, envCfg))
	handler := securityheaders.Middleware(user.Middleware(envCfg, mux))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background/missing.png", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
	// a directory in place of the file is not served either
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background/backgrounds", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("directory slug: status = %d, want 404", rec.Code)
	}
}

func TestWallpaperHandlerDirUnsetAndMissing(t *testing.T) {
	// no wallpaper dir configured -> 404
	h := WallpaperHandler(&envconfig.Config{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background/wallpaper/x.png", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unset dir: status = %d, want 404", rec.Code)
	}

	// configured but file missing -> 404
	dir := t.TempDir()
	h = WallpaperHandler(&envconfig.Config{WallpaperDir: dir})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background/wallpaper/missing.png", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing file: status = %d, want 404", rec.Code)
	}
	// path escaping the dir -> 400 (set the wildcard directly, like
	// TestWallpaperHandler does, so the mux does not clean the path first)
	req := httptest.NewRequest(http.MethodGet, "/background/wallpaper/x", nil)
	req.SetPathValue("wallpaper", "../../etc/passwd")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("escape: status = %d, want 400, body: %s", rec.Code, rec.Body.String())
	}
}
