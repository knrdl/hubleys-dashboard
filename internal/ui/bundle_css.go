//go:build ignore

// bundle_css.go minifies the CSS sources in css/ into the fixed-name
// .min.css group files in static/css/ listed in the groups map below.
// Build-time tool, run via go generate.
package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// minifySteps are applied to the source in order: strip comments,
// collapse whitespace, then drop whitespace around structural
// characters and just inside parens.
var minifySteps = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`(?s)/\*.*?\*/`), ""},
	{regexp.MustCompile(`\s+`), " "},
	{regexp.MustCompile(`\s*([{}:;,>])\s*`), "$1"},
	{regexp.MustCompile(`\(\s+`), "("},
	{regexp.MustCompile(`\s+\)`), ")"},
}

// groups maps each output file (in static/css/) to its source files (in
// css/). Keep in sync with cssBundleNames in ui_test.go and the <link>
// lines in the page templates.
var groups = map[string][]string{
	"common.min.css":    {"base.css", "layout.css", "header-widgets.css", "background.css"},
	"dashboard.min.css": {"dashboard.css", "dashboard-tiles.css", "dashboard-messages.css", "dashboard-menu-popup.css"},
	"clock.min.css":     {"clock-shared.css", "clock.css"},
	"stopwatch.min.css": {"clock-shared.css", "stopwatch.css"},
	"timer.min.css":     {"clock-shared.css", "timer.css"},
	"weather.min.css":   {"weather.css"},
	"calendar.min.css":  {"calendar.css"},
	"settings.min.css":  {"settings.css"},
	"error.min.css":     {"error.css"},
}

const (
	sourceDir = "css"
	outDir    = "static/css"
)

func minifyCSS(input string) string {
	s := input
	for _, step := range minifySteps {
		s = step.re.ReplaceAllString(s, step.repl)
	}
	return strings.TrimSpace(strings.ReplaceAll(s, ";}", "}"))
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "bundle-css: "+format+"\n", args...)
	os.Exit(1)
}

func main() {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		fatalf("cannot read %s: %v", sourceDir, err)
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		fatalf("cannot create %s: %v", outDir, err)
	}

	// A source may feed several groups on purpose (clock-shared.css feeds
	// all three clock page bundles), but never twice within one group.
	// Every source must belong to at least one group or it would silently
	// drop from the output.
	grouped := map[string]bool{}
	for out, sources := range groups {
		seen := map[string]bool{}
		for _, src := range sources {
			if seen[src] {
				fatalf("%s is listed twice in %s", src, out)
			}
			seen[src] = true
			grouped[src] = true
		}
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".css") {
			continue
		}
		if !grouped[entry.Name()] {
			fatalf("%s is not in any group — add it to groups in bundle_css.go", entry.Name())
		}
	}

	originalTotal, bundledTotal := 0, 0
	for _, out := range slices.Sorted(maps.Keys(groups)) {
		var buf bytes.Buffer
		for _, src := range groups[out] {
			data, err := os.ReadFile(filepath.Join(sourceDir, src))
			if err != nil {
				fatalf("cannot read %s: %v", src, err)
			}
			originalTotal += len(data)
			minified := minifyCSS(string(data))
			buf.WriteString(minified)
			fmt.Printf("  + %s -> %s (%d → %d bytes)\n", src, out, len(data), len(minified))
		}
		cssPath := filepath.Join(outDir, out)
		if err := os.WriteFile(cssPath, buf.Bytes(), 0644); err != nil {
			fatalf("cannot write %s: %v", cssPath, err)
		}
		bundledTotal += buf.Len()
		fmt.Printf("  = %s (%d bytes)\n", cssPath, buf.Len())
	}

	stale, _ := filepath.Glob(filepath.Join(outDir, "*.css"))
	for _, f := range stale {
		if _, ok := groups[filepath.Base(f)]; !ok {
			os.Remove(f)
			fmt.Printf("  - removed stale %s\n", f)
		}
	}

	fmt.Printf("bundled %d CSS files (%d → %d bytes, %.0f%% reduction)\n",
		len(groups), originalTotal, bundledTotal,
		(1-float64(bundledTotal)/float64(originalTotal))*100)
}
