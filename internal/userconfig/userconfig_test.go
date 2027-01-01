package userconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
)

func TestNewServer(t *testing.T) {
	dir := t.TempDir()
	_, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	configDir := filepath.Join(dir, "config")
	if info, err := os.Stat(configDir); err != nil || !info.IsDir() {
		t.Error("config directory should exist")
	}

	defaultPath := filepath.Join(dir, "default-config.json")
	if _, err := os.Stat(defaultPath); err != nil {
		t.Error("default-config.json should exist")
	}
}

func TestConfigDir(t *testing.T) {
	if got, want := ConfigDir("/data/users"), "/data/users/config"; got != want {
		t.Errorf("ConfigDir = %q, want %q", got, want)
	}
}

func TestServer_GetDefault(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	cfg := s.Get("nonexistent-user")
	if cfg == nil {
		t.Fatal("Get returned nil")
	}
	if cfg.Theme != "system" {
		t.Errorf("Theme = %q, want %q", cfg.Theme, "system")
	}
	// The default config comes from embedded default.json — its version
	// must match CurrentVersion (drift guard between the JSON and the
	// constant normalize stamps onto user configs).
	if cfg.Version != CurrentVersion {
		t.Errorf("Version = %d, want %d", cfg.Version, CurrentVersion)
	}
}

func TestServer_SetAndGet(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	// Copy to avoid mutating the shared default config.
	cfg := *s.defaultConfig
	cfg.Theme = "dark"
	cfg.Weather.Units = "imperial"

	if err := s.Set("alice", &cfg); err != nil {
		t.Fatalf("Set failed: %v", err)
	}

	got := s.Get("alice")
	if got.Theme != "dark" {
		t.Errorf("Theme = %q, want %q", got.Theme, "dark")
	}
	if got.Weather.Units != "imperial" {
		t.Errorf("Units = %q, want %q", got.Weather.Units, "imperial")
	}

	data, err := os.ReadFile(filepath.Join(dir, "config", "alice.json"))
	if err != nil {
		t.Fatalf("config file not written: %v", err)
	}
	var diskCfg UserConfig
	if err := json.Unmarshal(data, &diskCfg); err != nil {
		t.Fatalf("failed to parse written config: %v", err)
	}
	if diskCfg.Theme != "dark" {
		t.Errorf("disk Theme = %q, want %q", diskCfg.Theme, "dark")
	}
}

func TestServer_GetFromDisk(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	cfg := *s.defaultConfig
	cfg.Theme = "light"
	data, _ := json.Marshal(&cfg)
	_ = os.WriteFile(filepath.Join(dir, "config", "bob.json"), data, 0644)

	got := s.Get("bob")
	if got.Theme != "light" {
		t.Errorf("Theme = %q, want %q", got.Theme, "light")
	}
}

func TestServer_ReloadAll(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	// Copy to avoid mutating the shared default config.
	cfg := *s.defaultConfig
	cfg.Theme = "dark"
	_ = s.Set("alice", &cfg)

	cfg2 := *s.defaultConfig
	cfg2.Theme = "light"
	data, _ := json.Marshal(&cfg2)
	_ = os.WriteFile(filepath.Join(dir, "config", "alice.json"), data, 0644)

	got := s.Get("alice")
	if got.Theme != "dark" {
		t.Errorf("cached Theme = %q, want %q", got.Theme, "dark")
	}

	s.ReloadAll()
	got = s.Get("alice")
	if got.Theme != "light" {
		t.Errorf("after reload Theme = %q, want %q", got.Theme, "light")
	}
}

func TestServer_ConcurrentAccess(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func(id int) {
			userID := string(rune('a' + id))
			for j := 0; j < 50; j++ {
				_ = s.Get(userID)
			}
			done <- true
		}(i)
	}
	for i := 0; i < 5; i++ {
		go func(id int) {
			userID := string(rune('a' + id))
			cfg := *s.defaultConfig
			for j := 0; j < 20; j++ {
				_ = s.Set(userID, &cfg)
			}
			done <- true
		}(i)
	}
	for i := 0; i < 15; i++ {
		<-done
	}
}

