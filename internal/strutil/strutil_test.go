package strutil

import "testing"

func TestSplitOn(t *testing.T) {
	tests := []struct {
		name  string
		input string
		seps  []rune
		want  []string
	}{
		{"empty", "", []rune{',', ';', ':', '|'}, nil},
		{"single", "foo", []rune{',', ';', ':', '|'}, []string{"foo"}},
		{"comma", "a,b,c", []rune{',', ';', ':', '|'}, []string{"a", "b", "c"}},
		{"semicolon", "a;b;c", []rune{',', ';', ':', '|'}, []string{"a", "b", "c"}},
		{"pipe", "a|b|c", []rune{',', ';', ':', '|'}, []string{"a", "b", "c"}},
		{"colon", "a:b:c", []rune{',', ';', ':', '|'}, []string{"a", "b", "c"}},
		{"mixed", "a,b;c|d:e", []rune{',', ';', ':', '|'}, []string{"a", "b", "c", "d", "e"}},
		{"whitespace", "  a  ,  b  ,  c  ", []rune{',', ';', ':', '|'}, []string{"a", "b", "c"}},
		{"empty parts", "a,,b,", []rune{',', ';', ':', '|'}, []string{"a", "b"}},
		{"only separators", ",,;;||", []rune{',', ';', ':', '|'}, nil},
		{"no colon sep", "user:alice,group:admins", []rune{',', ';', '|'}, []string{"user:alice", "group:admins"}},
		{"colon sep", "alice:bob:charlie", []rune{',', ';', ':', '|'}, []string{"alice", "bob", "charlie"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SplitOn(tt.input, tt.seps...)
			if len(got) != len(tt.want) {
				t.Fatalf("SplitOn(%q, %v) = %v, want %v", tt.input, tt.seps, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("SplitOn(%q, %v)[%d] = %q, want %q", tt.input, tt.seps, i, got[i], tt.want[i])
				}
			}
		})
	}
}
