package sysconfig

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadDefault(t *testing.T) {
	c, err := LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault failed: %v", err)
	}
	if len(c.SearchEngines) == 0 {
		t.Error("expected search engines in default config")
	}
	if len(c.Sections) == 0 {
		t.Error("expected sections in default config")
	}
	if len(c.Messages) == 0 {
		t.Error("expected messages in default config")
	}
}

func TestLoad_FromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	content := `
search_engines:
  - title: TestEngine
    search_url: https://example.org/search
    allow: true

sections:
  - title: TestSection
    allow: true
    tiles:
      - title: TestTile
        url: https://example.org
        emoji: "🔥"
`
	_ = os.WriteFile(path, []byte(content), 0644)

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(c.SearchEngines) != 1 || c.SearchEngines[0].Title != "TestEngine" {
		t.Error("search engine not parsed correctly")
	}
	if len(c.Sections) != 1 || c.Sections[0].Title != "TestSection" {
		t.Error("section not parsed correctly")
	}
}

func TestLoad_MissingFileWritesDefault(t *testing.T) {
	dir := t.TempDir()
	// Parent directory does not exist yet — Load must create it.
	path := filepath.Join(dir, "sub", "config.yml")

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(c.SearchEngines) == 0 {
		t.Error("expected default config when file doesn't exist")
	}

	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("default config file not written: %v", err)
	}
	if !bytes.Equal(written, defaultYAML) {
		t.Error("written config file does not match the embedded default")
	}

	def, err := LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault failed: %v", err)
	}
	if !reflect.DeepEqual(c, def) {
		t.Error("Load of a missing file should parse to the same config as LoadDefault")
	}
}

func TestLoad_DoesNotOverwriteExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	content := []byte("search_engines:\n  - title: Custom\n    search_url: https://example.org\n    allow: true\n")
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(c.SearchEngines) != 1 || c.SearchEngines[0].Title != "Custom" {
		t.Errorf("expected custom config, got %+v", c.SearchEngines)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, content) {
		t.Error("existing config file was overwritten")
	}
}

func TestLoad_ReadError(t *testing.T) {
	// A directory as config path fails to read (and is not IsNotExist).
	_, err := Load(t.TempDir())
	if err == nil {
		t.Fatal("expected error when config path is a directory")
	}
	if !strings.Contains(err.Error(), "reading config file") {
		t.Errorf("error %q should mention reading config file", err.Error())
	}
}

func TestLoad_WriteError(t *testing.T) {
	// Dangling symlink: reading it reports IsNotExist, but writing through it
	// fails because the symlink target's directory does not exist.
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if err := os.Symlink(filepath.Join(dir, "missing", "config.yml"), path); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error when the default config cannot be written")
	}
	if !strings.Contains(err.Error(), "writing default config file") {
		t.Errorf("error %q should mention writing default config file", err.Error())
	}
}

func TestLoad_InvalidYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	_ = os.WriteFile(path, []byte("invalid: yaml: [unclosed"), 0644)

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for invalid YAML, got nil")
	}
}

// --- Parse validation tests ---

func TestParse_InvalidYAML(t *testing.T) {
	_, err := Parse([]byte("invalid: yaml: [unclosed"))
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestParse_Empty(t *testing.T) {
	c, err := Parse([]byte(""))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if c.Sections == nil || c.SearchEngines == nil {
		t.Error("slices should be non-nil after sanitize")
	}
}

func TestParse_ValidMinimal(t *testing.T) {
	data := `
search_engines:
  - title: Test
    search_url: https://example.org
    allow: true
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(c.SearchEngines) != 1 {
		t.Fatalf("expected 1 engine, got %d", len(c.SearchEngines))
	}
}

// --- Validation error tests ---

func TestParse_MissingSearchEngineTitle(t *testing.T) {
	data := `
search_engines:
  - search_url: https://example.org
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for missing title")
	}
	if !strings.Contains(err.Error(), "title") {
		t.Errorf("error %q should mention title", err.Error())
	}
}

