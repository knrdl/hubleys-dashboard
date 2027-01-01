package ui

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
)

// TestPageShellStaticBackground guards the static image layer: the shell
// renders the image div with a RelBase-prefixed data-bg-url plus
// bg-static.js; without a configured image it renders neither. External
// web URLs must NOT be RelBase-prefixed.
func TestPageShellStaticBackground(t *testing.T) {
	// Upload source, flat page (RelBase ""): local URL loses its leading
	// slash and stays relative.
	data := searchbarTestData(nil)
	data.Settings.Backgrounds = []userconfig.BackgroundConfig{{
		Background:  "static",
		StaticImage: userconfig.StaticImageConfig{Source: "upload", UploadURL: "abc123.png"},
	}}
	html := renderDashboard(t, data)
	for _, want := range []string{
		`class="bg-effect bg-image" data-bg-url="background/abc123.png"`,
		`src="static/js/bg-static.min.js"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("static upload mode: %q missing from dashboard shell", want)
		}
	}
	if strings.Contains(html, "bg-random.min.js") || strings.Contains(html, "bg-triangles.min.js") {
		t.Error("static mode must not render the other modes' scripts")
	}

	sdata := settingsTestData()
	sdata.Settings.Backgrounds = []userconfig.BackgroundConfig{{
		Background:  "static",
		StaticImage: userconfig.StaticImageConfig{Source: "upload", UploadURL: "abc123.png"},
	}}
	html = renderSettings(t, sdata)
	for _, want := range []string{
		`data-bg-url="../background/abc123.png"`,
		`src="../static/js/bg-static.min.js"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("nested static upload mode: %q missing (RelBase prefix)", want)
		}
	}

	sdata.Settings.Backgrounds = []userconfig.BackgroundConfig{{
		Background:  "static",
		StaticImage: userconfig.StaticImageConfig{Source: "web", WebURL: "https://example.com/bg.jpg"},
	}}
	html = renderSettings(t, sdata)
	if !strings.Contains(html, `data-bg-url="https://example.com/bg.jpg"`) {
		t.Error("web source: external URL must not be RelBase-prefixed")
	}

	data = searchbarTestData(nil)
	data.Settings.Backgrounds = []userconfig.BackgroundConfig{{Background: "static"}}
	html = renderDashboard(t, data)
	if strings.Contains(html, "bg-image") || strings.Contains(html, "bg-static.min.js") {
		t.Error("static mode without image must render neither div nor script")
	}
}

// TestPageShellRandomBackground guards the random image layer: the shell
// renders an empty image div (the CSSOM target) plus bg-random.js — the
// URL itself comes from localStorage / GET /background client-side, so
// no data-bg-url may appear.
func TestPageShellRandomBackground(t *testing.T) {
	data := searchbarTestData(nil)
	data.Settings.Backgrounds = []userconfig.BackgroundConfig{{Background: "random"}}
	html := renderDashboard(t, data)
	if !strings.Contains(html, `class="bg-effect bg-image" aria-hidden="true"`) {
		t.Error("random mode: empty .bg-image div missing (CSSOM target)")
	}
	if !strings.Contains(html, `src="static/js/bg-random.min.js"`) {
		t.Error("random mode: bg-random.min.js script missing")
	}
	if strings.Contains(html, "data-bg-url") {
		t.Error("random mode must not render data-bg-url (URL is client-side)")
	}
	if strings.Contains(html, "bg-static.min.js") || strings.Contains(html, "bg-triangles.min.js") {
		t.Error("random mode must not render the other modes' scripts")
	}

	sdata := settingsTestData()
	sdata.Settings.Backgrounds = []userconfig.BackgroundConfig{{Background: "random"}}
	html = renderSettings(t, sdata)
	if !strings.Contains(html, `src="../static/js/bg-random.min.js"`) {
		t.Error("nested random mode: bg-random.min.js must carry the RelBase prefix")
	}
}

