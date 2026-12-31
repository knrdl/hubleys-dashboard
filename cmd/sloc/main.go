// sloc counts source lines of code: every line containing at least one
// non-whitespace character, across all text files under the current
// directory. Whitespace-only lines, test files (*_test.go), hidden
// files and directories (dotfiles), and binary files are skipped;
// comment lines are counted.
//
// Run from the repository root: go run ./cmd/sloc
package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if err := run(".", os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "sloc:", err)
		os.Exit(1)
	}
}

// run counts root and writes the total to w.
func run(root string, w io.Writer) error {
	total, err := countDir(root)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, total); err != nil {
		return err
	}
	return nil
}

// countDir counts non-blank lines in all text files under root,
// skipping test files, hidden files and directories, and binary files.
// The root itself is always scanned, even if its name starts with a dot.
func countDir(root string) (int, error) {
	total := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		n, err := countNonBlank(path)
		if err != nil {
			return err
		}
		total += n
		return nil
	})
	return total, err
}

// countNonBlank returns the number of lines containing at least one
// non-whitespace character. Binary files (containing a NUL byte)
// count as 0.
func countNonBlank(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return 0, nil
	}
	n := 0
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) > 0 {
			n++
		}
	}
	return n, nil
}