func TestParse_MissingSearchEngineURL(t *testing.T) {
	data := `
search_engines:
  - title: Test
    allow: true
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for missing search_url")
	}
	if !strings.Contains(err.Error(), "search_url") {
		t.Errorf("error %q should mention search_url", err.Error())
	}
}

func TestParse_SearchEngineFilterDashboardNoURL(t *testing.T) {
	// filter_dashboard=true doesn't need search_url
	data := `
search_engines:
  - title: Dashboard
    filter_dashboard: true
    allow: true
`
	_, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed for filter_dashboard engine: %v", err)
	}
}

func TestParse_FilterDashboardWithSearchURL(t *testing.T) {
	data := `
search_engines:
  - title: Dashboard
    filter_dashboard: true
    search_url: https://example.org
    allow: true
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error: search_url must be empty when filter_dashboard is true")
	}
	if !strings.Contains(err.Error(), "search_url must be empty") {
		t.Errorf("error %q should mention search_url must be empty", err.Error())
	}
}

func TestParse_FilterDashboardWithAutocompleteURL(t *testing.T) {
	data := `
search_engines:
  - title: Dashboard
    filter_dashboard: true
    autocomplete_url: https://example.org/ac
    allow: true
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error: autocomplete_url must be empty when filter_dashboard is true")
	}
	if !strings.Contains(err.Error(), "autocomplete_url must be empty") {
		t.Errorf("error %q should mention autocomplete_url must be empty", err.Error())
	}
}

func TestParse_InvalidRulePrefix(t *testing.T) {
	data := `
search_engines:
  - title: Test
    search_url: https://example.org
    allow: invalid:format
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for invalid rule prefix")
	}
	if !strings.Contains(err.Error(), "invalid rule") {
		t.Errorf("error %q should mention invalid rule", err.Error())
	}
}

func TestParse_EmptyRuleValue(t *testing.T) {
	data := `
search_engines:
  - title: Test
    search_url: https://example.org
    allow: "user:"
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for empty rule value")
	}
	if !strings.Contains(err.Error(), "empty value") {
		t.Errorf("error %q should mention empty value", err.Error())
	}
}

func TestParse_InvalidRuleInList(t *testing.T) {
	data := `
search_engines:
  - title: Test
    search_url: https://example.org
    allow:
      - user:alice
      - badrule
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for invalid rule in list")
	}
}

func TestParse_ValidRulePrefixes(t *testing.T) {
	prefixes := []string{"user:alice", "username:bob", "group:admins", "email:a@b.c", "mail:a@b.c"}
	for _, prefix := range prefixes {
		t.Run(prefix, func(t *testing.T) {
			data := `
search_engines:
  - title: Test
    search_url: https://example.org
    allow: "` + prefix + `"
`
			_, err := Parse([]byte(data))
			if err != nil {
				t.Errorf("Parse failed for valid rule %q: %v", prefix, err)
			}
		})
	}
}

func TestParse_InvalidTarget(t *testing.T) {
	data := `
sections:
  - allow: true
    tiles:
      - title: Test
        url:
          value: https://example.org
          target: invalid-target
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for invalid target")
	}
	if !strings.Contains(err.Error(), "invalid target") {
		t.Errorf("error %q should mention invalid target", err.Error())
	}
}

func TestParse_ValidTargets(t *testing.T) {
	targets := []string{"new-tab", "same-tab", "_self", "_blank", "_parent", "_top"}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			data := `
sections:
  - allow: true
    tiles:
      - title: Test
        url:
          value: https://example.org
          target: ` + target + `
`
			_, err := Parse([]byte(data))
			if err != nil {
				t.Errorf("Parse failed for valid target %q: %v", target, err)
			}
		})
	}
}

func TestParse_TileMissingTitle(t *testing.T) {
	data := `
sections:
  - allow: true
    tiles:
      - url: https://example.org
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for missing tile title")
	}
}

func TestParse_TileNoURLOrMenu(t *testing.T) {
	data := `
sections:
  - allow: true
    tiles:
      - title: Test
        emoji: "🔥"
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for tile with no url or menu")
	}
	if !strings.Contains(err.Error(), "url or menu") {
		t.Errorf("error %q should mention url or menu", err.Error())
	}
}

func TestParse_TileEmptyURLValue(t *testing.T) {
	data := `
sections:
  - allow: true
    tiles:
      - title: Test
        url:
          value: ""
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for empty url value")
	}
}

