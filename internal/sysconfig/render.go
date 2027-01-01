package sysconfig

import (
	"net/url"
	"strings"
)

// This file holds the derived values the dashboard templates need from the
// config types. They are methods rather than global template funcs so they
// are only callable from templates that actually receive these types — the
// dashboard — instead of polluting every template's function namespace.

// SearchParam returns the effective search parameter name, defaulting to
// "q" when unset.
func (e *SearchEngine) SearchParam() string {
	if e.SearchParameter == "" {
		return "q"
	}
	return e.SearchParameter
}

// AutocompleteParam returns the effective autocomplete parameter name,
// independent of SearchParam (user decision: a separate AutocompleteParameter
// field, default "q") — an engine's autocomplete endpoint may expect a
// different parameter than its search endpoint.
func (e *SearchEngine) AutocompleteParam() string {
	if e.AutocompleteParameter == "" {
		return "q"
	}
	return e.AutocompleteParameter
}

// htmlTarget maps a configured target to an HTML target attribute value:
// empty defaults to "new-tab", and the friendly names map to _blank/_self
// (old app: the replace chain in Tile.svelte and search/Widget.svelte).
// Raw HTML targets (_self, _blank, _parent, _top) pass through unchanged.
func htmlTarget(target string) string {
	if target == "" {
		target = "new-tab"
	}
	target = strings.ReplaceAll(target, "new-tab", "_blank")
	return strings.ReplaceAll(target, "same-tab", "_self")
}

// HTMLTarget maps the configured target to an HTML form target.
func (e *SearchEngine) HTMLTarget() string {
	return htmlTarget(e.Target)
}

// HTMLTarget maps the tile URL's configured target to an HTML link target
// (old app: Tile.svelte's replace chain — a raw "same-tab" would open a
// named window instead of the same tab).
func (u *URL) HTMLTarget() string {
	return htmlTarget(u.Target)
}

// QueryParams extracts the query params of the search URL in order,
// preserving duplicates. The dashboard renders them as hidden inputs so a
// GET form submission preserves the action URL's query string.
func (e *SearchEngine) QueryParams() [][2]string {
	u, err := url.Parse(e.SearchURL)
	if err != nil || u.RawQuery == "" {
		return nil
	}
	var params [][2]string
	for _, pair := range strings.Split(u.RawQuery, "&") {
		kv := strings.SplitN(pair, "=", 2)
		k, errK := url.QueryUnescape(kv[0])
		v := ""
		var errV error
		if len(kv) == 2 {
			v, errV = url.QueryUnescape(kv[1])
		}
		if errK != nil || errV != nil {
			continue
		}
		params = append(params, [2]string{k, v})
	}
	return params
}

// HasIconTiles reports whether any of the first four menu tiles has a logo
// or emoji. The old app Tile.svelte shows a grid of sub-tile icons for menu
// tiles in that case, and a folder icon otherwise.
func (m *Menu) HasIconTiles() bool {
	if m == nil {
		return false
	}
	for i, t := range m.Tiles {
		if i >= 4 {
			break
		}
		if t.Logo != "" || t.Emoji != "" {
			return true
		}
	}
	return false
}

// GridCellWide reports whether the sub-tile icon cell at index i spans two
// columns in the menu tile icon grid — the last cell spans two columns when
// its index is even, keeping odd tile counts centered.
func (m *Menu) GridCellWide(i int) bool {
	return i == len(m.Tiles)-1 && i%2 == 0
}

// LogoURL resolves a tile's logo to an img src: absolute http(s) URLs are
// used as-is, anything else is served through the logo route.
func (t *Tile) LogoURL() string {
	if strings.HasPrefix(t.Logo, "http://") || strings.HasPrefix(t.Logo, "https://") {
		return t.Logo
	}
	return "logo/" + url.PathEscape(t.Logo)
}