func TestNormalize_EmptyBackgrounds(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	cfg := *s.defaultConfig
	cfg.Backgrounds = []BackgroundConfig{}
	_ = s.Set("alice", &cfg)

	got := s.Get("alice")
	if len(got.Backgrounds) != 1 {
		t.Errorf("Backgrounds count = %d, want 1", len(got.Backgrounds))
	}
}

func TestNormalize_MultipleBackgrounds(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	cfg := *s.defaultConfig
	cfg.Backgrounds = []BackgroundConfig{
		{Background: "triangles"},
		{Background: "static"},
		{Background: "random"},
	}
	_ = s.Set("alice", &cfg)

	got := s.Get("alice")
	if len(got.Backgrounds) != 1 {
		t.Errorf("Backgrounds count = %d, want 1", len(got.Backgrounds))
	}
	if got.Backgrounds[0].Background != "triangles" {
		t.Errorf("Background = %q, want %q (first entry preserved)", got.Backgrounds[0].Background, "triangles")
	}
}

func TestNormalize_OnLoadFromDisk(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	_ = os.MkdirAll(configDir, 0755)

	data := `{"version": 2, "theme": "dark", "backgrounds": []}`
	_ = os.WriteFile(filepath.Join(configDir, "bob.json"), []byte(data), 0644)

	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	got := s.Get("bob")
	if len(got.Backgrounds) != 1 {
		t.Errorf("Backgrounds count = %d, want 1 after load normalization", len(got.Backgrounds))
	}
}

func TestLoadDefault(t *testing.T) {
	cfg, err := loadDefault()
	if err != nil {
		t.Fatalf("loadDefault failed: %v", err)
	}
	if cfg.Version != 2 {
		t.Errorf("Version = %d, want 2", cfg.Version)
	}
	if cfg.Theme != "system" {
		t.Errorf("Theme = %q, want %q", cfg.Theme, "system")
	}
	if len(cfg.Backgrounds) != 1 {
		t.Errorf("Backgrounds count = %d, want 1", len(cfg.Backgrounds))
	}
	if cfg.Backgrounds[0].Background != "triangles" {
		t.Errorf("Background = %q, want %q", cfg.Backgrounds[0].Background, "triangles")
	}
}

// TestNewServerReadsDefaultConfigFile verifies that a pre-existing
// default-config.json (the admin-customized instance default, see README)
// is read and used as the default for new users, and is not overwritten.
func TestNewServerReadsDefaultConfigFile(t *testing.T) {
	dir := t.TempDir()
	custom := UserConfig{Version: CurrentVersion, Theme: "dark"}
	custom.Weather.Units = "imperial"
	data, err := json.Marshal(&custom)
	if err != nil {
		t.Fatal(err)
	}
	defaultPath := filepath.Join(dir, "default-config.json")
	if err := os.WriteFile(defaultPath, data, 0644); err != nil {
		t.Fatal(err)
	}

	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	cfg := s.Get("brand-new-user")
	if cfg.Theme != "dark" {
		t.Errorf("Theme = %q, want %q from default-config.json", cfg.Theme, "dark")
	}
	if cfg.Weather.Units != "imperial" {
		t.Errorf("Weather.Units = %q, want %q from default-config.json", cfg.Weather.Units, "imperial")
	}

	// The admin's file must not be overwritten by the embedded default.
	onDisk, err := os.ReadFile(defaultPath)
	if err != nil {
		t.Fatal(err)
	}
	var diskCfg UserConfig
	if err := json.Unmarshal(onDisk, &diskCfg); err != nil {
		t.Fatalf("default-config.json on disk no longer parses: %v", err)
	}
	if diskCfg.Theme != "dark" {
		t.Errorf("default-config.json on disk Theme = %q, want %q (file was overwritten)", diskCfg.Theme, "dark")
	}
}