func TestParse_MissingCalendarURL(t *testing.T) {
	data := `
calendars:
  - allow: true
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for missing calendar url")
	}
}

func TestParse_MissingMessageHTML(t *testing.T) {
	data := `
messages:
  - allow: true
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for missing message html")
	}
}

func TestParse_EmptyMenu(t *testing.T) {
	data := `
sections:
  - allow: true
    tiles:
      - title: Parent
        menu:
          title: EmptyMenu
          tiles: []
`
	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("expected error for empty menu")
	}
	if !strings.Contains(err.Error(), "at least one tile") {
		t.Errorf("error %q should mention at least one tile", err.Error())
	}
}

// --- AccessRule parsing tests ---

func TestParse_AccessRuleBool(t *testing.T) {
	data := `
search_engines:
  - title: A
    search_url: https://example.org
    allow: true
  - title: B
    search_url: https://example.org
    allow: false
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if !c.SearchEngines[0].Allow.Bool || c.SearchEngines[0].Allow.Rules != nil {
		t.Error("allow: true should be Bool=true, IsList=false")
	}
	if c.SearchEngines[1].Allow.Bool || c.SearchEngines[1].Allow.Rules != nil {
		t.Error("allow: false should be Bool=false, IsList=false")
	}
}

func TestParse_AccessRuleString(t *testing.T) {
	data := `
search_engines:
  - title: Test
    search_url: https://example.org
    allow: user:alice
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	allow := c.SearchEngines[0].Allow
	if allow.Rules == nil || len(allow.Rules) != 1 || allow.Rules[0] != "user:alice" {
		t.Errorf("allow = %+v, want IsList=true, Rules=[user:alice]", allow)
	}
}

func TestParse_AccessRuleList(t *testing.T) {
	data := `
search_engines:
  - title: Test
    search_url: https://example.org
    allow:
      - user:alice
      - group:admins
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	allow := c.SearchEngines[0].Allow
	if allow.Rules == nil || len(allow.Rules) != 2 {
		t.Errorf("allow = %+v, want IsList=true, 2 rules", allow)
	}
}

// --- URL parsing tests ---

func TestParse_URLString(t *testing.T) {
	data := `
sections:
  - allow: true
    tiles:
      - title: Test
        url: https://example.org
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	url := c.Sections[0].Tiles[0].URL
	if url == nil || url.Value != "https://example.org" || url.Target != "" {
		t.Errorf("URL = %+v, want Value=https://example.org, Target empty", url)
	}
}

func TestParse_URLObject(t *testing.T) {
	data := `
sections:
  - allow: true
    tiles:
      - title: Test
        url:
          value: https://example.org
          target: same-tab
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	url := c.Sections[0].Tiles[0].URL
	if url == nil || url.Value != "https://example.org" || url.Target != "same-tab" {
		t.Errorf("URL = %+v, want Value=https://example.org, Target=same-tab", url)
	}
}

// --- Menu parsing tests ---

func TestParse_MenuSimpleList(t *testing.T) {
	data := `
sections:
  - allow: true
    tiles:
      - title: Parent
        menu:
          - title: Child1
            url: https://example.org/1
          - title: Child2
            url: https://example.org/2
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	menu := c.Sections[0].Tiles[0].Menu
	if menu == nil || len(menu.Tiles) != 2 {
		t.Fatalf("Menu = %+v, want 2 tiles", menu)
	}
	// After sanitize, menu title defaults to parent title
	if menu.Title != "Parent" {
		t.Errorf("Menu.Title = %q, want %q", menu.Title, "Parent")
	}
}

func TestParse_MenuNested(t *testing.T) {
	data := `
sections:
  - allow: true
    tiles:
      - title: L1
        menu:
          - title: L2
            menu:
              - title: L3
                url: https://example.org/deep
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tile := c.Sections[0].Tiles[0]
	if tile.Menu == nil || len(tile.Menu.Tiles) != 1 {
		t.Fatal("L1 menu missing")
	}
	l2 := tile.Menu.Tiles[0]
	if l2.Menu == nil || len(l2.Menu.Tiles) != 1 {
		t.Fatal("L2 menu missing")
	}
	l3 := l2.Menu.Tiles[0]
	if l3.Title != "L3" || l3.URL == nil || l3.URL.Value != "https://example.org/deep" {
		t.Error("L3 tile incorrect")
	}
}

// --- Sanitize tests ---

func TestParse_BackwardsCompatTiles(t *testing.T) {
	data := `
tiles:
  - title: LegacyTile
    url: https://example.org
    allow: true
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(c.Sections) != 1 {
		t.Fatalf("expected 1 section from backwards compat, got %d", len(c.Sections))
	}
	if c.Tiles != nil {
		t.Error("Tiles should be nil after backwards compat")
	}
	if c.Sections[0].Tiles[0].Title != "LegacyTile" {
		t.Error("tile title mismatch")
	}
}

