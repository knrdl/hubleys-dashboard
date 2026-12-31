package userconfig

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed default.json
var defaultJSON []byte

// Server manages per-user configuration with in-memory caching
// and file-based persistence.
type Server struct {
	usersDir      string
	defaultConfig *UserConfig

	mu    sync.RWMutex
	cache map[string]*UserConfig
}

// NewServer creates a userconfig server rooted at the given users directory.
// It loads the embedded default config and ensures the users/config
// subdirectory exists.
func NewServer(usersDir string) (*Server, error) {
	defaultCfg, err := loadDefault()
	if err != nil {
		return nil, fmt.Errorf("loading default user config: %w", err)
	}

	s := &Server{
		usersDir:      usersDir,
		defaultConfig: defaultCfg,
		cache:         make(map[string]*UserConfig),
	}

	configDir := filepath.Join(usersDir, "config")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, fmt.Errorf("creating config directory: %w", err)
	}

	defaultPath := filepath.Join(usersDir, "default-config.json")
	if _, err := os.Stat(defaultPath); os.IsNotExist(err) {
		if err := s.writeFile(defaultPath, defaultCfg); err != nil {
			slog.Warn("could not write default-config.json", "err", err)
		}
	}

	return s, nil
}

// Get returns the user's configuration, loading from disk on first access.
// Returns the default config if the user has no saved config.
//
// Only successfully loaded configs are cached (user decision: do not
// cache the default user config) — caching misses would let header-derived
// userids grow the map without bound (DoS vector). The trade-off: users
// without a saved config stat the disk per request until they save once.
func (s *Server) Get(userID string) *UserConfig {
	s.mu.RLock()
	if cfg, ok := s.cache[userID]; ok {
		s.mu.RUnlock()
		return cfg
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if cfg, ok := s.cache[userID]; ok {
		return cfg
	}

	cfg, loaded := s.loadFromDiskLocked(userID)
	if loaded {
		s.cache[userID] = cfg
	}
	return cfg
}

// Set stores the user's configuration in cache and persists to disk.
// The mutex is held for the entire operation to prevent concurrent writes
// to the same user's file from interleaving.
func (s *Server) Set(userID string, cfg *UserConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg.Version = CurrentVersion
	cfg.normalize(s.defaultBackground())
	s.cache[userID] = cfg
	return s.writeToDiskLocked(userID, cfg)
}

// ReloadAll clears the in-memory cache, forcing subsequent Get calls
// to re-read from disk.
func (s *Server) ReloadAll() {
	s.mu.Lock()
	s.cache = make(map[string]*UserConfig)
	s.mu.Unlock()
}

// defaultBackground returns the fallback background config used when
// a user's config has an empty backgrounds array.
func (s *Server) defaultBackground() BackgroundConfig {
	if bg := s.defaultConfig.Background(); bg != nil {
		return *bg
	}
	return BackgroundConfig{
		StaticImage: StaticImageConfig{Source: "upload"},
		RandomImage: RandomImageConfig{Provider: "unsplash"},
		Background:  "triangles",
		Blur:        "dark",
		Dots:        true,
		Particles:   false,
	}
}

// --- Internal helpers ---

// userIDEscaper additionally escapes the characters url.PathEscape leaves
// unescaped but that must not appear raw in a config filename (user decision:
// stdlib PathEscape plus these six).
var userIDEscaper = strings.NewReplacer(
	"@", "%40",
	":", "%3A",
	"&", "%26",
	"=", "%3D",
	"+", "%2B",
	"$", "%24",
)

// escapeUserID encodes a userid for use as a config file name: url.PathEscape
// plus additional escaping of @ : & = + $. The result contains no "/" or "\\",
// so a header-derived userid cannot smuggle path separators into the filename
// and escape the config directory (standing constraint plus the deliberate
// encodeURIComponent deviation — see AGENTS.md). A bare ".." stays ".." but is
// harmless without a separator. Alphanumeric userids are unchanged, so
// existing config files keep their names.
func escapeUserID(s string) string {
	// PathEscape first: any "%" in the input becomes "%25", so the
	// replacer below can never match inside an escape sequence.
	return userIDEscaper.Replace(url.PathEscape(s))
}

func (s *Server) configPath(userID string) string {
	return filepath.Join(s.usersDir, "config", escapeUserID(userID)+".json")
}

// loadFromDiskLocked reads a user's config from disk. The second return
// value reports whether a config was actually loaded — only those are
// cached by Get (see Get's comment); every fallback returns the default
// config uncached.
// Must be called with s.mu held (write lock).
func (s *Server) loadFromDiskLocked(userID string) (*UserConfig, bool) {
	path := s.configPath(userID)
	data, err := os.ReadFile(path)
	if err != nil {
		return s.defaultConfig, false
	}
	var cfg UserConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		slog.Warn("failed to parse user config, using default", "user", userID, "err", err)
		return s.defaultConfig, false
	}
	// Schema version check: a file whose version does not match
	// CurrentVersion — older, newer, or missing — is not trusted: warn and
	// fall back to the default config, the same handling as an unparseable
	// file. Deliberate deviation from the old app: mismatches are refused,
	// not migrated forward.
	if cfg.Version != CurrentVersion {
		slog.Warn("user config version mismatch, using default", "user", userID, "version", cfg.Version, "want", CurrentVersion)
		return s.defaultConfig, false
	}
	cfg.normalize(s.defaultBackground())
	return &cfg, true
}

// writeToDiskLocked persists a user's config to disk.
// Must be called with s.mu held (write lock).
func (s *Server) writeToDiskLocked(userID string, cfg *UserConfig) error {
	return s.writeFile(s.configPath(userID), cfg)
}

func (s *Server) writeFile(path string, cfg *UserConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// --- Default config loading ---

func loadDefault() (*UserConfig, error) {
	var cfg UserConfig
	if err := json.Unmarshal(defaultJSON, &cfg); err != nil {
		return nil, fmt.Errorf("parsing embedded default.json: %w", err)
	}
	return &cfg, nil
}
