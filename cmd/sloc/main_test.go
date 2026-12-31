package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCountNonBlank(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		content string
		want    int
	}{
		{"blank and whitespace-only lines skipped", "a\n\n  \n\t\nb\n", 2},
		{"comments counted", "// comment\na := 1\n", 2},
		{"no trailing newline", "a\nb", 2},
		{"empty file", "", 0},
		{"whitespace only", "  \n\t\n", 0},
		{"crlf line endings", "a\r\n\r\nb\r\n", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, "f.txt")
			writeFile(t, p, tc.content)
			got, err := countNonBlank(p)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("countNonBlank = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestCountNonBlank_Binary(t *testing.T) {
	p := filepath.Join(t.TempDir(), "img.png")
	if err := os.WriteFile(p, []byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0x0a}, 0644); err != nil {
		t.Fatal(err)
	}
	got, err := countNonBlank(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 0 {
		t.Errorf("countNonBlank(binary) = %d, want 0", got)
	}
}

func TestCountDir_SkipsHiddenTestFilesAndBinaries(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n\n// comment\nfunc main() {}\n")
	writeFile(t, filepath.Join(dir, "main_test.go"), "package main\n\nfunc TestX(t *testing.T) {}\n")
	writeFile(t, filepath.Join(dir, "sub", "a.go"), "package a\n")
	writeFile(t, filepath.Join(dir, ".env"), "SECRET=1\n")
	writeFile(t, filepath.Join(dir, ".git", "config"), "x\ny\n")
	writeFile(t, filepath.Join(dir, ".hidden", "secret.go"), "package hidden\n")
	if err := os.WriteFile(filepath.Join(dir, "img.png"), []byte{0x00, 0x01}, 0644); err != nil {
		t.Fatal(err)
	}

	got, err := countDir(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// main.go: 3 non-blank lines (package, comment, func), sub/a.go: 1.
	if got != 4 {
		t.Errorf("countDir = %d, want 4", got)
	}
}

func TestCountDir_HiddenRootStillScanned(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".hidden")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")

	got, err := countDir(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 1 {
		t.Errorf("countDir(hidden root) = %d, want 1", got)
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n\n// comment\n")
	var buf bytes.Buffer
	if err := run(dir, &buf); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != "2" {
		t.Errorf("run output = %q, want 2", got)
	}
}

func TestRun_Error(t *testing.T) {
	var buf bytes.Buffer
	if err := run(filepath.Join(t.TempDir(), "missing"), &buf); err == nil {
		t.Fatal("expected error for missing root, got nil")
	}
}
