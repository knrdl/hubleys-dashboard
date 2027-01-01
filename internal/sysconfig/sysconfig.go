package sysconfig

import (
	_ "embed"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

//go:embed default.yml
var defaultYAML []byte

// Load reads and parses the sysconfig from the given file path.
// If the file does not exist, the embedded default configuration is written
// to the path first (old app: loadConfig in src/lib/server/sysconfig), so a
// fresh install has a config file to edit, then the default is used.
// Returns an error if the file cannot be created or read, or if the YAML is
// invalid or contains invalid values.
func Load(path string) (*FileSysconfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("reading config file %s: %w", path, err)
		}
		if err := writeDefault(path); err != nil {
			return nil, fmt.Errorf("writing default config file %s: %w", path, err)
		}
		slog.Info("created default config file", "path", path)
		data = defaultYAML
	}
	return Parse(data)
}

// writeDefault persists the embedded default configuration to path,
// creating the parent directory if necessary.
func writeDefault(path string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, defaultYAML, 0644)
}

// LoadDefault returns the embedded default configuration.
func LoadDefault() (*FileSysconfig, error) {
	return Parse(defaultYAML)
}
