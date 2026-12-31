package sysconfig

import (
	_ "embed"
	"fmt"
	"os"
)

//go:embed default.yml
var defaultYAML []byte

// Load reads and parses the sysconfig from the given file path.
// If the file does not exist, the embedded default configuration is used.
// Returns an error if the YAML is invalid or contains invalid values.
func Load(path string) (*FileSysconfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			data = defaultYAML
		} else {
			return nil, fmt.Errorf("reading config file %s: %w", path, err)
		}
	}
	return Parse(data)
}

// LoadDefault returns the embedded default configuration.
func LoadDefault() (*FileSysconfig, error) {
	return Parse(defaultYAML)
}
