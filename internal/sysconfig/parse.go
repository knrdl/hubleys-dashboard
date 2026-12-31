package sysconfig

import (
	"fmt"
	"log/slog"
	"strings"

	"gopkg.in/yaml.v3"
)

// Parse validates and parses a YAML config string into a FileSysconfig.
// Returns an error for any invalid value — syntax errors, invalid rules,
// missing required fields, or invalid enum values.
// This function is used both at startup and for config reload.
func Parse(data []byte) (*FileSysconfig, error) {
	var c FileSysconfig
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parsing YAML: %w", err)
	}
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	c.sanitize()
	return &c, nil
}

func (c *FileSysconfig) validate() error {
	for i, e := range c.SearchEngines {
		if err := e.validate(); err != nil {
			return fmt.Errorf("search_engines[%d]: %w", i, err)
		}
	}
	for i, cal := range c.Calendars {
		if err := cal.validate(); err != nil {
			return fmt.Errorf("calendars[%d]: %w", i, err)
		}
	}
	for i, msg := range c.Messages {
		if err := msg.validate(); err != nil {
			return fmt.Errorf("messages[%d]: %w", i, err)
		}
	}
	for i, section := range c.Sections {
		if err := section.validate(); err != nil {
			return fmt.Errorf("sections[%d]: %w", i, err)
		}
	}
	for i, tile := range c.Tiles {
		if err := tile.validate(); err != nil {
			return fmt.Errorf("tiles[%d]: %w", i, err)
		}
	}
	return nil
}

// --- Validation methods ---

func (e *SearchEngine) validate() error {
	if e.Title == "" {
		return fmt.Errorf("missing required field: title")
	}
	if e.FilterDashboard {
		if e.SearchURL != "" {
			return fmt.Errorf("search engine %q: search_url must be empty when filter_dashboard is true", e.Title)
		}
		if e.AutocompleteURL != "" {
			return fmt.Errorf("search engine %q: autocomplete_url must be empty when filter_dashboard is true", e.Title)
		}
	} else {
		if e.SearchURL == "" {
			return fmt.Errorf("search engine %q: missing search_url (required unless filter_dashboard is true)", e.Title)
		}
	}
	if err := validateTarget(e.Target); err != nil {
		return fmt.Errorf("search engine %q: %w", e.Title, err)
	}
	if err := validateAccessRule(e.Allow, "allow"); err != nil {
		return fmt.Errorf("search engine %q: %w", e.Title, err)
	}
	if err := validateAccessRule(e.Deny, "deny"); err != nil {
		return fmt.Errorf("search engine %q: %w", e.Title, err)
	}
	return nil
}

func (cal *Calendar) validate() error {
	if cal.URL == "" {
		return fmt.Errorf("missing required field: url")
	}
	if err := validateAccessRule(cal.Allow, "allow"); err != nil {
		return fmt.Errorf("calendar %q: %w", cal.URL, err)
	}
	if err := validateAccessRule(cal.Deny, "deny"); err != nil {
		return fmt.Errorf("calendar %q: %w", cal.URL, err)
	}
	return nil
}

func (m *Message) validate() error {
	if m.HTML == "" {
		return fmt.Errorf("missing required field: html")
	}
	if err := validateAccessRule(m.Allow, "allow"); err != nil {
		return fmt.Errorf("message: %w", err)
	}
	if err := validateAccessRule(m.Deny, "deny"); err != nil {
		return fmt.Errorf("message: %w", err)
	}
	return nil
}

func (s *Section) validate() error {
	if err := validateAccessRule(s.Allow, "allow"); err != nil {
		return fmt.Errorf("section %q: %w", s.Title, err)
	}
	if err := validateAccessRule(s.Deny, "deny"); err != nil {
		return fmt.Errorf("section %q: %w", s.Title, err)
	}
	for i, tile := range s.Tiles {
		if err := tile.validate(); err != nil {
			return fmt.Errorf("section %q tile[%d]: %w", s.Title, i, err)
		}
	}
	return nil
}

func (t *Tile) validate() error {
	if t.Title == "" {
		return fmt.Errorf("missing required field: title")
	}
	if t.URL == nil && t.Menu == nil {
		return fmt.Errorf("tile %q: must have either url or menu", t.Title)
	}
	if t.URL != nil {
		if t.URL.Value == "" {
			return fmt.Errorf("tile %q: url.value is empty", t.Title)
		}
		if err := validateTarget(t.URL.Target); err != nil {
			return fmt.Errorf("tile %q: %w", t.Title, err)
		}
	}
	if err := validateAccessRule(t.Allow, "allow"); err != nil {
		return fmt.Errorf("tile %q: %w", t.Title, err)
	}
	if err := validateAccessRule(t.Deny, "deny"); err != nil {
		return fmt.Errorf("tile %q: %w", t.Title, err)
	}
	if t.Menu != nil {
		if err := t.Menu.validate(); err != nil {
			return fmt.Errorf("tile %q menu: %w", t.Title, err)
		}
	}
	return nil
}

