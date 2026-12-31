//go:build ignore

// bundle_js.go minifies the JS sources in js/ into static/js/ with a
// .min.js suffix. Algorithm: stripJSDoc first drops full-line /** */ JSDoc
// comments. Then each remaining line is trimmed; blank
// lines and full-line // comments are dropped; the rest are joined with
// a single space — except that a newline is kept after any line still
// containing "//", so an inline comment or a "//" inside a string/regex
// literal cannot swallow the following code into a comment. Inline //
// comments are not stripped. ASI safety was verified by inspection only
// (there is no JS runtime here) — re-verify by inspection when changing
// the algorithm or adding ASI-reliant JS.
//
// Build-time tool, run via go generate.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	jsSourceDir = "js"
	jsOutDir    = "static/js"
)

// stripJSDoc drops full-line /** */ doc comments: a line whose trimmed
// form starts with "/**" opens a block that is skipped through the first
// line whose trimmed form ends with "*/"; a one-line doc comment is dropped
// whole. Anything else — including a plain /* */ block, forbidden in
// sources by TestNoBlockComments — is copied through unchanged.
// Line-based stripping is safe because the source style guarantees a
// comment marker never shares a line with code (TestNoInlineComments) and
// JS string/regex literals cannot span lines.
func stripJSDoc(input string) string {
	var sb strings.Builder
	sb.Grow(len(input))
	inBlock := false
	for _, line := range strings.Split(input, "\n") {
		trimmed := strings.TrimSpace(line)
		if inBlock {
			if strings.HasSuffix(trimmed, "*/") {
				inBlock = false
			}
			continue
		}
		if strings.HasPrefix(trimmed, "/**") {
			if !strings.HasSuffix(trimmed, "*/") {
				inBlock = true
			}
			continue
		}
		sb.WriteString(line)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// minifyJS strips full-line /** */ doc comments (stripJSDoc), then joins lines
// with a single space and removes full-line // comments (see header). A
// newline is kept after any remaining line containing "//" so inline
// comments still terminate.
func minifyJS(input string) string {
	input = stripJSDoc(input)
	var sb strings.Builder
	for _, line := range strings.Split(input, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		sb.WriteString(trimmed)
		if strings.Contains(trimmed, "//") {
			sb.WriteByte('\n')
		} else {
			sb.WriteByte(' ')
		}
	}
	return strings.TrimSpace(sb.String())
}

func main() {
	entries, err := os.ReadDir(jsSourceDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bundle-js: cannot read %s: %v\n", jsSourceDir, err)
		os.Exit(1)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".js") {
			continue
		}
		names = append(names, entry.Name())
	}
	slices.Sort(names)
	if len(names) == 0 {
		fmt.Fprintf(os.Stderr, "bundle-js: no .js sources in %s\n", jsSourceDir)
		os.Exit(1)
	}
	if err := os.MkdirAll(jsOutDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "bundle-js: cannot create %s: %v\n", jsOutDir, err)
		os.Exit(1)
	}

	originalTotal, minifiedTotal := 0, 0
	produced := make(map[string]bool, len(names))
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(jsSourceDir, name))
		if err != nil {
			fmt.Fprintf(os.Stderr, "bundle-js: cannot read %s: %v\n", name, err)
			os.Exit(1)
		}
		originalTotal += len(data)
		minified := minifyJS(string(data))
		outName := strings.TrimSuffix(name, ".js") + ".min.js"
		produced[outName] = true
		out := filepath.Join(jsOutDir, outName)
		if err := os.WriteFile(out, []byte(minified), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "bundle-js: cannot write %s: %v\n", out, err)
			os.Exit(1)
		}
		minifiedTotal += len(minified)
		fmt.Printf("  %s: %d → %d bytes\n", out, len(data), len(minified))
	}

	stale, _ := filepath.Glob(filepath.Join(jsOutDir, "*.js"))
	for _, f := range stale {
		if !produced[filepath.Base(f)] {
			os.Remove(f)
			fmt.Printf("  - removed stale %s\n", f)
		}
	}

	fmt.Printf("minified %d js files (%d → %d bytes, %.0f%% reduction)\n",
		len(names), originalTotal, minifiedTotal,
		(1-float64(minifiedTotal)/float64(originalTotal))*100)
}
