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

// ConfigDir returns the directory holding the per-user config files
// (USERS_DIR/config). Created at startup by main's ensureDirs (old app:
// onServerStartup in hooks.server.ts).
func ConfigDir(usersDir string) string {
	return filepath.Join(usersDir, "config")
}

// NewServer creates a userconfig server rooted at the given users directory.
// The instance default config is read from default-config.json in usersDir
// when present (admin-customized defaults, see README), else loaded from the
// embedded default.json. It also ensures the users/config subdirectory
// exists and writes default-config.json from the embedded default when the
// file does not exist yet.
func NewServer(usersDir string) (*Server, error) {
	defaultPath := filepath.Join(usersDir, "default-config.json")
	defaultCfg, err := loadDefault()
	if err != nil {
		return nil, fmt.Errorf("loading default user config: %w", err)
	}
	// An existing default-config.json is the admin's template for new
	// users and takes precedence over the embedded default.
	if diskCfg, ok := loadDefaultConfigFile(defaultPath); ok {
		defaultCfg = diskCfg
	}

	s := &Server{
		usersDir:      usersDir,
		defaultConfig: defaultCfg,
		cache:         make(map[string]*UserConfig),
	}

	configDir := ConfigDir(usersDir)
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, fmt.Errorf("creating config directory: %w", err)
	}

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
//
// The disk read happens outside the lock: concurrent duplicate reads of the
// same file are idempotent and harmless, so a miss never blocks other
// requests. The write lock is taken only to publish the result, with a
// double-check in case another goroutine published first.
func (s *Server) Get(userID string) *UserConfig {
	s.mu.RLock()
	cfg, ok := s.cache[userID]
	s.mu.RUnlock()
	if ok {
		return cfg
	}

	cfg, loaded := s.loadFromDisk(userID)

	s.mu.Lock()
	defer s.mu.Unlock()
	if cached, ok := s.cache[userID]; ok {
		return cached
	}
	if loaded {
		s.cache[userID] = cfg
	}
	return cfg
}

// Set stores the user's configuration in cache and persists to disk.
// The mutex is held for the entire operation to prevent concurrent writes
// to the same user's file from interleaving. The write itself is atomic
// (temp file + rename, see writeFile), so a Get reading the file unlocked
// during a Set sees the old or the new complete config, never a partial one;
// the cache entry Set publishes wins over any value Get read beforehand.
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
	return filepath.Join(ConfigDir(s.usersDir), escapeUserID(userID)+".json")
}

// loadFromDisk reads a user's config from disk. The second return
// value reports whether a config was actually loaded — only those are
// cached by Get (see Get's comment); every fallback returns the default
// config uncached.
// It only reads fields that are immutable after NewServer (usersDir,
// defaultConfig), so it is safe to call without holding s.mu — Get reads
// the disk unlocked and takes the lock only to publish.
func (s *Server) loadFromDisk(userID string) (*UserConfig, bool) {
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

// writeFile marshals cfg and writes it to path atomically: the data goes to a
// temporary file in the same directory which is then renamed over path.
// Rename is atomic on the same filesystem, so a concurrent Get reading path
// unlocked (see Get) observes either the old or the new complete file, never
// a partially written one. The temp name carries no ".json" suffix, so it
// can never be mistaken for a config file while it exists.
func (s *Server) writeFile(path string, cfg *UserConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }() // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// CreateTemp uses 0600; config files are 0644 like before.
	if err := os.Chmod(tmpName, 0644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// --- Default config loading ---

func loadDefault() (*UserConfig, error) {
	var cfg UserConfig
	if err := json.Unmarshal(defaultJSON, &cfg); err != nil {
		return nil, fmt.Errorf("parsing embedded default.json: %w", err)
	}
	return &cfg, nil
}

// loadDefaultConfigFile reads an admin-customized instance default from
// default-config.json. ok is false when the file is absent
// or unusable — unreadable, unparseable, or a schema version mismatch —
// in which case the caller keeps the embedded default (the same refusal
// policy as user configs, see loadFromDisk). An existing but invalid file is
// never overwritten, so the admin's file survives for inspection.
func loadDefaultConfigFile(path string) (cfg *UserConfig, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("could not read default-config.json, using embedded default", "path", path, "err", err)
		}
		return nil, false
	}
	var parsed UserConfig
	if err := json.Unmarshal(data, &parsed); err != nil {
		slog.Warn("failed to parse default-config.json, using embedded default", "path", path, "err", err)
		return nil, false
	}
	if parsed.Version != CurrentVersion {
		slog.Warn("default-config.json version mismatch, using embedded default", "path", path, "version", parsed.Version, "want", CurrentVersion)
		return nil, false
	}
	return &parsed, true
}