func (m *Menu) validate() error {
	if len(m.Tiles) == 0 {
		return fmt.Errorf("menu %q: must have at least one tile", m.Title)
	}
	if err := validateAccessRule(m.Allow, "allow"); err != nil {
		return fmt.Errorf("menu %q: %w", m.Title, err)
	}
	if err := validateAccessRule(m.Deny, "deny"); err != nil {
		return fmt.Errorf("menu %q: %w", m.Title, err)
	}
	for i, tile := range m.Tiles {
		if err := tile.validate(); err != nil {
			return fmt.Errorf("menu %q tile[%d]: %w", m.Title, i, err)
		}
	}
	return nil
}

// --- Validation helpers ---

var validTargets = map[string]bool{
	"":         true,
	"new-tab":  true,
	"same-tab": true,
	"_self":    true,
	"_blank":   true,
	"_parent":  true,
	"_top":     true,
}

func validateTarget(target string) error {
	if !validTargets[target] {
		return fmt.Errorf("invalid target %q: must be one of new-tab, same-tab, _self, _blank, _parent, _top", target)
	}
	return nil
}

var validRulePrefixes = []string{"user:", "username:", "group:", "email:", "mail:"}

func validateAccessRule(rule AccessRule, field string) error {
	if rule.Rules != nil {
		for _, r := range rule.Rules {
			if err := validateRuleString(r); err != nil {
				return fmt.Errorf("%s: %w", field, err)
			}
		}
	}
	return nil
}

func validateRuleString(r string) error {
	for _, prefix := range validRulePrefixes {
		if strings.HasPrefix(r, prefix) {
			if len(r) == len(prefix) {
				return fmt.Errorf("invalid rule %q: empty value after %q", r, prefix)
			}
			return nil
		}
	}
	return fmt.Errorf("invalid rule %q: must start with one of %s", r, strings.Join(validRulePrefixes, ", "))
}

// --- Sanitization (only called after validation passes) ---

func (c *FileSysconfig) sanitize() {
	if c.Sections == nil {
		c.Sections = []*Section{}
	}
	if c.SearchEngines == nil {
		c.SearchEngines = []*SearchEngine{}
	}
	if c.Calendars == nil {
		c.Calendars = []*Calendar{}
	}
	if c.Messages == nil {
		c.Messages = []*Message{}
	}

	// Backwards compatibility: top-level tiles become a prepended section;
	// tiles without an allow rule never show up.
	if len(c.Tiles) > 0 {
		for _, tile := range c.Tiles {
			if !tile.Allow.set {
				slog.Warn("tile has no allow attribute and will never show up", "tile", tile.Title)
				tile.Allow = AccessRule{Bool: false, set: true}
			}
		}
		section := &Section{
			Tiles: c.Tiles,
			Allow: AccessRule{Bool: true, set: true},
			Deny:  AccessRule{Bool: false, set: true},
		}
		c.Sections = append([]*Section{section}, c.Sections...)
		c.Tiles = nil
	}

	for _, e := range c.SearchEngines {
		if !e.Allow.set {
			slog.Warn("search engine has no allow attribute and will never show up", "engine", e.Title)
		}
		defaultAccess(&e.Allow, &e.Deny, false)
	}
	for _, cal := range c.Calendars {
		if !cal.Allow.set {
			slog.Warn("calendar has no allow attribute and will never show up", "calendar", cal.URL)
		}
		defaultAccess(&cal.Allow, &cal.Deny, false)
	}
	for _, msg := range c.Messages {
		if !msg.Allow.set {
			slog.Warn("message has no allow attribute and will never show up", "html", msg.HTML)
		}
		defaultAccess(&msg.Allow, &msg.Deny, false)
	}

	for _, section := range c.Sections {
		if section.Tiles == nil {
			section.Tiles = []*Tile{}
		}
		if !section.Allow.set {
			section.Allow = AccessRule{Bool: true, set: true}
			for _, tile := range section.Tiles {
				if !tile.Allow.set {
					slog.Warn("tile has no allow attribute and will never show up (add allow to the tile or its section)",
						"tile", tile.Title, "section", section.Title)
					tile.Allow = AccessRule{Bool: false, set: true}
				}
			}
		}
		if !section.Deny.set {
			section.Deny = AccessRule{Bool: false, set: true}
		}
		for _, tile := range section.Tiles {
			sanitizeTile(tile)
		}
	}
}

func sanitizeTile(tile *Tile) {
	// Tiles and menus default to allow=true, deny=false — except where the
	// loops above already decided otherwise (direct tiles of allow-less
	// sections, top-level compat tiles).
	defaultAccess(&tile.Allow, &tile.Deny, true)
	if tile.Menu != nil {
		if tile.Menu.Title == "" {
			tile.Menu.Title = tile.Title
		}
		defaultAccess(&tile.Menu.Allow, &tile.Menu.Deny, true)
		for _, t := range tile.Menu.Tiles {
			sanitizeTile(t)
		}
	}
}

func defaultAccess(allow, deny *AccessRule, defaultAllow bool) {
	if !allow.set {
		*allow = AccessRule{Bool: defaultAllow, set: true}
	}
	if !deny.set {
		*deny = AccessRule{Bool: false, set: true}
	}
}
