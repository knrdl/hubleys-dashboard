package ui

import (
	"net/http"
	"net/http/httptest"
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

// --- Search bar (old app: src/routes/search/Widget.svelte) ---

func searchbarTestData(engines []*sysconfig.SearchEngine) DashboardData {
	return DashboardData{
		User:     &user.Info{UserID: "alice", Lang: "en"},
		Settings: &userconfig.UserConfig{},
		Sections: []*sysconfig.Section{
			{
				Title: "Main",
				Tiles: []*sysconfig.Tile{
					{Title: "Admin", Subtitle: "Panel", URL: &sysconfig.URL{Value: "https://admin.example.com"}},
					{
						Title: "Tools",
						Menu: &sysconfig.Menu{Tiles: []*sysconfig.Tile{
							{Title: "Sub One", Subtitle: "Sub Two"},
							{Title: "Nested", Menu: &sysconfig.Menu{Tiles: []*sysconfig.Tile{{Title: "Deep"}}}},
						}},
					},
				},
			},
		},
		SearchEngines: engines,
		IsDashboard:   true,
		localizedData: newLocalizedData(i18n.Load(), "en"),
		shellData:     newShellData(),
	}
}

func renderDashboard(t *testing.T, data DashboardData) string {
	t.Helper()
	var buf strings.Builder
	if err := templates.ExecuteTemplate(&buf, "dashboard", data); err != nil {
		t.Fatalf("render dashboard: %v", err)
	}
	return buf.String()
}

func TestDashboardSearchbarRender(t *testing.T) {
	engines := []*sysconfig.SearchEngine{
		{
			Title:           "Example",
			SearchURL:       "https://example.com/search?foo=bar&baz=qux",
			AutocompleteURL: "https://example.com/ac",
			Target:          "new-tab", // exercises the mapping to _blank
		},
		{Title: "Dashboard", FilterDashboard: true}, // defaults: param "q", target _blank
	}
	data := searchbarTestData(engines)
	html := renderDashboard(t, data)

	checks := []struct {
		name string
		want string
	}{
		{"form action", `action="https://example.com/search?foo=bar&amp;baz=qux"`},
		{"form target", `target="_blank"`},
		{"engine select", `id="searchbar-engine"`},
		{"input name", `name="q"`},
		{"placeholder translated (2 engines)", `placeholder="Search"`},
		{"hidden param 1", `name="foo" value="bar"`},
		{"hidden param 2", `name="baz" value="qux"`},
		{"submit button", `id="searchbar-submit"`},
		{"datalist", `id="searchboxAutocomplete"`},
		{"dashboard.min.js", `src="static/js/dashboard.min.js"`},
		{"tile title element", `<h3 class="tile-title">Admin</h3>`},
		{"tile subtitle element", `<h4 class="tile-subtitle">Panel</h4>`},
		{"menu title element", `<h3 class="tile-title">Tools</h3>`},
		{"option data-filter-dashboard", `data-filter-dashboard="true"`},
	}
	for _, c := range checks {
		if !strings.Contains(html, c.want) {
			t.Errorf("missing %s: %s", c.name, c.want)
		}
	}
	// With multiple engines the <option> elements carry the engine data;
	// the form tag itself must not carry data attributes (single-engine only).
	start := strings.Index(html, "<form")
	formTag := html[start : start+strings.Index(html[start:], ">")]
	for _, unwanted := range []string{"data-search-url", "data-search-parameter", "data-autocomplete-url", "data-filter-dashboard", "data-target"} {
		if strings.Contains(formTag, unwanted) {
			t.Errorf("form tag carries %s with multiple engines — the options carry the data", unwanted)
		}
	}
	if n := strings.Count(html, "<option value="); n != 2 {
		t.Errorf("option count = %d, want 2", n)
	}
	if strings.Contains(html, `id="searchbar-engines"`) {
		t.Error("JSON script blob still rendered — engine data belongs in data attributes")
	}
}

func TestDashboardSearchbarSingleEngine(t *testing.T) {
	engines := []*sysconfig.SearchEngine{
		{Title: "Only", SearchURL: "https://only.example.com/", Target: "same-tab"}, // maps to _self
	}
	data := searchbarTestData(engines)
	html := renderDashboard(t, data)

	if strings.Contains(html, `id="searchbar-engine"`) {
		t.Error("select rendered with a single engine")
	}
	if !strings.Contains(html, `placeholder="Only"`) {
		t.Error("placeholder should be the engine title with a single engine")
	}
	if !strings.Contains(html, "searchbar-input searchbar-single") {
		t.Error("input missing searchbar-single class")
	}
	if strings.Contains(html, "searchbar-with-select") {
		t.Error("input should not have searchbar-with-select with a single engine")
	}
	// The single engine's data rides on the form (no options to carry it).
	for _, want := range []string{
		`data-search-url="https://only.example.com/"`,
		`data-search-parameter="q"`,
		`data-target="_self"`,
		`data-filter-dashboard="false"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing form data attribute: %s", want)
		}
	}
}

func TestDashboardSearchbarAbsent(t *testing.T) {
	html := renderDashboard(t, searchbarTestData(nil))
	for _, unwanted := range []string{`id="searchbar-form"`, `class="searchbar-section"`, `data-search-url=`} {
		if strings.Contains(html, unwanted) {
			t.Errorf("search bar rendered without engines: %s", unwanted)
		}
	}
	// dashboard.js is still referenced (it no-ops without the form).
	if !strings.Contains(html, `src="static/js/dashboard.min.js"`) {
		t.Error("dashboard.js not referenced")
	}
}

func TestAllowedSearchEngines(t *testing.T) {
	allowAll := sysconfig.AccessRule{Bool: true}
	cfg := &sysconfig.FileSysconfig{
		SearchEngines: []*sysconfig.SearchEngine{
			{Title: "Open", SearchURL: "https://open.example.com/", Allow: allowAll},
			{Title: "Denied", SearchURL: "https://denied.example.com/", Allow: allowAll, Deny: sysconfig.AccessRule{Bool: true}},
			{Title: "AliceOnly", SearchURL: "https://alice.example.com/?x=1", Allow: sysconfig.AccessRule{Rules: []string{"user:alice"}}, Target: "same-tab"},
			{Title: "NoAllow", SearchURL: "https://noallow.example.com/"}, // old app: never shows without explicit allow
		},
	}

	alice := &user.Info{UserID: "alice"}
	engines := allowedSearchEngines(cfg, alice)
	if len(engines) != 2 {
		t.Fatalf("alice: got %d engines, want 2 (denied and allow-less filtered out)", len(engines))
	}
	if engines[0].Title != "Open" || engines[1].Title != "AliceOnly" {
		t.Errorf("alice: engines = %+v", engines)
	}

	bob := &user.Info{UserID: "bob"}
	engines = allowedSearchEngines(cfg, bob)
	if len(engines) != 1 || engines[0].Title != "Open" {
		t.Errorf("bob: engines = %+v, want only Open", engines)
	}
}

// --- Menu tile popup (old app: src/routes/Tile.svelte + TileFolder.svelte) ---

func TestDashboardMenuPopupRender(t *testing.T) {
	data := searchbarTestData(nil)
	data.Sections[0].Tiles = []*sysconfig.Tile{
		{
			Title: "Tools",
			Menu: &sysconfig.Menu{
				Title: "Tools Menu",
				Tiles: []*sysconfig.Tile{
					{Title: "Sub One", URL: &sysconfig.URL{Value: "https://sub.example.com"}},
					{Title: "Nested", Menu: &sysconfig.Menu{Tiles: []*sysconfig.Tile{
						{Title: "Deep", URL: &sysconfig.URL{Value: "https://deep.example.com"}},
					}}},
				},
			},
		},
		{
			Title: "Mixed",
			URL:   &sysconfig.URL{Value: "https://mixed.example.com"},
			Menu:  &sysconfig.Menu{Tiles: []*sysconfig.Tile{{Title: "Inner", URL: &sysconfig.URL{Value: "https://inner.example.com"}}}},
		},
	}
	html := renderDashboard(t, data)

	checks := []struct {
		name string
		want string
	}{
		{"tile wrap", `class="tile-wrap"`},
		{"menu button", `class="tile tile-menu"`},
		{"menu button aria", `aria-haspopup="dialog"`},
		{"popup dialog", `<dialog class="tile-popup"`},
		{"popup label from menu title", `aria-label="Tools Menu"`},
		{"popup label fallback to tile title", `aria-label="Nested"`},
		{"popup title", `<h2 class="tile-popup-title">Tools Menu</h2>`},
		{"popup grid", `class="tile-popup-grid"`},
		{"popup sub-tile", `<h3 class="tile-title">Sub One</h3>`},
		{"nested popup tile", `<h3 class="tile-title">Deep</h3>`},
		{"ellipsis trigger", `class="tile-menu-more"`},
		{"ellipsis title translated", `title="Menu"`},
		{"ellipsis icon", `viewBox="0 0 128 512"`},
		{"plus badge on menu-only tiles", `class="tile-menu-plus"`},
		{"plus badge title translated", `title="Show more"`},
		{"plus icon", `M256 64c0-17.7`},
		{"mixed tile link", `href="https://mixed.example.com"`},
		{"mixed popup tile", `<h3 class="tile-title">Inner</h3>`},
	}
	for _, c := range checks {
		if !strings.Contains(html, c.want) {
			t.Errorf("missing %s: %s", c.name, c.want)
		}
	}
	if n := strings.Count(html, `<dialog class="tile-popup"`); n != 3 {
		t.Errorf("dialog count = %d, want 3", n)
	}
	if n := strings.Count(html, `class="tile-menu-plus"`); n != 2 {
		t.Errorf("plus badge count = %d, want 2 (Tools + Nested)", n)
	}
	if n := strings.Count(html, `class="tile-menu-more"`); n != 1 {
		t.Errorf("ellipsis trigger count = %d, want 1 (Mixed)", n)
	}
	// Positioning happens via CSSOM in dashboard.js — no style attributes (CSP).
	if strings.Contains(html, `style="`) {
		t.Error("menu popup markup contains an inline style attribute")
	}
}

// --- Tile icon fallbacks (old app: src/routes/Tile.svelte icon chain) ---

func TestDashboardTileIconFallback(t *testing.T) {
	// Markers are unique path-data starts of the fallback icons and the
	// grid class names, so counts are unambiguous in the rendered page.
	const (
		circleQuestion = "M256 512a256"
		folderOpen     = "M56 225.6"
		expand         = "M32 32C14.3"
		gridCols       = "tile-icon-grid tile-icon-grid-cols"
		gridRows       = "tile-icon-grid-rows"
		gridCells      = `class="tile-icon-grid-cell`
		gridCellWide   = "tile-icon-grid-cell-wide"
	)
	url := func(v string) *sysconfig.URL { return &sysconfig.URL{Value: v} }

	tests := []struct {
		name  string
		tiles []*sysconfig.Tile
		want  map[string]int // marker → expected occurrence count
	}{
		{
			name:  "url tile without icon gets circle-question",
			tiles: []*sysconfig.Tile{{Title: "A", URL: url("https://a.example.com")}},
			want:  map[string]int{circleQuestion: 1, folderOpen: 0, gridCols: 0},
		},
		{
			name: "menu tile with icon sub-tiles gets the icon grid",
			tiles: []*sysconfig.Tile{{Title: "B", Menu: &sysconfig.Menu{Tiles: []*sysconfig.Tile{
				{Title: "b1", Emoji: "X", URL: url("https://b1.example.com")},
				{Title: "b2", Emoji: "Y", URL: url("https://b2.example.com")},
			}}}},
			want: map[string]int{gridCols: 1, gridRows: 0, gridCells: 2, gridCellWide: 0, circleQuestion: 0, expand: 0, folderOpen: 0},
		},
		{
			name: "menu tile without sub-tile icons gets folder-open",
			tiles: []*sysconfig.Tile{{Title: "C", Menu: &sysconfig.Menu{Tiles: []*sysconfig.Tile{
				{Title: "c1"},
			}}}},
			want: map[string]int{folderOpen: 1, gridCols: 0, circleQuestion: 0},
		},
		{
			name: "menu tile with url gets circle-question before the grid",
			tiles: []*sysconfig.Tile{{Title: "D", URL: url("https://d.example.com"), Menu: &sysconfig.Menu{Tiles: []*sysconfig.Tile{
				{Title: "d1", Emoji: "Z", URL: url("https://d1.example.com")},
			}}}},
			want: map[string]int{circleQuestion: 1, gridCols: 0, folderOpen: 0},
		},
		{
			name: "grid cells: expand fallback, rows class and wide last cell",
			tiles: []*sysconfig.Tile{{Title: "E", Menu: &sysconfig.Menu{Tiles: []*sysconfig.Tile{
				{Title: "e1", Emoji: "P", URL: url("https://e1.example.com")},
				{Title: "e2"},
				{Title: "e3", Logo: "l", URL: url("https://e3.example.com")},
			}}}},
			want: map[string]int{gridCols: 1, gridRows: 1, gridCells: 3, gridCellWide: 1, expand: 1, circleQuestion: 0, folderOpen: 0},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := searchbarTestData(nil)
			data.Sections[0].Tiles = tc.tiles
			html := renderDashboard(t, data)
			for marker, want := range tc.want {
				if got := strings.Count(html, marker); got != want {
					t.Errorf("count of %q = %d, want %d", marker, got, want)
				}
			}
		})
	}
}

