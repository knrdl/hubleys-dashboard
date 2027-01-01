package ui

import (
	"bytes"
	"mime/multipart"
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

func TestBackgroundsDir(t *testing.T) {
	if got, want := BackgroundsDir("/data/users"), "/data/users/backgrounds"; got != want {
		t.Errorf("BackgroundsDir = %q, want %q", got, want)
	}
	// backgroundImgPath must stay inside BackgroundsDir.
	if dir := filepath.Dir(backgroundImgPath("/data/users", "abc.png")); dir != BackgroundsDir("/data/users") {
		t.Errorf("backgroundImgPath dir = %q, want %q", dir, BackgroundsDir("/data/users"))
	}
}

// --- Background settings page (old app: settings/background/+page.svelte) ---

// pngTestData is a minimal PNG-magic payload for upload tests (the mime
// sniff only reads magic bytes).
var pngTestData = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 1, 2, 3, 4, 5, 6, 7, 8}

// multipartBody builds a multipart/form-data body with the given fields
// and an optional file part.
func multipartBody(t *testing.T, fields map[string]string, fileField, fileName string, fileData []byte) (string, []byte) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if fileField != "" {
		part, err := w.CreateFormFile(fileField, fileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(fileData); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return w.FormDataContentType(), buf.Bytes()
}

// postSettingsForm POSTs a multipart form to /settings/background through
// the given handler (user middleware already applied).
func postSettingsForm(t *testing.T, handler http.Handler, fields map[string]string, fileField, fileName string, fileData []byte) *httptest.ResponseRecorder {
	t.Helper()
	ct, body := multipartBody(t, fields, fileField, fileName, fileData)
	req := httptest.NewRequest(http.MethodPost, "/settings/background", bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestSettingsBackgroundPageRender(t *testing.T) {
	data := settingsTestData()
	data.ActiveTab = "background"
	data.BgMode = "static"
	data.BgStaticSource = "upload"
	data.BgHasUpload = true
	data.BgUploadURL = "abc123.png"
	data.BgRandomProvider = "unsplash"
	data.BgHasUnsplash = true
	data.BgDuration = 3600
	data.BgBlur = "dark"
	data.BgDots = true
	data.BgParticles = "snow"
	data.BgParticleList = bgParticleList
	html := renderSettingsPage(t, "settings-background", data)

	checks := []struct {
		name string
		want string
	}{
		{"form posts multipart to same subpath", `method="POST" action="./background" class="settings-form settings-bg-form" enctype="multipart/form-data"`},
		{"mode static checked", `value="static" id="bg-mode-static" class="settings-hidden" checked`},
		{"mode triangles unchecked", `value="triangles" id="bg-mode-triangles" class="settings-hidden">`},
		{"mode box (old app layout)", `class="settings-bg-modebox"`},
		{"mode fieldset", `class="settings-bg-modefields"`},
		{"mode label", `class="settings-bg-modelabel"`},
		{"mode column", `class="settings-bg-modecol"`},
		{"sub panel", `class="settings-bg-subpanel settings-bg-sub-static"`},
		{"detail panel (old app p-3)", `class="settings-bg-panel"`},
		{"upload row", `class="settings-bg-uploadrow"`},
		{"inline row", `class="settings-bg-inlinerow settings-bg-webrow"`},
		{"section header", `class="settings-bg-header"`},
		{"effects row", `class="settings-bg-effectsrow"`},
		{"effects group", `class="settings-bg-effectsgroup"`},
		{"show current icon-button", `class="settings-bg-iconbutton"`},
		{"source upload checked", `value="upload" id="bg-source-upload" checked`},
		{"show current link", `href="../background/abc123.png"`},
		{"file input", `type="file" name="bgImg"`},
		{"web url input", `name="web-url"`},
		{"provider unsplash checked", `value="unsplash" id="bg-provider-unsplash" checked`},
		{"duration select", `name="duration"`},
		{"duration 1h selected", `value="3600" selected`},
		{"blur dark checked", `name="blur" value="dark" checked`},
		{"dots checked", `name="dots" checked`},
		{"particles snow checked", `name="particles" value="snow" class="settings-hidden" checked`},
		{"particle none label translated", `>none</span>`},
		{"particle thumbnail img", `src="../static/img/particles/snow.png"`},
		{"particle hexagon mask", `class="settings-bg-particle-mask"`},
		{"particle none mask variant", `class="settings-bg-particle-mask settings-bg-particle-mask-none"`},
		{"effect previews", `class="settings-bg-preview settings-bg-preview-dark"`},
		{"dot preview", `class="settings-bg-preview settings-bg-preview-dots"`},
	}
	for _, c := range checks {
		if !strings.Contains(html, c.want) {
			t.Errorf("missing %s: %s", c.name, c.want)
		}
	}

	// 10 particle radios: none + the nine names.
	if n := strings.Count(html, `name="particles"`); n != 10 {
		t.Errorf("particle radio count = %d, want 10", n)
	}
	// 9 thumbnail images: one per named particle, none for "none".
	if n := strings.Count(html, `<img src="../static/img/particles/`); n != 9 {
		t.Errorf("particle thumbnail img count = %d, want 9", n)
	}
	// Local provider hidden without wallpapers.
	if strings.Contains(html, `value="local"`) {
		t.Error("local provider radio rendered without local wallpapers")
	}
	// No reddit provider radio or subreddits row (integration skipped).
	if strings.Contains(html, "bg-provider-reddit") || strings.Contains(html, "subreddits") {
		t.Error("reddit integration still rendered (provider radio or subreddits row)")
	}
	if strings.Contains(html, `style="`) {
		t.Error("rendered HTML contains an inline style attribute — blocked by CSP")
	}
	if n := strings.Count(html, "<script>"); n != 0 {
		t.Errorf("found %d inline script blocks — script-src 'self' blocks them", n)
	}
}

// TestParticleThumbnailsEmbedded guards the template↔asset correspondence:
// every named particle in bgParticleList must have its old-app thumbnail
// PNG in the embedded static FS — the template references
// static/img/particles/<name>.png for each (old app:
// src/lib/backgrounds/particles/thumbnails/*.png).
func TestParticleThumbnailsEmbedded(t *testing.T) {
	pngMagic := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	for _, name := range bgParticleList[1:] {
		path := "static/img/particles/" + name + ".png"
		data, err := embeddedFS.ReadFile(path)
		if err != nil {
			t.Errorf("particle %q: thumbnail missing from embedded static: %v", name, err)
			continue
		}
		if len(data) < 8 || !bytes.Equal(data[:8], pngMagic) {
			t.Errorf("particle %q: %s is not a PNG (%d bytes)", name, path, len(data))
		}
	}
}

func TestSettingsBackgroundPageRenderLocalWallpapers(t *testing.T) {
	data := settingsTestData()
	data.ActiveTab = "background"
	data.BgMode = "random"
	data.BgRandomProvider = "local"
	data.BgHasLocalWallpapers = true
	// No UNSPLASH_API_KEY → unsplash provider radio must not render.
	data.BgHasUnsplash = false
	data.BgBlur = "false"
	data.BgParticleList = bgParticleList
	html := renderSettingsPage(t, "settings-background", data)

	for _, want := range []string{
		`value="random" id="bg-mode-random" class="settings-hidden" checked`,
		`value="local" id="bg-provider-local" checked`,
		`name="blur" value="false" checked`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, `id="bg-provider-unsplash"`) {
		t.Error("unsplash provider radio rendered without UNSPLASH_API_KEY")
	}
	// No upload → no show-current link.
	if strings.Contains(html, "settings.bg.show-current") || strings.Contains(html, "Show current image") {
		t.Error("show-current link rendered without an uploaded image")
	}
}

// TestSettingsBackgroundPageRenderRandomDisabled guards the user-requested
// disabled state: with no UNSPLASH_API_KEY and no local wallpapers the
// random mode column stays visible but is not selectable (disabled radio,
// dimmed label) and renders no provider radios.
func TestSettingsBackgroundPageRenderRandomDisabled(t *testing.T) {
	data := settingsTestData()
	data.ActiveTab = "background"
	data.BgMode = "triangles" // server falls back to triangles when random is unavailable
	data.BgHasUnsplash = false
	data.BgHasLocalWallpapers = false
	data.BgBlur = "false"
	data.BgParticleList = bgParticleList
	html := renderSettingsPage(t, "settings-background", data)

	for _, want := range []string{
		`id="bg-mode-random" class="settings-hidden" disabled`,
		`class="settings-bg-modelabel settings-bg-modelabel-disabled"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, `name="random-provider"`) {
		t.Error("provider radios rendered although no random provider is available")
	}
	// The enabled state must not leak: no disabled attribute on other modes.
	if strings.Contains(html, `id="bg-mode-static" class="settings-hidden" disabled`) ||
		strings.Contains(html, `id="bg-mode-triangles" class="settings-hidden" disabled`) {
		t.Error("disabled attribute leaked onto an available mode")
	}
}

func TestSettingsSaveBackground(t *testing.T) {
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
		BackgroundImgMaxUploadMB: 1,
		UnsplashAPIKey:           "test-key",
	}
	// One wallpaper file so the local provider is available too.
	if err := os.MkdirAll(envCfg.WallpaperDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(envCfg.WallpaperDir, "wp.jpg"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	post := func(fields map[string]string, fileField, fileName string, fileData []byte) *httptest.ResponseRecorder {
		return postSettingsForm(t, handler, fields, fileField, fileName, fileData)
	}
	base := map[string]string{"background": "triangles", "blur": "false", "particles": ""}

	fields := map[string]string{"background": "triangles", "blur": "dark", "dots": "on", "particles": "snow"}
	rec := post(fields, "", "", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("triangles save: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/settings/background?saved=1" {
		t.Errorf("triangles save: Location = %q", loc)
	}
	bg := userCfgSrv.Get("defaultuser").Backgrounds[0]
	if bg.Background != "triangles" || bg.Blur != "dark" || !bg.Dots || bg.Particles != "snow" {
		t.Errorf("saved bg = %+v", bg)
	}

	// Blur false and particles none save as boolean false (any-fields).
	rec = post(base, "", "", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("base save: status = %d, want 303", rec.Code)
	}
	bg = userCfgSrv.Get("defaultuser").Backgrounds[0]
	if bg.Blur != false || bg.Particles != false || bg.Dots {
		t.Errorf("saved blur/particles/dots = %v/%v/%v, want false/false/false", bg.Blur, bg.Particles, bg.Dots)
	}

	rec = post(map[string]string{
		"background": "static", "static-source": "web",
		"web-url": "https://example.org/bg.jpg", "blur": "dark", "particles": "",
	}, "", "", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("static web save: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	bg = userCfgSrv.Get("defaultuser").Backgrounds[0]
	if bg.StaticImage.Source != "web" || bg.StaticImage.WebURL != "https://example.org/bg.jpg" {
		t.Errorf("saved static image = %+v", bg.StaticImage)
	}

	// Random unsplash provider with duration (UNSPLASH_API_KEY set above).
	rec = post(map[string]string{
		"background": "random", "random-provider": "unsplash",
		"unsplash-query": "beach",
		"duration":       "3600", "blur": "light", "particles": "",
	}, "", "", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("random unsplash save: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	bg = userCfgSrv.Get("defaultuser").Backgrounds[0]
	if bg.RandomImage.Provider != "unsplash" ||
		bg.RandomImage.UnsplashQuery != "beach" || bg.RandomImage.Duration != 3600 || bg.Blur != "light" {
		t.Errorf("saved random image = %+v blur=%v", bg.RandomImage, bg.Blur)
	}

	// Random local provider (wallpaper file created above).
	rec = post(map[string]string{
		"background": "random", "random-provider": "local",
		"duration": "600", "blur": "false", "particles": "",
	}, "", "", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("random local save: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	bg = userCfgSrv.Get("defaultuser").Backgrounds[0]
	if bg.RandomImage.Provider != "local" || bg.RandomImage.Duration != 600 {
		t.Errorf("saved random local = %+v", bg.RandomImage)
	}

	// Invalid enum fields: fail fast with 400.
	invalid := []map[string]string{
		{"background": "bogus", "blur": "false", "particles": ""},
		{"background": "static", "static-source": "bogus", "blur": "false", "particles": ""},
		{"background": "random", "random-provider": "bogus", "duration": "0", "blur": "false", "particles": ""},
		{"background": "random", "random-provider": "reddit", "duration": "0", "blur": "false", "particles": ""},
		{"background": "random", "random-provider": "unsplash", "duration": "abc", "blur": "false", "particles": ""},
		{"background": "triangles", "blur": "bogus", "particles": ""},
		{"background": "triangles", "blur": "false", "particles": "bogus"},
	}
	for _, f := range invalid {
		if rec := post(f, "", "", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("post %v: status = %d, want 400", f, rec.Code)
		}
	}

	// Valid PNG upload: stored under usersDir/backgrounds/, upload_url set.
	rec = post(map[string]string{
		"background": "static", "static-source": "upload", "blur": "false", "particles": "",
	}, "bgImg", "photo.png", pngTestData)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("upload: status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	bg = userCfgSrv.Get("defaultuser").Backgrounds[0]
	firstID := bg.StaticImage.UploadURL
	if len(firstID) != 64+4 || !strings.HasSuffix(firstID, ".png") {
		t.Errorf("upload_url = %q, want 64 hex chars + .png", firstID)
	}
	stored, err := os.ReadFile(filepath.Join(dir, "backgrounds", firstID))
	if err != nil {
		t.Fatalf("uploaded file not stored: %v", err)
	}
	if !bytes.Equal(stored, pngTestData) {
		t.Error("stored file content mismatch")
	}

	// Replacing the upload deletes the old file.
	rec = post(map[string]string{
		"background": "static", "static-source": "upload", "blur": "false", "particles": "",
	}, "bgImg", "photo2.png", pngTestData)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("re-upload: status = %d, want 303", rec.Code)
	}
	bg = userCfgSrv.Get("defaultuser").Backgrounds[0]
	if bg.StaticImage.UploadURL == firstID {
		t.Error("upload_url did not change on re-upload")
	}
	if _, err := os.Stat(filepath.Join(dir, "backgrounds", firstID)); !os.IsNotExist(err) {
		t.Error("old upload not deleted on replace")
	}

	// MIME/extension mismatch, unknown content, empty file: 400.
	rec = post(base, "bgImg", "photo.gif", pngTestData)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("mime mismatch: status = %d, want 400", rec.Code)
	}
	rec = post(base, "bgImg", "photo.png", []byte("not an image at all"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown content: status = %d, want 400", rec.Code)
	}
	rec = post(base, "bgImg", "photo.png", nil)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty file: status = %d, want 400", rec.Code)
	}

	// Over the size limit: 413.
	big := make([]byte, 1<<20+1)
	copy(big, pngTestData)
	rec = post(base, "bgImg", "big.png", big)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized upload: status = %d, want 413", rec.Code)
	}

	// Uploads disabled (maxMB=0): 400.
	envCfgDisabled := &envconfig.Config{SingleUserMode: true, UsersDir: dir, BackgroundImgMaxUploadMB: 0}
	handlerDisabled := user.Middleware(envCfgDisabled, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfgDisabled))
	ct, body := multipartBody(t, base, "bgImg", "photo.png", pngTestData)
	req := httptest.NewRequest(http.MethodPost, "/settings/background", bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)
	rec = httptest.NewRecorder()
	handlerDisabled.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("disabled uploads: status = %d, want 400", rec.Code)
	}
}

// TestSettingsSaveBackgroundRandomAvailability guards the server-side mirror
// of the settings page gating (user request): the random category is only
// enabled when at least one provider is usable — unsplash needs
// UNSPLASH_API_KEY, local needs wallpaper files. Crafted saves outside
// that fail fast with 400; other modes still save.
func TestSettingsSaveBackgroundRandomAvailability(t *testing.T) {
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})

	newHandler := func(t *testing.T, unsplashKey string, withWallpaper bool) (http.Handler, *userconfig.Server) {
		t.Helper()
		dir := t.TempDir()
		userCfgSrv, err := userconfig.NewServer(dir)
		if err != nil {
			t.Fatalf("userconfig server: %v", err)
		}
		envCfg := &envconfig.Config{
			SingleUserMode: true,
			UsersDir:       dir,
			WallpaperDir:   filepath.Join(dir, "wallpaper"),
			UnsplashAPIKey: unsplashKey,
		}
		if withWallpaper {
			if err := os.MkdirAll(envCfg.WallpaperDir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(envCfg.WallpaperDir, "wp.jpg"), []byte("x"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		return user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg)), userCfgSrv
	}
	randomPost := func(provider string) map[string]string {
		return map[string]string{"background": "random", "random-provider": provider, "duration": "0", "blur": "false", "particles": ""}
	}

	t.Run("no provider available", func(t *testing.T) {
		handler, _ := newHandler(t, "", false)
		for _, provider := range []string{"unsplash", "local", "reddit"} {
			if rec := postSettingsForm(t, handler, randomPost(provider), "", "", nil); rec.Code != http.StatusBadRequest {
				t.Errorf("provider %s without any availability: status = %d, want 400", provider, rec.Code)
			}
		}
		// Other modes are unaffected.
		base := map[string]string{"background": "triangles", "blur": "false", "particles": ""}
		if rec := postSettingsForm(t, handler, base, "", "", nil); rec.Code != http.StatusSeeOther {
			t.Errorf("triangles save: status = %d, want 303", rec.Code)
		}
	})

	t.Run("unsplash key only", func(t *testing.T) {
		handler, userCfgSrv := newHandler(t, "key", false)
		if rec := postSettingsForm(t, handler, randomPost("unsplash"), "", "", nil); rec.Code != http.StatusSeeOther {
			t.Errorf("unsplash save: status = %d, want 303", rec.Code)
		}
		if rec := postSettingsForm(t, handler, randomPost("local"), "", "", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("local save without wallpapers: status = %d, want 400", rec.Code)
		}
		if got := userCfgSrv.Get("defaultuser").Backgrounds[0].RandomImage.Provider; got != "unsplash" {
			t.Errorf("stored provider = %q, want unsplash (failed local save must not overwrite)", got)
		}
	})

	t.Run("wallpapers only", func(t *testing.T) {
		handler, userCfgSrv := newHandler(t, "", true)
		if rec := postSettingsForm(t, handler, randomPost("local"), "", "", nil); rec.Code != http.StatusSeeOther {
			t.Errorf("local save: status = %d, want 303", rec.Code)
		}
		if rec := postSettingsForm(t, handler, randomPost("unsplash"), "", "", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("unsplash save without key: status = %d, want 400", rec.Code)
		}
		if got := userCfgSrv.Get("defaultuser").Backgrounds[0].RandomImage.Provider; got != "local" {
			t.Errorf("stored provider = %q, want local (failed unsplash save must not overwrite)", got)
		}
	})
}

// TestSettingsBackgroundRandomFallback guards the GET-side fallbacks: a
// saved random mode with no available provider is shown as triangles with
// the random column disabled, and a legacy reddit provider falls back to
// an available provider.
func TestSettingsBackgroundRandomFallback(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	// Seed a legacy config: mode=random, provider=reddit.
	next := *userCfgSrv.Get("defaultuser")
	next.Backgrounds = append([]userconfig.BackgroundConfig(nil), next.Backgrounds...)
	next.Backgrounds[0].Background = "random"
	next.Backgrounds[0].RandomImage.Provider = "reddit"
	if err := userCfgSrv.Set("defaultuser", &next); err != nil {
		t.Fatal(err)
	}

	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	sysSrv := sysconfig.NewServer(&sysconfig.FileSysconfig{})
	get := func(t *testing.T, envCfg *envconfig.Config) string {
		t.Helper()
		handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/background", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /settings/background: status = %d, body: %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	// No key, no wallpapers → mode coerced to triangles, random disabled.
	bare := &envconfig.Config{SingleUserMode: true, UsersDir: dir, WallpaperDir: filepath.Join(dir, "wallpaper")}
	html := get(t, bare)
	if !strings.Contains(html, `value="triangles" id="bg-mode-triangles" class="settings-hidden" checked`) {
		t.Error("saved random mode not coerced to triangles when no provider is available")
	}
	if !strings.Contains(html, `id="bg-mode-random" class="settings-hidden" disabled`) {
		t.Error("random mode not disabled when no provider is available")
	}

	// Key set → mode stays random, legacy reddit provider falls back to unsplash.
	withKey := &envconfig.Config{SingleUserMode: true, UsersDir: dir, WallpaperDir: filepath.Join(dir, "wallpaper"), UnsplashAPIKey: "k"}
	html = get(t, withKey)
	if !strings.Contains(html, `value="random" id="bg-mode-random" class="settings-hidden" checked`) {
		t.Error("random mode not kept when unsplash is available")
	}
	if !strings.Contains(html, `value="unsplash" id="bg-provider-unsplash" checked`) {
		t.Error("legacy reddit provider did not fall back to unsplash")
	}

	// Wallpapers only → legacy provider falls back to local.
	wallpaperDir := filepath.Join(dir, "wallpaper")
	if err := os.MkdirAll(wallpaperDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wallpaperDir, "wp.jpg"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	html = get(t, bare)
	if !strings.Contains(html, `value="local" id="bg-provider-local" checked`) {
		t.Error("legacy reddit provider did not fall back to local when only wallpapers are available")
	}
}

func TestBackgroundImageHandler(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	envCfg := &envconfig.Config{SingleUserMode: true, UsersDir: dir}

	next := *userCfgSrv.Get("defaultuser")
	next.Backgrounds = append([]userconfig.BackgroundConfig(nil), next.Backgrounds...)
	next.Backgrounds[0].Background = "static"
	next.Backgrounds[0].StaticImage.Source = "upload"
	next.Backgrounds[0].StaticImage.UploadURL = "test123.png"
	if err := userCfgSrv.Set("defaultuser", &next); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "backgrounds"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backgrounds", "test123.png"), pngTestData, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backgrounds", "evil.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /background/{slug}", BackgroundImageHandler(userCfgSrv, envCfg))
	// Wrapped in securityheaders.Middleware like production wiring — the
	// nosniff header comes from there, not from the handler.
	handler := securityheaders.Middleware(user.Middleware(envCfg, mux))

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	rec := get("/background/test123.png")
	if rec.Code != http.StatusOK {
		t.Fatalf("serve: status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if h := rec.Header().Get("X-Content-Type-Options"); h != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", h)
	}
	if !bytes.Equal(rec.Body.Bytes(), pngTestData) {
		t.Error("served body mismatch")
	}
	// Uploads are immutable (fresh random image ID per upload): long
	// max-age with no revalidation needed; ServeFile still supplies the
	// file-mtime Last-Modified and answers conditionals with 304.
	if cc := rec.Header().Get("Cache-Control"); cc != uploadCacheControl {
		t.Errorf("Cache-Control = %q, want uploadCacheControl", cc)
	}
	lastMod := rec.Header().Get("Last-Modified")
	if lastMod == "" {
		t.Error("no Last-Modified")
	} else {
		condReq := httptest.NewRequest(http.MethodGet, "/background/test123.png", nil)
		condReq.Header.Set("If-Modified-Since", lastMod)
		condRec := httptest.NewRecorder()
		handler.ServeHTTP(condRec, condReq)
		if condRec.Code != http.StatusNotModified {
			t.Errorf("revalidation: status = %d, want 304", condRec.Code)
		}
	}

	if rec := get("/background/nope.png"); rec.Code != http.StatusNotFound {
		t.Errorf("missing file: status = %d, want 404", rec.Code)
	}

	if rec := get("/background/evil.txt"); rec.Code != http.StatusInternalServerError {
		t.Errorf("invalid extension: status = %d, want 500", rec.Code)
	}

	// The upload stays valid regardless of the chosen mode/source (no
	// config gate, AGENTS.md): the settings page renders its "Show
	// current" link whenever an upload exists.
	next = *userCfgSrv.Get("defaultuser")
	next.Backgrounds = append([]userconfig.BackgroundConfig(nil), next.Backgrounds...)
	next.Backgrounds[0].Background = "triangles"
	if err := userCfgSrv.Set("defaultuser", &next); err != nil {
		t.Fatal(err)
	}
	if rec := get("/background/test123.png"); rec.Code != http.StatusOK {
		t.Errorf("triangles mode: status = %d, want 200 (upload still valid)", rec.Code)
	}

	next = *userCfgSrv.Get("defaultuser")
	next.Backgrounds = append([]userconfig.BackgroundConfig(nil), next.Backgrounds...)
	next.Backgrounds[0].Background = "static"
	next.Backgrounds[0].StaticImage.Source = "web"
	if err := userCfgSrv.Set("defaultuser", &next); err != nil {
		t.Fatal(err)
	}
	if rec := get("/background/test123.png"); rec.Code != http.StatusOK {
		t.Errorf("web source: status = %d, want 200 (upload still valid)", rec.Code)
	}

	// Path traversal attempt: basename reduction keeps it inside the
	// backgrounds dir — the crafted slug simply 404s.
	if rec := get("/background/..%2f..%2fconfig%2fdefaultuser.json"); rec.Code == http.StatusOK {
		t.Error("path traversal slug served a file")
	}
}

// TestWallpaperHandler covers GET /background/wallpaper/{wallpaper...}
// (old app: src/routes/background/wallpaper/[...wallpaper]/+server.ts):
// no config gate (AGENTS.md), subdirectory serving, extension check, and
// containment — including the sibling-prefix escape a plain
// strings.HasPrefix check would allow.
func TestWallpaperHandler(t *testing.T) {
	dir := t.TempDir()
	// userCfgSrv only registers BackgroundImageHandler on the shared mux
	// below (route coexistence guard); the wallpaper handler itself reads
	// no config.
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	wallDir := filepath.Join(dir, "wallpaper")
	envCfg := &envconfig.Config{SingleUserMode: true, UsersDir: dir, WallpaperDir: wallDir}

	// Top-level PNG, subdirectory JPEG, invalid-extension file, and a
	// sibling directory sharing the wallpaper dir's name prefix.
	jpegTestData := []byte{0xff, 0xd8, 0xff, 0xe0, 1, 2, 3, 4}
	files := map[string][]byte{
		filepath.Join(wallDir, "wp1.png"):                  pngTestData,
		filepath.Join(wallDir, "sub", "wp2.jpg"):           jpegTestData,
		filepath.Join(wallDir, "evil.txt"):                 []byte("x"),
		filepath.Join(dir, "wallpaper-evil", "secret.png"): pngTestData,
	}
	for full, data := range files {
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Both background routes coexist on one mux (registration must not
	// panic, and the more specific wallpaper pattern must win).
	mux := http.NewServeMux()
	mux.HandleFunc("GET /background/{slug}", BackgroundImageHandler(userCfgSrv, envCfg))
	mux.HandleFunc("GET /background/wallpaper/{wallpaper...}", WallpaperHandler(envCfg))
	// Wrapped in securityheaders.Middleware like production wiring — the
	// nosniff header comes from there, not from the handler.
	handler := securityheaders.Middleware(user.Middleware(envCfg, mux))

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	rec := get("/background/wallpaper/wp1.png")
	if rec.Code != http.StatusOK {
		t.Fatalf("serve: status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if h := rec.Header().Get("X-Content-Type-Options"); h != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", h)
	}
	if !bytes.Equal(rec.Body.Bytes(), pngTestData) {
		t.Error("served body mismatch")
	}
	// Wallpapers can change in place at the same URL: the shared SWR
	// policy + ServeFile's file-mtime Last-Modified, 304 on revalidation.
	if cc := rec.Header().Get("Cache-Control"); cc != staticCacheControl {
		t.Errorf("Cache-Control = %q, want staticCacheControl", cc)
	}
	lastMod := rec.Header().Get("Last-Modified")
	if lastMod == "" {
		t.Error("no Last-Modified")
	} else {
		condReq := httptest.NewRequest(http.MethodGet, "/background/wallpaper/wp1.png", nil)
		condReq.Header.Set("If-Modified-Since", lastMod)
		condRec := httptest.NewRecorder()
		handler.ServeHTTP(condRec, condReq)
		if condRec.Code != http.StatusNotModified {
			t.Errorf("revalidation: status = %d, want 304", condRec.Code)
		}
	}

	// Subdirectory file: 200 image/jpeg (wallpapers may nest — unlike uploads).
	rec = get("/background/wallpaper/sub/wp2.jpg")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("subdir file: status = %d, want 200 image/jpeg", rec.Code)
	}
	if !bytes.Equal(rec.Body.Bytes(), jpegTestData) {
		t.Error("subdir served body mismatch")
	}

	if rec := get("/background/wallpaper/nope.png"); rec.Code != http.StatusNotFound {
		t.Errorf("missing file: status = %d, want 404", rec.Code)
	}
	if rec := get("/background/wallpaper/sub"); rec.Code != http.StatusNotFound {
		t.Errorf("directory: status = %d, want 404", rec.Code)
	}

	if rec := get("/background/wallpaper/evil.txt"); rec.Code != http.StatusInternalServerError {
		t.Errorf("invalid extension: status = %d, want 500", rec.Code)
	}

	// Containment, tested past the mux's own path cleaning by setting the
	// wildcard value directly (user.Middleware supplies the context user).
	direct := securityheaders.Middleware(WallpaperHandler(envCfg))
	getDirect := func(wildcard string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/background/wallpaper/x", nil)
		req.SetPathValue("wallpaper", wildcard)
		rec := httptest.NewRecorder()
		direct.ServeHTTP(rec, req)
		return rec
	}
	if rec := getDirect("../../etc/passwd"); rec.Code != http.StatusBadRequest {
		t.Errorf("escaping traversal: status = %d, want 400", rec.Code)
	}
	// Sibling directory sharing the name prefix — the file EXISTS, so a
	// plain strings.HasPrefix(full, dir) check (old app) would serve it.
	if rec := getDirect("../wallpaper-evil/secret.png"); rec.Code != http.StatusBadRequest {
		t.Errorf("sibling-prefix escape: status = %d, want 400", rec.Code)
	}
	// Internal dot-segment that stays inside: cleaned and served (old-app parity).
	if rec := getDirect("sub/../wp1.png"); rec.Code != http.StatusOK {
		t.Errorf("internal dot-segment: status = %d, want 200", rec.Code)
	}
	// Encoded traversal through the full mux must never serve a file.
	if rec := get("/background/wallpaper/%2e%2e/%2e%2e/etc/passwd"); rec.Code == http.StatusOK {
		t.Error("encoded traversal served a file")
	}

	for _, cfg := range []struct{ mode, provider string }{
		{"triangles", "local"},
		{"random", "unsplash"},
		{"static", "local"},
	} {
		next := *userCfgSrv.Get("defaultuser")
		next.Backgrounds = append([]userconfig.BackgroundConfig(nil), next.Backgrounds...)
		next.Backgrounds[0].Background = cfg.mode
		next.Backgrounds[0].RandomImage.Provider = cfg.provider
		if err := userCfgSrv.Set("defaultuser", &next); err != nil {
			t.Fatal(err)
		}
		if rec := get("/background/wallpaper/wp1.png"); rec.Code != http.StatusOK {
			t.Errorf("ungated %s/%s: status = %d, want 200", cfg.mode, cfg.provider, rec.Code)
		}
	}
}

// TestHasLocalWallpapersImageFilter guards the security fix: only image
// files count as wallpapers — a stray non-image file must not enable the
// local provider (which would then 500 on non-image extensions).
func TestHasLocalWallpapersImageFilter(t *testing.T) {
	dir := t.TempDir()
	if hasLocalWallpapers(dir) {
		t.Error("empty dir: hasLocalWallpapers = true, want false")
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if hasLocalWallpapers(dir) {
		t.Error("dir with only a .txt: hasLocalWallpapers = true, want false")
	}
	if err := os.WriteFile(filepath.Join(dir, "wp.png"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if !hasLocalWallpapers(dir) {
		t.Error("dir with a .png: hasLocalWallpapers = false, want true")
	}
}

// TestSettingsSaveBackgroundBodyCap guards the security fix: the request
// body is always capped — with uploads disabled (maxMB=0) an oversized
// multipart body is rejected with 413 while parsing instead of streaming
// unbounded to temp files (disk-fill DoS).
func TestSettingsSaveBackgroundBodyCap(t *testing.T) {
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
		BackgroundImgMaxUploadMB: 0, // uploads disabled
	}
	handler := user.Middleware(envCfg, testSettingsMux(userCfgSrv, weatherClient, sysSrv, envCfg))

	// Multipart body with a 2MB form field — over the 1MB form-fields cap.
	ct, body := multipartBody(t, map[string]string{"background": "triangles", "blur": "false", "particles": "", "pad": strings.Repeat("x", 2<<20)}, "", "", nil)
	req := httptest.NewRequest(http.MethodPost, "/settings/background", bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413, body: %s", rec.Code, rec.Body.String())
	}
}

// --- MIME sniffing + form-value helpers ---

// fakeMultipartFile adapts a byte slice to multipart.File for sniffImageMime
// tests (bytes.Reader provides Reader/ReaderAt/Seeker).
type fakeMultipartFile struct {
	*bytes.Reader
}

func (fakeMultipartFile) Close() error { return nil }

func TestSniffImageMime(t *testing.T) {
	webp := append([]byte("RIFF"), 0, 0, 0, 0)
	webp = append(webp, []byte("WEBP")...)
	avif := append([]byte{0, 0, 0, 0}, []byte("ftypavif")...)
	avifSeq := append([]byte{0, 0, 0, 0}, []byte("ftypavis")...)

	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"png", pngTestData, "image/png"},
		{"jpeg", []byte{0xff, 0xd8, 0xff, 0xe0, 1, 2}, "image/jpeg"},
		{"gif", []byte("GIF89a"), "image/gif"},
		{"webp", webp, "image/webp"},
		{"avif", avif, "image/avif"},
		{"avif sequence", avifSeq, "image/avif"},
		{"unknown", []byte("plain text file"), ""},
		{"empty", []byte{}, ""},
		{"short png magic", []byte{0x89, 0x50, 0x4e}, ""},
		{"riff but not webp", []byte("RIFF....WAVE"), ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := sniffImageMime(fakeMultipartFile{bytes.NewReader(tc.data)})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("sniffImageMime() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBlurString(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{
		{"dark", "dark"},
		{"light", "light"},
		{"false", "false"},
		{false, "false"},
		{nil, "false"},
		{"bogus", "false"},
		{42, "false"},
	}
	for _, tc := range tests {
		if got := blurString(tc.in); got != tc.want {
			t.Errorf("blurString(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParticlesString(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{
		{"snow", "snow"},
		{"bubbles", "bubbles"},
		{"", ""},
		{false, ""},
		{nil, ""},
		{"bogus", ""},
		{" triangles", ""}, // no trimming: unknown values fall back
	}
	for _, tc := range tests {
		if got := particlesString(tc.in); got != tc.want {
			t.Errorf("particlesString(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestImageMimeForExt(t *testing.T) {
	tests := []struct {
		ext    string
		want   string
		wantOK bool
	}{
		{".png", "image/png", true},
		{".jpg", "image/jpeg", true},
		{".jpeg", "image/jpeg", true},
		{".webp", "image/webp", true},
		{".gif", "image/gif", true},
		{".avif", "image/avif", true},
		{".txt", "", false},
		{"", "", false},
		{".PNG", "", false}, // callers lowercase first; no case folding here
	}
	for _, tc := range tests {
		got, ok := imageMimeForExt(tc.ext)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("imageMimeForExt(%q) = (%q, %v), want (%q, %v)", tc.ext, got, ok, tc.want, tc.wantOK)
		}
	}

	// validImageExt is the bool-only view used by the wallpaper filter.
	if !validImageExt(".png") || validImageExt(".txt") {
		t.Error("validImageExt disagrees with imageMimeForExt")
	}
}

// TestWallpaperHandlerTrailingSlashDir guards the filepath.Clean before
// the containment prefix check: with WALLPAPER_DIR ending in a separator
// the uncleaned dir never matches the joined path's prefix and every
// request would 400; the check must still reject escapes.
func TestWallpaperHandlerTrailingSlashDir(t *testing.T) {
	dir := t.TempDir()
	wallDir := filepath.Join(dir, "wallpaper")
	if err := os.MkdirAll(wallDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wallDir, "wp1.png"), pngTestData, 0644); err != nil {
		t.Fatal(err)
	}
	// Sibling directory sharing the name prefix — must stay rejected.
	if err := os.MkdirAll(filepath.Join(dir, "wallpaper-evil"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wallpaper-evil", "secret.png"), pngTestData, 0644); err != nil {
		t.Fatal(err)
	}

	// Trailing separator in WALLPAPER_DIR.
	envCfg := &envconfig.Config{WallpaperDir: wallDir + string(filepath.Separator)}
	handler := WallpaperHandler(envCfg)
	get := func(wildcard string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/background/wallpaper/x", nil)
		req.SetPathValue("wallpaper", wildcard)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	if rec := get("wp1.png"); rec.Code != http.StatusOK {
		t.Errorf("trailing-slash dir: status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	if rec := get("sub/../wp1.png"); rec.Code != http.StatusOK {
		t.Errorf("trailing-slash dir, internal dot-segment: status = %d, want 200", rec.Code)
	}
	if rec := get("../wallpaper-evil/secret.png"); rec.Code != http.StatusBadRequest {
		t.Errorf("trailing-slash dir, sibling escape: status = %d, want 400", rec.Code)
	}
	if rec := get("../../etc/passwd"); rec.Code != http.StatusBadRequest {
		t.Errorf("trailing-slash dir, traversal: status = %d, want 400", rec.Code)
	}
}
