package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"hubleys/internal/envconfig"
	"hubleys/internal/health"
)

func TestParseLevel(t *testing.T) {
	tests := []struct {
		in   string
		want slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"warn", slog.LevelWarn},
		{"error", slog.LevelError},
		{"info", slog.LevelInfo},
		{"", slog.LevelInfo},
		{"bogus", slog.LevelInfo},
		{"DEBUG", slog.LevelInfo}, // case-sensitive: unknown values fall back to info
	}
	for _, tt := range tests {
		if got := parseLevel(tt.in); got != tt.want {
			t.Errorf("parseLevel(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestEnsureDirs(t *testing.T) {
	root := t.TempDir()
	envCfg := &envconfig.Config{
		UsersDir: filepath.Join(root, "users"),
		LogosDir: filepath.Join(root, "logos"),
	}

	if err := ensureDirs(envCfg); err != nil {
		t.Fatalf("ensureDirs: %v", err)
	}

	wantDirs := []string{
		filepath.Join(envCfg.UsersDir, "backgrounds"),
		filepath.Join(envCfg.UsersDir, "config"),
		envCfg.LogosDir,
	}
	for _, dir := range wantDirs {
		info, err := os.Stat(dir)
		if err != nil {
			t.Errorf("stat %s: %v", dir, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("%s exists but is not a directory", dir)
		}
	}

	// Idempotent: existing directories are left as they are.
	if err := ensureDirs(envCfg); err != nil {
		t.Errorf("second ensureDirs call: %v", err)
	}
}

// TestEnsureDirs_ThenHealthcheckOK guards the fresh-install restart-loop:
// after ensureDirs on a brand-new data dir, the healthcheck must answer
// 200 (health.Handler requires the logos directory to exist).
func TestEnsureDirs_ThenHealthcheckOK(t *testing.T) {
	root := t.TempDir()
	envCfg := &envconfig.Config{
		UsersDir: filepath.Join(root, "users"),
		LogosDir: filepath.Join(root, "logos"),
	}
	if err := ensureDirs(envCfg); err != nil {
		t.Fatalf("ensureDirs: %v", err)
	}

	h := health.Handler(envCfg.LogosDir, envCfg.UsersDir)
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/healthcheck", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("healthcheck after ensureDirs = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func TestEnsureDirs_Error(t *testing.T) {
	root := t.TempDir()
	// A regular file where a directory component is expected makes
	// MkdirAll fail.
	blocker := filepath.Join(root, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	envCfg := &envconfig.Config{
		UsersDir: filepath.Join(blocker, "users"),
		LogosDir: filepath.Join(root, "logos"),
	}
	if err := ensureDirs(envCfg); err == nil {
		t.Error("ensureDirs with a file in the path: got nil, want error")
	}
}
