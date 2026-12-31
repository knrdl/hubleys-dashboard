package sysconfig

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// --- AccessRule: boolean | string | []string ---

// AccessRule represents an allow/deny rule that can be a boolean or a list
// of rule strings. Rules == nil means boolean form (use Bool); Rules != nil
// means list form (use Rules).
//
// The unexported set flag, the post-Parse resolution invariant and the
// fail-closed zero value are standing constraints documented in AGENTS.md
// (Authz section).
type AccessRule struct {
	Bool  bool
	Rules []string
	set   bool
}

func (r *AccessRule) UnmarshalYAML(value *yaml.Node) error {
	r.set = true
	switch value.Kind {
	case yaml.ScalarNode:
		var b bool
		if err := value.Decode(&b); err == nil {
			r.Bool = b
			r.Rules = nil
			return nil
		}
		// Any other scalar is a rule string. yaml.v3 stringifies every
		// scalar (int 5 becomes "5"), so node.Value is already the string.
		// A null scalar never reaches this method: yaml.v3 short-circuits
		// nulls and leaves the rule unset (fail-closed zero value).
		r.Rules = []string{value.Value}
		return nil
	case yaml.SequenceNode:
		var list []string
		if err := value.Decode(&list); err != nil {
			return fmt.Errorf("access rule: expected list of strings: %w", err)
		}
		r.Rules = list
		return nil
	default:
		return fmt.Errorf("access rule: unexpected YAML node kind %d", value.Kind)
	}
}

// --- URL: string | {value, target} ---

// URL represents a tile URL that can be a plain string or an object with
// value and target fields.
type URL struct {
	Value  string
	Target string // "new-tab", "same-tab", "_self", "_blank", "_parent", "_top"
}

func (u *URL) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		// yaml.v3 stringifies any scalar, so node.Value is the string
		u.Value = value.Value
		return nil
	}
	var raw struct {
		Value  string `yaml:"value"`
		Target string `yaml:"target"`
	}
	if err := value.Decode(&raw); err != nil {
		return fmt.Errorf("url: expected string or {value, target}: %w", err)
	}
	u.Value = raw.Value
	u.Target = raw.Target
	return nil
}

// --- Tile (recursive) ---

type Tile struct {
	Title    string     `yaml:"title"`
	Subtitle string     `yaml:"subtitle,omitempty"`
	URL      *URL       `yaml:"url,omitempty"`
	Logo     string     `yaml:"logo,omitempty"`
	Emoji    string     `yaml:"emoji,omitempty"`
	OnlyIcon bool       `yaml:"only_icon,omitempty"`
	Menu     *Menu      `yaml:"menu,omitempty"`
	Allow    AccessRule `yaml:"allow,omitempty"`
	Deny     AccessRule `yaml:"deny,omitempty"`
}

type Menu struct {
	Title    string     `yaml:"title,omitempty"`
	Subtitle string     `yaml:"subtitle,omitempty"`
	Tiles    []*Tile    `yaml:"tiles"`
	Allow    AccessRule `yaml:"allow,omitempty"`
	Deny     AccessRule `yaml:"deny,omitempty"`
}

func (m *Menu) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.SequenceNode {
		var tiles []*Tile
		if err := value.Decode(&tiles); err != nil {
			return err
		}
		m.Tiles = tiles
		return nil
	}
	type plain Menu
	var p plain
	if err := value.Decode(&p); err != nil {
		return err
	}
	*m = Menu(p)
	return nil
}

// --- Section ---

type Section struct {
	Title    string     `yaml:"title,omitempty"`
	Subtitle string     `yaml:"subtitle,omitempty"`
	Tiles    []*Tile    `yaml:"tiles"`
	Allow    AccessRule `yaml:"allow,omitempty"`
	Deny     AccessRule `yaml:"deny,omitempty"`
}

// --- SearchEngine ---

type SearchEngine struct {
	Title           string `yaml:"title"`
	SearchURL       string `yaml:"search_url"`
	SearchParameter string `yaml:"search_parameter,omitempty"`
	AutocompleteURL string `yaml:"autocomplete_url,omitempty"`
	// AutocompleteParameter is the parameter name sent to the autocomplete
	// endpoint — independent of SearchParameter (user decision: an engine's
	// autocomplete endpoint may expect a different name than its search
	// endpoint). Empty means the default "q" (see AutocompleteParam).
	AutocompleteParameter string     `yaml:"autocomplete_parameter,omitempty"`
	FilterDashboard       bool       `yaml:"filter_dashboard,omitempty"`
	Target                string     `yaml:"target,omitempty"`
	Allow                 AccessRule `yaml:"allow,omitempty"`
	Deny                  AccessRule `yaml:"deny,omitempty"`
}

// --- Calendar ---

type Calendar struct {
	URL   string     `yaml:"url"`
	Allow AccessRule `yaml:"allow,omitempty"`
	Deny  AccessRule `yaml:"deny,omitempty"`
}

// --- Message ---

type Message struct {
	HTML  string     `yaml:"html"`
	Allow AccessRule `yaml:"allow,omitempty"`
	Deny  AccessRule `yaml:"deny,omitempty"`
}

// --- FileSysconfig ---

type FileSysconfig struct {
	Sections      []*Section      `yaml:"sections"`
	SearchEngines []*SearchEngine `yaml:"search_engines"`
	Calendars     []*Calendar     `yaml:"calendars"`
	Messages      []*Message      `yaml:"messages"`
	Tiles         []*Tile         `yaml:"tiles"` // backwards compatibility
}