// TestBgURL units the RelBase prefixing helper: root-absolute local URLs
// get the page-depth prefix, external and already-relative URLs pass
// through.
func TestBgURL(t *testing.T) {
	shell := newShellData()
	shell.RelBase = "../"
	for _, tc := range []struct{ in, want string }{
		{"/background/x.png", "../background/x.png"},
		{"/background/wallpaper/sub/y.jpg", "../background/wallpaper/sub/y.jpg"},
		{"https://example.com/bg.jpg", "https://example.com/bg.jpg"},
		{"background/x.png", "background/x.png"},
		{"", ""},
	} {
		if got := shell.BgURL(tc.in); got != tc.want {
			t.Errorf("BgURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	shell.RelBase = ""
	if got := shell.BgURL("/background/x.png"); got != "background/x.png" {
		t.Errorf("flat BgURL = %q, want background/x.png", got)
	}
}

// TestSettingsBackgroundShuffleDownload guards the settings page's
// Shuffle/Download row: rendered only in random mode, both controls
// hidden initially (bg-random.js reveals them once wired — progressive
// enhancement).
func TestSettingsBackgroundShuffleDownload(t *testing.T) {
	sdata := settingsTestData()
	sdata.ActiveTab = "background"
	sdata.BgMode = "random"
	html := renderSettingsPage(t, "settings-background", sdata)
	for _, want := range []string{`id="bg-shuffle"`, `id="bg-download"`} {
		if !strings.Contains(html, want) {
			t.Errorf("random mode: %q missing from settings background page", want)
		}
	}
	if !strings.Contains(html, `id="bg-shuffle" class="settings-bg-iconbutton" hidden`) {
		t.Error("shuffle button must render hidden (revealed by bg-random.js)")
	}

	sdata.BgMode = "static"
	html = renderSettingsPage(t, "settings-background", sdata)
	if strings.Contains(html, "bg-shuffle") || strings.Contains(html, "bg-download") {
		t.Error("non-random mode must not render the Shuffle/Download row")
	}
}

// --- GET /background endpoint ---

func newRandomTestHandler(envCfg *envconfig.Config, userCfgSrv *userconfig.Server) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /background", BackgroundRandomHandler(userCfgSrv, envCfg))
	return user.Middleware(envCfg, mux)
}

func setRandomConfig(t *testing.T, userCfgSrv *userconfig.Server, bg userconfig.BackgroundConfig) {
	t.Helper()
	next := *userCfgSrv.Get("defaultuser")
	next.Backgrounds = []userconfig.BackgroundConfig{bg}
	if err := userCfgSrv.Set("defaultuser", &next); err != nil {
		t.Fatalf("setting config: %v", err)
	}
}

func newRandomTestEnv(t *testing.T) (*envconfig.Config, *userconfig.Server) {
	t.Helper()
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	envCfg := &envconfig.Config{
		SingleUserMode:          true,
		UsersDir:                dir,
		WallpaperDir:            filepath.Join(dir, "wallpaper"),
		ServerRequestMaxTimeout: 5000,
		UnsplashAPIKey:          "test-key",
	}
	return envCfg, userCfgSrv
}

// TestBackgroundRandomHandlerLocal guards the local provider end to end:
// JSON body with a /background/wallpaper/ URL (subdirectories included,
// non-images ignored), expiresAt from the duration, -1 sentinel for
// duration 0, and Cache-Control: no-store on the response.
func TestBackgroundRandomHandlerLocal(t *testing.T) {
	envCfg, userCfgSrv := newRandomTestEnv(t)
	if err := os.MkdirAll(filepath.Join(envCfg.WallpaperDir, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.jpg", "sub/b.png", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(envCfg.WallpaperDir, f), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	setRandomConfig(t, userCfgSrv, userconfig.BackgroundConfig{
		Background:  "random",
		RandomImage: userconfig.RandomImageConfig{Provider: "local", Duration: 600},
	})
	handler := newRandomTestHandler(envCfg, userCfgSrv)

	before := time.Now().Unix()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	if rec.Header().Get("ETag") != "" {
		t.Error("endpoint must not set validators (no 304 path)")
	}
	var body randomImageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.URL != "/background/wallpaper/a.jpg" && body.URL != "/background/wallpaper/sub/b.png" {
		t.Errorf("url = %q, want one of the wallpaper files (notes.txt ignored)", body.URL)
	}
	if body.ExpiresAt < before+595 || body.ExpiresAt > time.Now().Unix()+605 {
		t.Errorf("expiresAt = %d, want ~now+600", body.ExpiresAt)
	}

	setRandomConfig(t, userCfgSrv, userconfig.BackgroundConfig{
		Background:  "random",
		RandomImage: userconfig.RandomImageConfig{Provider: "local", Duration: 0},
	})
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.ExpiresAt != -1 {
		t.Errorf("duration 0: expiresAt = %d, want -1 sentinel", body.ExpiresAt)
	}
}

// TestBackgroundRandomHandlerErrors guards the failure paths: wrong mode,
// unknown provider, empty wallpaper dir — each a generic error carrying
// no-store, never upstream details.
func TestBackgroundRandomHandlerErrors(t *testing.T) {
	envCfg, userCfgSrv := newRandomTestEnv(t)
	handler := newRandomTestHandler(envCfg, userCfgSrv)

	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background", nil))
		return rec
	}

	setRandomConfig(t, userCfgSrv, userconfig.BackgroundConfig{Background: "static"})
	if rec := get(); rec.Code != http.StatusBadRequest {
		t.Errorf("static mode: status = %d, want 400", rec.Code)
	} else if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("static mode: Cache-Control = %q, want no-store", cc)
	}

	// Unknown provider (legacy "reddit" configs land here).
	setRandomConfig(t, userCfgSrv, userconfig.BackgroundConfig{
		Background:  "random",
		RandomImage: userconfig.RandomImageConfig{Provider: "reddit"},
	})
	if rec := get(); rec.Code != http.StatusBadGateway {
		t.Errorf("unknown provider: status = %d, want 502", rec.Code)
	} else if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("unknown provider: Cache-Control = %q, want no-store", cc)
	}

	// Local provider with no wallpaper files.
	setRandomConfig(t, userCfgSrv, userconfig.BackgroundConfig{
		Background:  "random",
		RandomImage: userconfig.RandomImageConfig{Provider: "local"},
	})
	if rec := get(); rec.Code != http.StatusBadGateway {
		t.Errorf("empty wallpaper dir: status = %d, want 502", rec.Code)
	} else if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("empty wallpaper dir: Cache-Control = %q, want no-store", cc)
	}
}