// --- Tile logo URLs (old app: src/routes/Tile.svelte logo2url) ---

func TestDashboardTileLogoURL(t *testing.T) {
	tests := []struct {
		name string
		logo string
		want string // expected img src
	}{
		{"slug goes through the logo route", "grafana", `src="logo/grafana"`},
		{"absolute https URL is used as-is", "https://example.com/x.png", `src="https://example.com/x.png"`},
		{"absolute http URL is used as-is", "http://example.com/x.png", `src="http://example.com/x.png"`},
		{"special characters are path-escaped", "my logo", `src="logo/my%20logo"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := searchbarTestData(nil)
			data.Sections[0].Tiles = []*sysconfig.Tile{
				{Title: "T", Logo: tc.logo, URL: &sysconfig.URL{Value: "https://t.example.com"}},
			}
			html := renderDashboard(t, data)
			if !strings.Contains(html, tc.want) {
				t.Errorf("missing img %s for logo %q", tc.want, tc.logo)
			}
		})
	}

	// Grid cell logos resolve through the same method.
	data := searchbarTestData(nil)
	data.Sections[0].Tiles = []*sysconfig.Tile{{Title: "M", Menu: &sysconfig.Menu{Tiles: []*sysconfig.Tile{
		{Title: "s1", Logo: "https://example.com/s.png", URL: &sysconfig.URL{Value: "https://s1.example.com"}},
	}}}}
	html := renderDashboard(t, data)
	if !strings.Contains(html, `src="https://example.com/s.png"`) {
		t.Error("grid cell logo with absolute URL not used as-is")
	}
}

// --- Tile link targets (old app: Tile.svelte's replace chain) ---

func TestDashboardTileTargetMapping(t *testing.T) {
	data := searchbarTestData(nil) // no search engines: no form target="_blank" noise
	data.Sections[0].Tiles = []*sysconfig.Tile{
		{Title: "Default", URL: &sysconfig.URL{Value: "https://a.example.com"}},                     // "" → _blank
		{Title: "NewTab", URL: &sysconfig.URL{Value: "https://b.example.com", Target: "new-tab"}},   // → _blank
		{Title: "SameTab", URL: &sysconfig.URL{Value: "https://c.example.com", Target: "same-tab"}}, // → _self
		{Title: "RawSelf", URL: &sysconfig.URL{Value: "https://d.example.com", Target: "_self"}},    // passes through
		{ // URL + menu: the mixed branch renders the target too
			Title: "Mixed",
			URL:   &sysconfig.URL{Value: "https://e.example.com", Target: "same-tab"}, // → _self
			Menu: &sysconfig.Menu{Tiles: []*sysconfig.Tile{
				{Title: "Sub", URL: &sysconfig.URL{Value: "https://f.example.com", Target: "new-tab"}}, // → _blank
			}},
		},
	}
	html := renderDashboard(t, data)

	for marker, want := range map[string]int{
		`target="_blank"`: 3, // Default, NewTab, Sub
		`target="_self"`:  3, // SameTab, RawSelf, Mixed
	} {
		if got := strings.Count(html, marker); got != want {
			t.Errorf("count of %s = %d, want %d", marker, got, want)
		}
	}
	// The friendly names must never reach the HTML: a raw target="same-tab"
	// would open a named window, not the same tab (old app maps them).
	for _, raw := range []string{`target="same-tab"`, `target="new-tab"`} {
		if strings.Contains(html, raw) {
			t.Errorf("unmapped target rendered: %s", raw)
		}
	}
}

// --- Messages (old app: src/routes/messages/Widget.svelte) ---

func TestDashboardMessagesRender(t *testing.T) {
	data := searchbarTestData(nil)
	data.Messages = []MessageView{
		{HTML: `<h1 style="font-size: 18pt">Welcome</h1><p>Edit the <code>config.yml</code> file.</p>`},
		{HTML: `<p>Second message with a <a href="https://example.com">link</a>.</p>`},
	}
	html := renderDashboard(t, data)

	checks := []struct {
		name string
		want string
	}{
		{"section", `class="messages-section"`},
		{"article", `class="message"`},
		{"close button", `class="message-close"`},
		{"close title translated", `title="Close"`},
		{"xmark icon", `viewBox="0 0 384 512"`},
		{"raw html h1", `<h1 style="font-size: 18pt">Welcome</h1>`},
		{"raw html code", `<code>config.yml</code>`},
		{"raw html link", `<a href="https://example.com">link</a>`},
	}
	for _, c := range checks {
		if !strings.Contains(html, c.want) {
			t.Errorf("missing %s: %s", c.name, c.want)
		}
	}
	if strings.Contains(html, "&lt;h1") {
		t.Error("message HTML was escaped — must be raw like the old app's {@html}")
	}
	if n := strings.Count(html, `class="message"`); n != 2 {
		t.Errorf("article count = %d, want 2", n)
	}
}

func TestDashboardMessagesAbsent(t *testing.T) {
	html := renderDashboard(t, searchbarTestData(nil))
	if strings.Contains(html, "messages-section") {
		t.Error("messages section rendered without messages")
	}
}

func TestNewMessageViews(t *testing.T) {
	allowAll := sysconfig.AccessRule{Bool: true}
	cfg := &sysconfig.FileSysconfig{
		Messages: []*sysconfig.Message{
			{HTML: "<p>open</p>", Allow: allowAll},
			{HTML: "<p>denied</p>", Allow: allowAll, Deny: sysconfig.AccessRule{Bool: true}},
			{HTML: "<p>alice</p>", Allow: sysconfig.AccessRule{Rules: []string{"user:alice"}}},
			{HTML: "<p>noallow</p>"}, // old app: never shows without explicit allow
		},
	}

	views := newMessageViews(cfg, &user.Info{UserID: "alice"})
	if len(views) != 2 {
		t.Fatalf("alice: got %d messages, want 2", len(views))
	}
	if string(views[0].HTML) != "<p>open</p>" || string(views[1].HTML) != "<p>alice</p>" {
		t.Errorf("alice: messages = %+v", views)
	}

	views = newMessageViews(cfg, &user.Info{UserID: "bob"})
	if len(views) != 1 || string(views[0].HTML) != "<p>open</p>" {
		t.Errorf("bob: messages = %+v, want only the open one", views)
	}
}

// --- Authz filtering of sections/tiles (old app: getUserSections in
// src/lib/server/authz.ts, incl. the sanitizeFileConfig defaults in
// src/lib/server/sysconfig/index.ts) ---

func TestAllowedSections(t *testing.T) {
	cfg, err := sysconfig.Parse([]byte(`
sections:
  - title: Main
    allow: true
    tiles:
      - title: Open
        url: https://open.example.com
      - title: Hidden
        url: https://hidden.example.com
        allow: false
      - title: BobOnly
        url: https://bob.example.com
        allow: [user:bob]
      - title: Menu
        menu:
          tiles:
            - title: Sub
              url: https://sub.example.com
      - title: DeniedMenu
        url: https://dm.example.com
        menu:
          deny: true
          tiles:
            - title: X
              url: https://x.example.com
      - title: EmptyMenu
        menu:
          tiles:
            - title: Y
              url: https://y.example.com
              allow: false
      - title: Nested
        menu:
          tiles:
            - title: Inner
              menu:
                tiles:
                  - title: Deep
                    url: https://deep.example.com
  - title: Denied
    deny: true
    tiles:
      - title: T
        url: https://t.example.com
  - title: Empty
    allow: true
    tiles:
      - title: H
        url: https://h.example.com
        allow: false
  - title: NoSectionAllow
    tiles:
      - title: NoTileAllow
        url: https://nta.example.com
      - title: Explicit
        url: https://e.example.com
        allow: true
      - title: MenuNoAllow
        menu:
          tiles:
            - title: Sub
              url: https://s.example.com
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	alice := &user.Info{UserID: "alice"}
	sections := allowedSections(cfg, alice)
	if len(sections) != 2 || sections[0].Title != "Main" || sections[1].Title != "NoSectionAllow" {
		t.Fatalf("alice: got %d sections, want [Main NoSectionAllow]", len(sections))
	}

	main := sections[0]
	if len(main.Tiles) != 4 {
		t.Fatalf("alice: Main tiles = %d, want 4 (Open, Menu, DeniedMenu, Nested)", len(main.Tiles))
	}
	if main.Tiles[0].Title != "Open" || main.Tiles[1].Title != "Menu" ||
		main.Tiles[2].Title != "DeniedMenu" || main.Tiles[3].Title != "Nested" {
		t.Errorf("alice: Main tiles = %+v", main.Tiles)
	}
	// Menu tile keeps its menu with the allowed sub-tile (menu sub-tiles
	// without an allow rule default to allowed).
	if main.Tiles[1].Menu == nil || len(main.Tiles[1].Menu.Tiles) != 1 || main.Tiles[1].Menu.Tiles[0].Title != "Sub" {
		t.Errorf("alice: Menu tile menu = %+v, want 1 sub-tile Sub", main.Tiles[1].Menu)
	}
	// DeniedMenu keeps its URL but loses the denied menu.
	if main.Tiles[2].Menu != nil || main.Tiles[2].URL == nil {
		t.Errorf("alice: DeniedMenu = %+v, want URL-only tile", main.Tiles[2])
	}
	nested := main.Tiles[3].Menu
	if nested == nil || len(nested.Tiles) != 1 || nested.Tiles[0].Menu == nil ||
		len(nested.Tiles[0].Menu.Tiles) != 1 || nested.Tiles[0].Menu.Tiles[0].Title != "Deep" {
		t.Errorf("alice: Nested menu = %+v, want Nested → Inner → Deep", nested)
	}
	// NoSectionAllow (no own allow rule): the sanitizer denied its direct
	// tiles without explicit allow, so only Explicit survives.
	if len(sections[1].Tiles) != 1 || sections[1].Tiles[0].Title != "Explicit" {
		t.Errorf("alice: NoSectionAllow tiles = %+v, want only Explicit", sections[1].Tiles)
	}

	// The shared sysconfig must not be mutated by filtering.
	if len(cfg.Sections[0].Tiles) != 7 {
		t.Error("allowedSections mutated the shared sysconfig (Main tile count)")
	}
	deniedMenu := cfg.Sections[0].Tiles[4]
	if deniedMenu.Menu == nil || !deniedMenu.Menu.Deny.Bool {
		t.Error("allowedSections mutated the shared sysconfig (DeniedMenu menu)")
	}

	bobSections := allowedSections(cfg, &user.Info{UserID: "bob"})
	if len(bobSections) != 2 || len(bobSections[0].Tiles) != 5 {
		t.Errorf("bob: got %d sections, want Main with 5 tiles + NoSectionAllow", len(bobSections))
	}
}

func TestDashboardHandlerAuthz(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	// Built through Parse so sanitizer defaults apply: the Visible tile
	// has no own allow rule but its section has one (→ allowed), while
	// the NoAllow engine and the notallowed message have no allow rule at
	// all (→ never show up, old app sanitizeFileConfig).
	cfg, err := sysconfig.Parse([]byte(`
sections:
  - title: Main
    allow: true
    tiles:
      - title: Visible
        url: https://visible.example.com
      - title: Hidden
        url: https://hidden.example.com
        allow: false
search_engines:
  - title: Open
    search_url: https://open.example.com/
    allow: true
  - title: NoAllow
    search_url: https://noallow.example.com/
messages:
  - html: "<p>shown</p>"
    allow: true
  - html: "<p>notallowed</p>"
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	sysSrv := sysconfig.NewServer(cfg)
	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	calendarClient := calendar.NewClient(time.Minute, 100, 0, time.Second)
	handler := user.Middleware(envCfg, DashboardHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, i18n.Load()))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"Visible", "shown", "Open"} {
		if !strings.Contains(body, want) {
			t.Errorf("allowed content %q not rendered", want)
		}
	}
	for _, unwanted := range []string{"Hidden", "notallowed", "NoAllow"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("forbidden content %q rendered", unwanted)
		}
	}
}

// --- Tiles layout/position (old app: +page.svelte reads userConfig.tiles) ---

func TestDashboardLayoutPosition(t *testing.T) {
	render := func(layout, position string) string {
		data := searchbarTestData(nil)
		data.Settings.Tiles = userconfig.TilesConfig{Layout: layout, Position: position}
		return renderDashboard(t, data)
	}

	// Layout: only "center" adds max-w-screen-lg (section-center); "wide"
	// and unset render full-width sections (old app: === 'center' check).
	if html := render("center", "top"); !strings.Contains(html, `class="section section-center"`) {
		t.Error("layout=center: section-center class missing")
	}
	for _, layout := range []string{"wide", ""} {
		if html := render(layout, "top"); strings.Contains(html, "section-center") {
			t.Errorf("layout=%q: section-center must not render", layout)
		}
	}

	// Position top (or unset): plain wrapper below the searchbar, no
	// bottom/split markup, no scroll buttons.
	for _, position := range []string{"top", ""} {
		html := render("center", position)
		if !strings.Contains(html, `class="tiles-wrapper"`) {
			t.Errorf("position=%q: plain tiles-wrapper missing", position)
		}
		for _, unwanted := range []string{"tiles-wrapper-bottom", "tiles-wrapper-split", "scroll-button", "dashboard-split"} {
			if strings.Contains(html, unwanted) {
				t.Errorf("position=%q: %q must not render", position, unwanted)
			}
		}
	}

	// Position bottom: the wrapper grows and place-content-end pushes the
	// tiles to the viewport bottom.
	if html := render("center", "bottom"); !strings.Contains(html, `class="tiles-wrapper tiles-wrapper-bottom"`) {
		t.Error("position=bottom: tiles-wrapper-bottom missing")
	}

	// Position split: main becomes the scroll container, down button on the
	// first screen, wrapper one viewport below with the up button.
	html := render("center", "split")
	for _, want := range []string{
		`class="dashboard dashboard-split"`,
		`class="tiles-wrapper tiles-wrapper-split"`,
		`class="scroll-down-section"`,
		`class="scroll-up-section"`,
		`title="Scroll down" hidden`, // rendered hidden, revealed by dashboard.js
		`title="Scroll up" hidden`,
		`<span class="sr-only">Scroll down</span>`,
		`<span class="sr-only">Scroll up</span>`,
		"M169.4 374.6", // angle-down icon path
		"M169.4 137.4", // angle-up icon path
	} {
		if !strings.Contains(html, want) {
			t.Errorf("position=split: missing %q", want)
		}
	}
	// Structure: down button before the wrapper, up button inside it before
	// the sections (old app +page.svelte order).
	down := strings.Index(html, "scroll-down-section")
	wrapper := strings.Index(html, "tiles-wrapper")
	up := strings.Index(html, "scroll-up-section")
	section := strings.Index(html, `class="section section-center"`)
	if down >= wrapper || wrapper >= up || up >= section {
		t.Errorf("position=split: wrong element order (down=%d wrapper=%d up=%d section=%d)", down, wrapper, up, section)
	}
}

// TestDashboardHandlerLayoutPosition proves the wiring end to end: the
// saved user config's tiles layout/position flow through DashboardHandler
// into the rendered page.
func TestDashboardHandlerLayoutPosition(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	cfg := *userCfgSrv.Get("defaultuser")
	cfg.Tiles = userconfig.TilesConfig{Layout: "wide", Position: "split"}
	if err := userCfgSrv.Set("defaultuser", &cfg); err != nil {
		t.Fatalf("set config: %v", err)
	}

	sysCfg, err := sysconfig.Parse([]byte(`
sections:
  - title: Main
    allow: true
    tiles:
      - title: Admin
        url: https://admin.example.com
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	sysSrv := sysconfig.NewServer(sysCfg)
	envCfg := &envconfig.Config{SingleUserMode: true}
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	calendarClient := calendar.NewClient(time.Minute, 100, 0, time.Second)
	handler := user.Middleware(envCfg, DashboardHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, i18n.Load()))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`class="dashboard dashboard-split"`,
		`class="tiles-wrapper tiles-wrapper-split"`,
		`data-scroll="down"`,
		`data-scroll="up"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("handler with position=split: missing %q", want)
		}
	}
	if strings.Contains(body, "section-center") {
		t.Error("handler with layout=wide must not render section-center")
	}
}
