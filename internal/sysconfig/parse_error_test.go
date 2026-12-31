package sysconfig

import (
	"strings"
	"testing"
)

// Error tests that complement sysconfig_test.go: deny-rule validation on
// every config type, custom UnmarshalYAML decode failures (pinned by
// message, not just non-nil), the full error wrap chain, and null rules.
// The allow-rule and missing-field error tests live in sysconfig_test.go.

func TestParse_DenyRuleValidation(t *testing.T) {
	// An invalid deny rule must fail validation on every type that has one.
	// Runtime consequence otherwise: the rule parses, then silently never
	// matches (authz rejects malformed rules), i.e. the denial is dropped.
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{
			"search engine",
			"search_engines:\n  - title: E\n    search_url: https://x.example.com/\n    deny: \"nope\"\n",
			`search_engines[0]: search engine "E": deny: invalid rule "nope"`,
		},
		{
			"calendar",
			"calendars:\n  - url: https://x.example.com/c.ics\n    deny: \"nope\"\n",
			`calendars[0]: calendar "https://x.example.com/c.ics": deny: invalid rule "nope"`,
		},
		{
			"message",
			"messages:\n  - html: <p>x</p>\n    deny: \"nope\"\n",
			`messages[0]: message: deny: invalid rule "nope"`,
		},
		{
			"section",
			"sections:\n  - title: S\n    deny: \"nope\"\n    tiles:\n      - title: T\n        url: https://x.example.com/\n",
			`sections[0]: section "S": deny: invalid rule "nope"`,
		},
		{
			"tile",
			"sections:\n  - title: S\n    tiles:\n      - title: T\n        url: https://x.example.com/\n        deny: \"nope\"\n",
			`sections[0]: section "S" tile[0]: tile "T": deny: invalid rule "nope"`,
		},
		{
			"menu",
			"sections:\n  - title: S\n    tiles:\n      - title: T\n        menu:\n          title: M\n          deny: \"nope\"\n          tiles:\n            - title: U\n              url: https://x.example.com/\n",
			`sections[0]: section "S" tile[0]: tile "T" menu: menu "M": deny: invalid rule "nope"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.yaml))
			if err == nil {
				t.Fatalf("Parse succeeded, want error containing %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want substring %q", err.Error(), tt.want)
			}
		})
	}
}

func TestParse_ErrorWrapChain(t *testing.T) {
	// The full wrap chain must name every level: file index, section,
	// tile, menu, inner tile, and the leaf error.
	yaml := "sections:\n  - title: Outer\n    tiles:\n      - title: T\n        menu:\n          title: M\n          tiles:\n            - title: \"\"\n"
	want := `validation: sections[0]: section "Outer" tile[0]: tile "T" menu: menu "M" tile[0]: missing required field: title`
	_, err := Parse([]byte(yaml))
	if err == nil {
		t.Fatal("Parse succeeded, want error")
	}
	if err.Error() != want {
		t.Errorf("error = %q, want exactly %q", err.Error(), want)
	}
}

func TestParse_SearchEngineInvalidTarget(t *testing.T) {
	// sysconfig_test.go covers tile targets; the engine target has its own
	// validate call.
	_, err := Parse([]byte("search_engines:\n  - title: E\n    search_url: https://x.example.com/\n    target: sideways\n"))
	if err == nil {
		t.Fatal("Parse succeeded, want error")
	}
	if !strings.Contains(err.Error(), `search engine "E": invalid target "sideways"`) {
		t.Errorf("error = %q", err.Error())
	}
}

func TestAccessRuleUnmarshalErrors(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want []string
	}{
		{"mapping node", "allow: {a: b}", []string{"unexpected YAML node kind"}},
		{"nested sequence", "allow: [[1]]", []string{"expected list of strings", "cannot unmarshal"}},
		// yaml.v3 stringifies int scalars, so `allow: 5` becomes the rule
		// string "5" and fails later in validateRuleString, not in decoding
		{"scalar int", "allow: 5", []string{`invalid rule "5"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte("messages:\n  - html: <p>x</p>\n    " + tt.yaml + "\n"))
			if err == nil {
				t.Fatalf("Parse succeeded, want error containing %v", tt.want)
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error = %q, want substring %q", err.Error(), w)
				}
			}
		})
	}
}

func TestURLUnmarshalDecodeError(t *testing.T) {
	// url object whose value is not a string: the decode itself fails
	// (pinned by "cannot unmarshal"), not the later field validation
	_, err := Parse([]byte("sections:\n  - title: S\n    tiles:\n      - title: T\n        url:\n          value: [1]\n"))
	if err == nil {
		t.Fatal("Parse succeeded, want decode error")
	}
	for _, want := range []string{"expected string or {value, target}", "cannot unmarshal"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want substring %q", err.Error(), want)
		}
	}
}

func TestMenuUnmarshalDecodeErrors(t *testing.T) {
	// Both menu forms must fail in decoding ("cannot unmarshal"), not via
	// the empty-menu validation — otherwise a swallowed decode error
	// would still produce an error and these tests could not tell.
	tests := []struct {
		name string
		menu string
	}{
		{"sequence of ints", "menu: [1, 2]"},
		{"mapping with non-list tiles", "menu:\n          tiles: 5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte("sections:\n  - title: S\n    tiles:\n      - title: T\n        " + tt.menu + "\n"))
			if err == nil {
				t.Fatal("Parse succeeded, want decode error")
			}
			if !strings.Contains(err.Error(), "cannot unmarshal") {
				t.Errorf("error = %q, want a decode error (cannot unmarshal), not a validation error", err.Error())
			}
		})
	}
}

func TestParse_NullRuleStaysUnset(t *testing.T) {
	// yaml.v3 short-circuits null scalars: UnmarshalYAML is never called,
	// the rule stays at its zero value and fails closed (authz treats an
	// unset rule as deny-all for allow / no-match for deny). Parse must
	// succeed — a null rule is an absent rule, not an error.
	c, err := Parse([]byte("messages:\n  - html: <p>x</p>\n    allow: null\n    deny: null\n"))
	if err != nil {
		t.Fatalf("Parse with null rules: %v", err)
	}
	rule := c.Messages[0].Allow
	if rule.Bool || rule.Rules != nil {
		t.Errorf("null allow = %+v, want zero value (unset)", rule)
	}
	deny := c.Messages[0].Deny
	if deny.Bool || deny.Rules != nil {
		t.Errorf("null deny = %+v, want zero value (unset)", deny)
	}
}