// TestBackgroundRandomHandlerUnsplash guards the unsplash provider
// against a stub API: the request carries client_id + orientation +
// query, the response URL is passed through, and upstream failures never
// leak the API key or upstream body into the client response (no-leak
// security rule — the request URL embeds client_id).
func TestBackgroundRandomHandlerUnsplash(t *testing.T) {
	envCfg, userCfgSrv := newRandomTestEnv(t)
	envCfg.UnsplashAPIKey = "SECRET-API-KEY"
	setRandomConfig(t, userCfgSrv, userconfig.BackgroundConfig{
		Background:  "random",
		RandomImage: userconfig.RandomImageConfig{Provider: "unsplash", UnsplashQuery: "beach", Duration: 60},
	})

	var gotQuery url.Values
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"urls":{"full":"https://images.unsplash.com/photo-1"}}`))
	}))
	defer stub.Close()
	oldBase := unsplashAPIBaseURL
	unsplashAPIBaseURL = stub.URL
	defer func() { unsplashAPIBaseURL = oldBase }()

	handler := newRandomTestHandler(envCfg, userCfgSrv)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	var body randomImageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.URL != "https://images.unsplash.com/photo-1" {
		t.Errorf("url = %q, want the unsplash full URL", body.URL)
	}
	if gotQuery.Get("client_id") != "SECRET-API-KEY" {
		t.Errorf("client_id = %q, want the configured key", gotQuery.Get("client_id"))
	}
	if gotQuery.Get("orientation") != "landscape" || gotQuery.Get("query") != "beach" {
		t.Errorf("query params = %v, want orientation=landscape&query=beach", gotQuery)
	}

	failStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("upstream-secret-body"))
	}))
	defer failStub.Close()
	unsplashAPIBaseURL = failStub.URL
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("upstream failure: status = %d, want 502", rec.Code)
	}
	for _, leak := range []string{"SECRET-API-KEY", "client_id", "upstream-secret-body"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("body leaks %q: %s", leak, rec.Body.String())
		}
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("upstream failure: Cache-Control = %q, want no-store", cc)
	}

	// Security: only absolute https URLs from upstream are accepted —
	// anything else fails with the generic error and leaks nothing (the
	// client applies the URL as a CSS background-image).
	for _, bad := range []string{
		"http://images.unsplash.com/photo-1", // plain http
		"/relative/photo.jpg",                // relative
		"//host/path.jpg",                    // scheme-relative
		"javascript:alert(1)",                // non-https scheme
		"https:///no-host.jpg",               // no host
	} {
		badStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"urls":{"full":` + strconv.Quote(bad) + `}}`))
		}))
		unsplashAPIBaseURL = badStub.URL
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/background", nil))
		badStub.Close()
		if rec.Code != http.StatusBadGateway {
			t.Errorf("invalid upstream URL %q: status = %d, want 502", bad, rec.Code)
		}
		if strings.Contains(rec.Body.String(), bad) {
			t.Errorf("invalid upstream URL %q leaked into the client response: %s", bad, rec.Body.String())
		}
	}
}

// TestQueryUnsplashDebugLogsRequest guards the old-app parity rule
// (src/lib/server/fetch.ts: console.debug('fetch', input)): the unsplash
// request is listed in the debug log (the fetch goes through the uncached
// httpclient.Fetch, which logs every outbound request).
func TestQueryUnsplashDebugLogsRequest(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"urls":{"full":"https://images.unsplash.com/photo-1"}}`))
	}))
	defer stub.Close()
	oldBase := unsplashAPIBaseURL
	unsplashAPIBaseURL = stub.URL
	defer func() { unsplashAPIBaseURL = oldBase }()

	var buf strings.Builder
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(prev)

	envCfg := &envconfig.Config{UnsplashAPIKey: "SECRET"}
	if _, err := queryUnsplashImageURL(context.Background(), envCfg, "beach", 5*time.Second); err != nil {
		t.Fatalf("queryUnsplashImageURL: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "msg=fetch") || !strings.Contains(out, stub.URL+"/photos/random") {
		t.Errorf("debug log missing the fetch record, got: %s", out)
	}
}