func TestParse_DefaultAllowValues(t *testing.T) {
	data := `
search_engines:
  - title: NoAllow
    search_url: https://example.org

sections:
  - title: NoSectionAllow
    tiles:
      - title: NoTileAllow
        url: https://example.org
  - title: WithAllow
    allow: true
    tiles:
      - title: NoTileAllowButSectionHas
        url: https://example.org
      - title: MenuTile
        menu:
          tiles:
            - title: SubNoAllow
              url: https://example.org
`
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	engine := c.SearchEngines[0]
	if engine.Allow.Bool {
		t.Error("search engine allow should default to false")
	}

	section := c.Sections[0]
	if !section.Allow.Bool {
		t.Error("section allow should default to true")
	}
	tile := section.Tiles[0]
	if tile.Allow.Bool {
		t.Error("direct tile of allow-less section should default to false")
	}

	withAllow := c.Sections[1]
	if tile := withAllow.Tiles[0]; !tile.Allow.Bool {
		t.Error("tile of section with allow should default to true")
	}
	menuTile := withAllow.Tiles[1]
	if menuTile.Menu == nil || !menuTile.Menu.Allow.Bool {
		t.Error("menu without allow should default to true")
	}
	if sub := menuTile.Menu.Tiles[0]; !sub.Allow.Bool {
		t.Error("menu sub-tile without allow should default to true")
	}
}

