package sysconfig

import "testing"

func TestSearchParam(t *testing.T) {
	if got := (&SearchEngine{}).SearchParam(); got != "q" {
		t.Errorf("SearchParam() = %q, want q", got)
	}
	if got := (&SearchEngine{SearchParameter: "query"}).SearchParam(); got != "query" {
		t.Errorf("SearchParam() = %q, want query", got)
	}
}

func TestHTMLTarget(t *testing.T) {
	cases := map[string]string{
		"":         "_blank",
		"new-tab":  "_blank",
		"same-tab": "_self",
		"_blank":   "_blank",
		"_self":    "_self",
		"_parent":  "_parent",
		"_top":     "_top",
	}
	for in, want := range cases {
		if got := (&SearchEngine{Target: in}).HTMLTarget(); got != want {
			t.Errorf("SearchEngine.HTMLTarget(%q) = %q, want %q", in, got, want)
		}
		if got := (&URL{Target: in}).HTMLTarget(); got != want {
			t.Errorf("URL.HTMLTarget(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQueryParams(t *testing.T) {
	params := (&SearchEngine{SearchURL: "https://x.com/s?a=1&b=hello%20world&a=3"}).QueryParams()
	want := [][2]string{{"a", "1"}, {"b", "hello world"}, {"a", "3"}}
	if len(params) != len(want) {
		t.Fatalf("params = %v, want %v", params, want)
	}
	for i := range want {
		if params[i] != want[i] {
			t.Errorf("params[%d] = %v, want %v", i, params[i], want[i])
		}
	}
	if p := (&SearchEngine{SearchURL: "https://x.com/s"}).QueryParams(); p != nil {
		t.Errorf("no query: params = %v, want nil", p)
	}
	if p := (&SearchEngine{SearchURL: "://invalid"}).QueryParams(); p != nil {
		t.Errorf("invalid URL: params = %v, want nil", p)
	}
	if p := (&SearchEngine{}).QueryParams(); p != nil {
		t.Errorf("empty URL: params = %v, want nil", p)
	}
}

func TestMenuHasIconTiles(t *testing.T) {
	var nilMenu *Menu
	if nilMenu.HasIconTiles() {
		t.Error("nil menu: HasIconTiles = true, want false")
	}
	if (&Menu{}).HasIconTiles() {
		t.Error("empty menu: HasIconTiles = true, want false")
	}
	noIcons := &Menu{Tiles: []*Tile{{Title: "a"}, {Title: "b"}}}
	if noIcons.HasIconTiles() {
		t.Error("menu without icons: HasIconTiles = true, want false")
	}
	iconInFirst4 := &Menu{Tiles: []*Tile{{Title: "a"}, {Title: "b", Emoji: "x"}, {Title: "c"}, {Title: "d"}}}
	if !iconInFirst4.HasIconTiles() {
		t.Error("emoji at index 1: HasIconTiles = false, want true")
	}
	iconAt4 := &Menu{Tiles: []*Tile{{Title: "a"}, {Title: "b"}, {Title: "c"}, {Title: "d"}, {Title: "e", Logo: "l"}}}
	if iconAt4.HasIconTiles() {
		t.Error("logo at index 4 (beyond the first four): HasIconTiles = true, want false")
	}
}

func TestMenuGridCellWide(t *testing.T) {
	one := &Menu{Tiles: []*Tile{{}}}
	if !one.GridCellWide(0) {
		t.Error("1 tile, index 0: GridCellWide = false, want true (last and even)")
	}
	three := &Menu{Tiles: []*Tile{{}, {}, {}}}
	if three.GridCellWide(0) || three.GridCellWide(1) {
		t.Error("3 tiles: non-last indices must not be wide")
	}
	if !three.GridCellWide(2) {
		t.Error("3 tiles, index 2: GridCellWide = false, want true (last and even)")
	}
	four := &Menu{Tiles: []*Tile{{}, {}, {}, {}}}
	if four.GridCellWide(3) {
		t.Error("4 tiles, index 3: GridCellWide = true, want false (last but odd)")
	}
	five := &Menu{Tiles: []*Tile{{}, {}, {}, {}, {}}}
	if !five.GridCellWide(4) {
		t.Error("5 tiles, index 4: GridCellWide = false, want true (last and even)")
	}
}

func TestTileLogoURL(t *testing.T) {
	cases := map[string]string{
		"grafana":                   "logo/grafana",
		"https://example.com/x.png": "https://example.com/x.png",
		"http://example.com/x.png":  "http://example.com/x.png",
		"my logo":                   "logo/my%20logo",
		"a/b.svg":                   "logo/a%2Fb.svg",
	}
	for logo, want := range cases {
		if got := (&Tile{Logo: logo}).LogoURL(); got != want {
			t.Errorf("LogoURL(%q) = %q, want %q", logo, got, want)
		}
	}
}

func TestAutocompleteParam(t *testing.T) {
	if got := (&SearchEngine{}).AutocompleteParam(); got != "q" {
		t.Errorf("AutocompleteParam() = %q, want q", got)
	}
	if got := (&SearchEngine{AutocompleteParameter: "suggest"}).AutocompleteParam(); got != "suggest" {
		t.Errorf("AutocompleteParam() = %q, want suggest", got)
	}
	// Independent of SearchParam: a custom search_parameter does NOT
	// change the autocomplete default.
	e := &SearchEngine{SearchParameter: "query"}
	if got := e.AutocompleteParam(); got != "q" {
		t.Errorf("AutocompleteParam() with only search_parameter set = %q, want q (independent field)", got)
	}
	if got := e.SearchParam(); got != "query" {
		t.Errorf("SearchParam() = %q, want query (unaffected)", got)
	}
}
