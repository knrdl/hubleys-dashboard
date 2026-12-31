package strutil

import "strings"

// SplitOn splits a string on any of the given separator runes and returns
// non-empty trimmed parts.
func SplitOn(s string, seps ...rune) []string {
	if s == "" {
		return nil
	}
	sepStr := string(seps)
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return strings.ContainsRune(sepStr, r)
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