func TestParse_WarnsOnAllowlessDirectTile(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	_, err := Parse([]byte(`
sections:
  - title: S
    tiles:
      - title: T
        url: https://example.org
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "never show up") || !strings.Contains(out, "T") {
		t.Errorf("expected warning about tile T, got: %q", out)
	}

	// A section WITH allow (or a tile with its own allow) must not warn.
	buf.Reset()
	_, err = Parse([]byte(`
sections:
  - title: S
    allow: true
    tiles:
      - title: T
        url: https://example.org
  - title: S2
    tiles:
      - title: T2
        url: https://example.org
        allow: true
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("unexpected warning for allowed tiles: %q", buf.String())
	}
}

func TestParse_WarnsOnMissingAllow(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	_, err := Parse([]byte(`
search_engines:
  - title: E
    search_url: https://example.org
calendars:
  - url: https://example.org/cal.ics
messages:
  - html: "<p>hi</p>"
tiles:
  - title: Compat
    url: https://example.org
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"search engine", "calendar", "message", "Compat"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected warning containing %q, got: %q", want, out)
		}
	}
	if n := strings.Count(out, "never show up"); n != 4 {
		t.Errorf("expected 4 warnings (engine, calendar, message, compat tile), got %d: %q", n, out)
	}

	// Entries with an explicit allow must not warn.
	buf.Reset()
	_, err = Parse([]byte(`
search_engines:
  - title: E
    search_url: https://example.org
    allow: true
calendars:
  - url: https://example.org/cal.ics
    allow: true
messages:
  - html: "<p>hi</p>"
    allow: true
tiles:
  - title: Compat
    url: https://example.org
    allow: true
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("unexpected warnings for allowed entries: %q", buf.String())
	}
}

// assertAllRulesSet enforces the post-Parse invariant: every allow/deny
// rule in the config is resolved (set=true) — see AGENTS.md (Authz) for
// why this contract matters.
func assertAllRulesSet(t *testing.T, c *FileSysconfig) {
	t.Helper()
	check := func(rule AccessRule, what string) {
		t.Helper()
		if !rule.set {
			t.Errorf("%s: rule not resolved (set=false) after Parse", what)
		}
	}
	var walkTiles func(tiles []*Tile, path string)
	walkTiles = func(tiles []*Tile, path string) {
		for i, tile := range tiles {
			p := fmt.Sprintf("%s/tiles[%d](%q)", path, i, tile.Title)
			check(tile.Allow, p+"/allow")
			check(tile.Deny, p+"/deny")
			if tile.Menu != nil {
				check(tile.Menu.Allow, p+"/menu/allow")
				check(tile.Menu.Deny, p+"/menu/deny")
				walkTiles(tile.Menu.Tiles, p+"/menu")
			}
		}
	}
	for i, s := range c.Sections {
		p := fmt.Sprintf("sections[%d](%q)", i, s.Title)
		check(s.Allow, p+"/allow")
		check(s.Deny, p+"/deny")
		walkTiles(s.Tiles, p)
	}
	for i, e := range c.SearchEngines {
		check(e.Allow, fmt.Sprintf("search_engines[%d]/allow", i))
		check(e.Deny, fmt.Sprintf("search_engines[%d]/deny", i))
	}
	for i, cal := range c.Calendars {
		check(cal.Allow, fmt.Sprintf("calendars[%d]/allow", i))
		check(cal.Deny, fmt.Sprintf("calendars[%d]/deny", i))
	}
	for i, m := range c.Messages {
		check(m.Allow, fmt.Sprintf("messages[%d]/allow", i))
		check(m.Deny, fmt.Sprintf("messages[%d]/deny", i))
	}
}

func TestParse_AllRulesResolved(t *testing.T) {
	t.Run("default config", func(t *testing.T) {
		c, err := LoadDefault()
		if err != nil {
			t.Fatalf("LoadDefault: %v", err)
		}
		assertAllRulesSet(t, c)
	})

	t.Run("all entry kinds and menu forms", func(t *testing.T) {
		c, err := Parse([]byte(`
search_engines:
  - title: E1
    search_url: https://example.org
  - title: E2
    search_url: https://example.org
    allow: true
    deny: [user:bob]
calendars:
  - url: https://example.org/cal.ics
messages:
  - html: "<p>hi</p>"
    allow: true
tiles:
  - title: CompatNoAllow
    url: https://example.org
  - title: CompatAllow
    url: https://example.org
    allow: true
sections:
  - title: NoAllow
    tiles:
      - title: T1
        url: https://example.org
      - title: T2
        url: https://example.org
        allow: true
      - title: MenuMap
        menu:
          title: M
          tiles:
            - title: Sub1
              url: https://example.org
            - title: SubMenu
              menu:
                - title: Deep
                  url: https://example.org
      - title: MenuSeq
        menu:
          - title: Sub2
            url: https://example.org
  - title: WithAllow
    allow: true
    deny: false
    tiles:
      - title: T3
        url: https://example.org
`))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		assertAllRulesSet(t, c)
		// Compat top-level tiles are moved into a prepended section, so
		// the walker above covers them there.
		if len(c.Tiles) != 0 {
			t.Errorf("compat tiles should be moved into a section, c.Tiles = %d", len(c.Tiles))
		}
		if len(c.Sections) != 3 || c.Sections[0].Title != "" {
			t.Errorf("expected prepended compat section + 2 config sections, got %d sections", len(c.Sections))
		}
	})
}

// --- Default config validation ---

func TestDefaultConfig_Valid(t *testing.T) {
	_, err := LoadDefault()
	if err != nil {
		t.Fatalf("default config failed validation: %v", err)
	}
}

func TestDefaultConfig_NestedMenus(t *testing.T) {
	c, err := LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault failed: %v", err)
	}

	var animalsTile *Tile
	for _, section := range c.Sections {
		for _, tile := range section.Tiles {
			if tile.Title == "Animals" {
				animalsTile = tile
				break
			}
		}
	}
	if animalsTile == nil {
		t.Fatal("Animals tile not found")
	}
	if animalsTile.Menu == nil {
		t.Fatal("Animals tile should have a menu")
	}

	var catsMenu *Menu
	for _, t := range animalsTile.Menu.Tiles {
		if t.Title == "Cats" {
			catsMenu = t.Menu
			break
		}
	}
	if catsMenu == nil {
		t.Fatal("Cats submenu not found")
	}
	if len(catsMenu.Tiles) != 4 {
		t.Errorf("Cats submenu should have 4 tiles, got %d", len(catsMenu.Tiles))
	}
}