// TestNewServerDefaultConfigFileFallback verifies that an existing but
// unusable default-config.json (unparseable or wrong schema version) falls
// back to the embedded default instead of being used or failing startup,
// and that the invalid file is left in place.
func TestNewServerDefaultConfigFileFallback(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"unparseable", `{not json`},
		{"version mismatch", `{"version": 1, "theme": "dark"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			defaultPath := filepath.Join(dir, "default-config.json")
			if err := os.WriteFile(defaultPath, []byte(tt.content), 0644); err != nil {
				t.Fatal(err)
			}

			s, err := NewServer(dir)
			if err != nil {
				t.Fatalf("NewServer failed: %v", err)
			}
			cfg := s.Get("brand-new-user")
			if cfg.Theme != "system" {
				t.Errorf("Theme = %q, want %q (embedded default)", cfg.Theme, "system")
			}

			onDisk, err := os.ReadFile(defaultPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(onDisk) != tt.content {
				t.Error("invalid default-config.json was overwritten")
			}
		})
	}
}

func TestEscapeUserID(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"defaultuser", "defaultuser"},
		{"alice", "alice"},
		{"bob@example.com", "bob%40example.com"},
		{"../../etc/foo", "..%2F..%2Fetc%2Ffoo"},
		{`..\..\etc\foo`, "..%5C..%5Cetc%5Cfoo"},
		{"/etc/passwd", "%2Fetc%2Fpasswd"},
		{"..", ".."},
		{"a b", "a%20b"},
		{"%", "%25"},
		{"a?b=c&d", "a%3Fb%3Dc%26d"},
		{"ü", "%C3%BC"},
		{"user:name", "user%3Aname"},
		{"a+b$c", "a%2Bb%24c"},
		{"x=y&z", "x%3Dy%26z"},
		// Deliberate deviation from the old app's encodeURIComponent
		// (see AGENTS.md).
		{"!*'()~-_.", "%21%2A%27%28%29~-_."},
	}
	for _, tt := range tests {
		if got := escapeUserID(tt.in); got != tt.want {
			t.Errorf("escapeUserID(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestServer_UserIDCannotEscapeConfigDir verifies the path-traversal fix:
// userids come from the Remote-User request header, so a crafted value
// must not be able to read or write files outside usersDir/config. The
// userid is escaped (url.PathEscape + @ : & = + $) before it becomes a
// filename, so it cannot contain path separators.
func TestServer_UserIDCannotEscapeConfigDir(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	// Sentinel outside usersDir, at the exact spot a raw (unencoded)
	// path build would resolve "../../etc/foo" to: parent(dir)/etc/foo.json.
	// Theme "light" is distinct from the default "system".
	sentinel := filepath.Join(filepath.Dir(dir), "etc", "foo.json")
	if err := os.MkdirAll(filepath.Dir(sentinel), 0755); err != nil {
		t.Fatal(err)
	}
	sentinelCfg := *s.defaultConfig
	sentinelCfg.Theme = "light"
	data, err := json.Marshal(&sentinelCfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sentinel, data, 0644); err != nil {
		t.Fatal(err)
	}

	// Arbitrary read: without encoding, Get("../../etc/foo") loads the
	// sentinel from outside usersDir.
	if got := s.Get("../../etc/foo"); got.Theme == "light" {
		t.Error("Get(../../etc/foo) read the sentinel file outside usersDir")
	}

	userids := []string{
		"../../etc/foo",
		"/etc/foo",
		`..\..\etc\foo`,
		"sub/dir/user",
		"..",
		".",
		"bob@example.com",
	}
	for _, userid := range userids {
		cfg := *s.defaultConfig
		cfg.Theme = "dark"
		if err := s.Set(userid, &cfg); err != nil {
			t.Errorf("Set(%q) failed: %v", userid, err)
			continue
		}

		encoded := filepath.Join(dir, "config", escapeUserID(userid)+".json")
		if _, err := os.Stat(encoded); err != nil {
			t.Errorf("Set(%q): expected config file %q not written: %v", userid, encoded, err)
		}

		// Round-trip through disk uses the same encoding.
		s.ReloadAll()
		if got := s.Get(userid); got.Theme != "dark" {
			t.Errorf("Get(%q) after reload: Theme = %q, want dark", userid, got.Theme)
		}
	}

	// Arbitrary write: the sentinel must be untouched — a raw path build
	// would have overwritten it via Set("../../etc/foo").
	raw, err := os.ReadFile(sentinel)
	if err != nil {
		t.Fatalf("sentinel unreadable: %v", err)
	}
	var after UserConfig
	if err := json.Unmarshal(raw, &after); err != nil {
		t.Fatalf("sentinel parse: %v", err)
	}
	if after.Theme != "light" {
		t.Errorf("sentinel outside usersDir was overwritten (Theme = %q, want light)", after.Theme)
	}

	// Containment: nothing may have been written outside usersDir. The
	// parent of dir is this test's private temp root, so any file there
	// but not under dir is traversal evidence (the sentinel excepted —
	// we created it above).
	outside := []string{}
	root := filepath.Dir(dir)
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if path != sentinel && path != dir && !strings.HasPrefix(path, dir+string(os.PathSeparator)) {
			outside = append(outside, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	for _, p := range outside {
		t.Errorf("file written outside usersDir: %q", p)
	}
}

func TestBackgroundAccessor(t *testing.T) {
	// Nil receiver and empty slice must be safe — templates guard with
	// {{with .Settings.Background}} and existing tests render pages with
	// hand-built empty configs.
	var nilCfg *UserConfig
	if bg := nilCfg.Background(); bg != nil {
		t.Errorf("nil receiver: Background() = %v, want nil", bg)
	}
	if bg := (&UserConfig{}).Background(); bg != nil {
		t.Errorf("empty config: Background() = %v, want nil", bg)
	}

	cfg := &UserConfig{Backgrounds: []BackgroundConfig{{Dots: true}, {Dots: false}}}
	bg := cfg.Background()
	if bg == nil {
		t.Fatal("Background() = nil, want first entry")
	}
	if !bg.Dots {
		t.Error("Background() did not return the first entry")
	}
}

func TestBlurMode(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"false", false, ""},
		{"dark", "dark", "dark"},
		{"light", "light", "light"},
		{"unexpected string", "bogus", ""},
		{"nil", nil, ""},
		{"true", true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bg := &BackgroundConfig{Blur: tc.in}
			if got := bg.BlurMode(); got != tc.want {
				t.Errorf("BlurMode() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParticlesName(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"false", false, ""},
		{"snow", "snow", "snow"},
		{"triangles", "triangles", "triangles"},
		{"unexpected string", "bogus", ""},
		{"empty string", "", ""},
		{"nil", nil, ""},
		{"true", true, ""},
		{"number", 42, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bg := &BackgroundConfig{Particles: tc.in}
			if got := bg.ParticlesName(); got != tc.want {
				t.Errorf("ParticlesName() = %q, want %q", got, tc.want)
			}
		})
	}
	var nilBg *BackgroundConfig
	if got := nilBg.ParticlesName(); got != "" {
		t.Errorf("nil receiver ParticlesName() = %q, want %q", got, "")
	}
	// Every name in the canonical list validates.
	for _, name := range ParticlesNames {
		bg := &BackgroundConfig{Particles: name}
		if got := bg.ParticlesName(); got != name {
			t.Errorf("ParticlesName() = %q, want %q", got, name)
		}
	}
}

// TestIsConfigured covers the weather location completeness check: zip
// mode needs both zip and country, lonlat needs both coordinates, and
// any other mode is unconfigured.
func TestIsConfigured(t *testing.T) {
	strptr := func(s string) *string { return &s }
	floatptr := func(f float64) *float64 { return &f }

	tests := []struct {
		name string
		cfg  WeatherConfig
		want bool
	}{
		{"zip complete", WeatherConfig{Mode: "zip", ZipCode: strptr("10115"), CountryCode: strptr("de")}, true},
		{"zip missing country", WeatherConfig{Mode: "zip", ZipCode: strptr("10115")}, false},
		{"zip empty country", WeatherConfig{Mode: "zip", ZipCode: strptr("10115"), CountryCode: strptr("")}, false},
		{"zip missing zip", WeatherConfig{Mode: "zip", CountryCode: strptr("de")}, false},
		{"lonlat complete", WeatherConfig{Mode: "lonlat", Lon: floatptr(13.4), Lat: floatptr(52.5)}, true},
		{"lonlat zero coords", WeatherConfig{Mode: "lonlat", Lon: floatptr(0), Lat: floatptr(0)}, true},
		{"lonlat missing lat", WeatherConfig{Mode: "lonlat", Lon: floatptr(13.4)}, false},
		{"bogus mode", WeatherConfig{Mode: "bogus", ZipCode: strptr("10115"), CountryCode: strptr("de")}, false},
		{"empty", WeatherConfig{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.IsConfigured(); got != tc.want {
				t.Errorf("IsConfigured() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestVersionCheck guards the schema version semantics: mismatching files
// are refused (default config served, never silently overwritten) and Set
// stamps CurrentVersion onto everything it saves.
// Mutation-verified: removing the load-time check fails this test.
func TestVersionCheck(t *testing.T) {
	writeConfig := func(t *testing.T, dir, user, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, "config"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "config", user+".json"), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("matching version loads", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "bob", `{"version": 2, "theme": "dark", "backgrounds": []}`)
		s, err := NewServer(dir)
		if err != nil {
			t.Fatalf("NewServer failed: %v", err)
		}
		got := s.Get("bob")
		if got.Theme != "dark" {
			t.Errorf("Theme = %q, want %q (file data must load)", got.Theme, "dark")
		}
		if got.Version != CurrentVersion {
			t.Errorf("Version = %d, want %d", got.Version, CurrentVersion)
		}
	})

	for _, tc := range []struct{ name, data string }{
		{"older version", `{"version": 1, "theme": "dark", "backgrounds": []}`},
		{"newer version", `{"version": 99, "theme": "dark", "backgrounds": []}`},
		{"missing version", `{"theme": "dark", "backgrounds": []}`},
	} {
		t.Run(tc.name+" refused", func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, "bob", tc.data)
			s, err := NewServer(dir)
			if err != nil {
				t.Fatalf("NewServer failed: %v", err)
			}
			got := s.Get("bob")
			if got.Theme == "dark" {
				t.Errorf("mismatching file was loaded (Theme = %q); want default config", got.Theme)
			}
			if got != s.defaultConfig {
				t.Error("mismatching file did not fall back to the default config")
			}
		})
	}

	t.Run("Set stamps current version", func(t *testing.T) {
		dir := t.TempDir()
		s, err := NewServer(dir)
		if err != nil {
			t.Fatalf("NewServer failed: %v", err)
		}
		cfg := *s.defaultConfig
		cfg.Version = 0
		if err := s.Set("alice", &cfg); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if got := s.Get("alice"); got.Version != CurrentVersion {
			t.Errorf("Version after Set = %d, want %d", got.Version, CurrentVersion)
		}
		data, err := os.ReadFile(filepath.Join(dir, "config", "alice.json"))
		if err != nil {
			t.Fatal(err)
		}
		var onDisk UserConfig
		if err := json.Unmarshal(data, &onDisk); err != nil {
			t.Fatal(err)
		}
		if onDisk.Version != CurrentVersion {
			t.Errorf("on-disk Version = %d, want %d", onDisk.Version, CurrentVersion)
		}
	})
}

// TestGet_DoesNotCacheMisses guards the no-cache-on-miss decision: gets for
// users without a saved config must not insert cache entries — header-derived
// userids could otherwise grow the map without bound. Successfully loaded
// configs are still cached.
// Mutation-verified: restoring the unconditional cache insert fails this
// test.
func TestGet_DoesNotCacheMisses(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	// Distinct unknown userids (the header-derived-userid attack shape):
	// none may leave a cache entry.
	for _, id := range []string{"ghost1", "ghost2", "ghost3", "alice\" OR \"1\"=\"1"} {
		if got := s.Get(id); got != s.defaultConfig {
			t.Errorf("Get(%q) did not return the default config", id)
		}
	}
	if n := len(s.cache); n != 0 {
		t.Errorf("cache has %d entries after misses, want 0 (misses must not be cached)", n)
	}

	// A user with a saved config IS cached.
	cfg := *s.defaultConfig
	cfg.Theme = "dark"
	if err := s.Set("real", &cfg); err != nil {
		t.Fatalf("Set: %v", err)
	}
	s2, err := NewServer(dir) // fresh server, empty cache
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	if got := s2.Get("real"); got.Theme != "dark" {
		t.Errorf("Get(real) Theme = %q, want dark", got.Theme)
	}
	if n := len(s2.cache); n != 1 {
		t.Errorf("cache has %d entries after loading a saved config, want 1", n)
	}

	// A version-mismatched file also falls back uncached (it returns the
	// default config, which must not be cached either).
	writeCfg := `{"version": 1, "theme": "dark", "backgrounds": []}`
	if err := os.WriteFile(filepath.Join(dir, "config", "stale.json"), []byte(writeCfg), 0644); err != nil {
		t.Fatal(err)
	}
	s3, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	s3.Get("stale")
	if n := len(s3.cache); n != 0 {
		t.Errorf("cache has %d entries after a version-mismatch fallback, want 0", n)
	}
}

// TestBlurModeOf guards the canonical blur mapping: it lives exactly once,
// in BlurModeOf; the BlurMode method and ui's blurString both delegate to it.
func TestBlurModeOf(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{false, ""},
		{"dark", "dark"},
		{"light", "light"},
		{"bogus", ""},
		{nil, ""},
		{true, ""},
		{42, ""},
	}
	for _, tc := range cases {
		if got := BlurModeOf(tc.in); got != tc.want {
			t.Errorf("BlurModeOf(%v) = %q, want %q", tc.in, got, tc.want)
		}
		// The method must agree with the package-level function.
		bg := &BackgroundConfig{Blur: tc.in}
		if got := bg.BlurMode(); got != tc.want {
			t.Errorf("BlurMode() for %v = %q, want %q (must match BlurModeOf)", tc.in, got, tc.want)
		}
	}
}

// TestStaticImageURL guards the static background image URL mapping.
// Mutation-verified: breaking the mapping fails this test.
func TestStaticImageURL(t *testing.T) {
	for _, tc := range []struct {
		name string
		bg   *BackgroundConfig
		want string
	}{
		{"upload", &BackgroundConfig{Background: "static", StaticImage: StaticImageConfig{Source: "upload", UploadURL: "abc.png"}}, "/background/abc.png"},
		{"web", &BackgroundConfig{Background: "static", StaticImage: StaticImageConfig{Source: "web", WebURL: "https://example.com/bg.jpg"}}, "https://example.com/bg.jpg"},
		{"upload without id", &BackgroundConfig{Background: "static", StaticImage: StaticImageConfig{Source: "upload"}}, ""},
		{"web without url", &BackgroundConfig{Background: "static", StaticImage: StaticImageConfig{Source: "web"}}, ""},
		{"random mode", &BackgroundConfig{Background: "random", StaticImage: StaticImageConfig{Source: "upload", UploadURL: "abc.png"}}, ""},
		{"triangles mode", &BackgroundConfig{Background: "triangles"}, ""},
		{"unknown source", &BackgroundConfig{Background: "static", StaticImage: StaticImageConfig{Source: "crafted"}}, ""},
		{"nil", nil, ""},
	} {
		if got := tc.bg.StaticImageURL(); got != tc.want {
			t.Errorf("%s: StaticImageURL() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestDefaultBackground_Fallback(t *testing.T) {
	// Default config without backgrounds → hardcoded fallback.
	s := &Server{defaultConfig: &UserConfig{}}
	bg := s.defaultBackground()
	if bg.Background != "triangles" || bg.Blur != "dark" || !bg.Dots || bg.Particles != false {
		t.Errorf("defaultBackground() = %+v, want triangles/dark/dots fallback", bg)
	}
	if bg.StaticImage.Source != "upload" || bg.RandomImage.Provider != "unsplash" {
		t.Errorf("defaultBackground() sources = %+v, want upload/unsplash", bg)
	}
}

func TestWriteFile_Error(t *testing.T) {
	s := &Server{}
	err := s.writeFile(filepath.Join(t.TempDir(), "missing", "cfg.json"), &UserConfig{})
	if err == nil {
		t.Fatal("expected error for unwritable path, got nil")
	}
}

func TestNewServer_ConfigDirFails(t *testing.T) {
	// usersDir is a regular file → creating usersDir/config fails.
	f := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(f, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewServer(f); err == nil {
		t.Fatal("expected error when usersDir is a file, got nil")
	}
}

// TestWriteFile_AtomicReplace verifies writeFile's temp-file + rename
// behavior: the target gets the new content with 0644 perms, a previous
// file is fully replaced, and no temp files are left behind.
func TestWriteFile_AtomicReplace(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	path := filepath.Join(dir, "config", "alice.json")

	cfg := *s.defaultConfig
	cfg.Theme = "dark"
	if err := s.writeFile(path, &cfg); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0644 {
		t.Errorf("mode = %o, want 0644", info.Mode().Perm())
	}
	ino1 := info.Sys().(*syscall.Stat_t).Ino
	var onDisk UserConfig
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatalf("written file does not parse: %v", err)
	}
	if onDisk.Theme != "dark" {
		t.Errorf("Theme = %q, want dark", onDisk.Theme)
	}

	// Replace: the old content must be gone, not merged or truncated, and
	// the swap must go through rename — the path must point at a NEW inode,
	// not the same one rewritten in place. An in-place write is what would
	// let a concurrent unlocked Get observe a partially written file.
	// Mutation-verified: a direct os.WriteFile keeps the inode and fails here.
	cfg.Theme = "light"
	if err := s.writeFile(path, &cfg); err != nil {
		t.Fatalf("second writeFile: %v", err)
	}
	info2, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if ino2 := info2.Sys().(*syscall.Stat_t).Ino; ino2 == ino1 {
		t.Error("writeFile rewrote the file in place (same inode); want atomic temp+rename (new inode)")
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatalf("replaced file does not parse: %v", err)
	}
	if onDisk.Theme != "light" {
		t.Errorf("Theme after replace = %q, want light", onDisk.Theme)
	}

	// No temp files left in the config directory.
	entries, err := os.ReadDir(filepath.Join(dir, "config"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Errorf("temp file left behind: %q", e.Name())
		}
	}
}

// TestServer_GetDuringConcurrentSet guards the read-during-write race: with
// writeFile's atomic temp+rename, a Get reading the file unlocked while a Set
// is writing must always see a complete config — never a partially written
// one (which would fall back to the default). The written configs carry a
// large field so a non-atomic write is caught mid-flight; ReloadAll forces
// readers back onto the disk path. Run with -race.
// Mutation-verified: reverting writeFile to a direct os.WriteFile makes
// readers observe the parse-fallback mid-write.
func TestServer_GetDuringConcurrentSet(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	big := strings.Repeat("x", 1<<20)
	write := func(theme string) {
		cfg := *s.defaultConfig
		// Copy the shared Backgrounds slice before mutating it.
		cfg.Backgrounds = append([]BackgroundConfig(nil), s.defaultConfig.Backgrounds...)
		cfg.Theme = theme
		cfg.Backgrounds[0].StaticImage.WebURL = big
		if err := s.Set("alice", &cfg); err != nil {
			t.Fatalf("Set: %v", err)
		}
	}
	write("dark")

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				cfg := s.Get("alice")
				if cfg == nil {
					t.Error("Get returned nil")
					return
				}
				if cfg.Theme != "dark" && cfg.Theme != "light" {
					t.Errorf("Get fell back mid-write: Theme = %q, want dark/light", cfg.Theme)
					return
				}
				if got := len(cfg.Backgrounds[0].StaticImage.WebURL); got != len(big) {
					t.Errorf("Get saw a partial file: WebURL len = %d, want %d", got, len(big))
					return
				}
			}
		}()
	}

	themes := []string{"dark", "light"}
	for i := 0; i < 50; i++ {
		s.ReloadAll() // force readers back onto the disk path
		write(themes[i%2])
	}
	close(stop)
	wg.Wait()

	if got := s.Get("alice"); got.Theme != themes[49%2] {
		t.Errorf("final Get Theme = %q, want %q", got.Theme, themes[49%2])
	}
}

// BenchmarkGetMiss measures the no-saved-config path: misses are never
// cached, so every call stats the disk. RunParallel shares one userid, so
// with the disk read inside the write lock the old version serializes and
// does not scale with parallelism.
func BenchmarkGetMiss(b *testing.B) {
	s, err := NewServer(b.TempDir())
	if err != nil {
		b.Fatalf("NewServer failed: %v", err)
	}
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			s.Get("ghost")
		}
	})
}

// BenchmarkGetHit measures the cached path: a pure map read behind RLock.
func BenchmarkGetHit(b *testing.B) {
	s, err := NewServer(b.TempDir())
	if err != nil {
		b.Fatalf("NewServer failed: %v", err)
	}
	cfg := *s.defaultConfig
	if err := s.Set("alice", &cfg); err != nil {
		b.Fatalf("Set failed: %v", err)
	}
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			s.Get("alice")
		}
	})
}
