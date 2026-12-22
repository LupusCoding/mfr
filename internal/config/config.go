// Package config reads and writes the optional MFR configuration file.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// DefaultSyncIntervalMinutes is the background sync ticker interval
	// used when the configuration does not set one.
	DefaultSyncIntervalMinutes = 15
	// DefaultRetentionDays is how long entries are kept when the
	// configuration does not set a retention window.
	DefaultRetentionDays = 30
	// MaxRetentionDays caps the retention window.
	MaxRetentionDays = 90
	// DefaultTheme follows the system color scheme until the user
	// picks one explicitly.
	DefaultTheme = "system"
)

// Config holds the settings read from the configuration file. A zero
// value (no file, or fields left out) means "use the defaults".
type Config struct {
	SyncIntervalMinutes int    `json:"syncIntervalMinutes"`
	RetentionDays       int    `json:"retentionDays"`
	Theme               string `json:"theme"`
	// LoadOldEntries makes syncs fetch entries older than the
	// newest cached one per feed (marked as read) instead of only
	// newer ones. Off by default: incremental syncs stay the norm.
	LoadOldEntries bool `json:"loadOldEntries"`
	// FilterContentByDefault pre-checks the content-match box when
	// adding a feed. It only affects feeds created afterwards:
	// existing feeds keep their stored flag (migration is inert).
	FilterContentByDefault bool `json:"filterContentByDefault"`
}

// Load reads the JSON configuration at path. A missing file is not an
// error: it yields the default configuration. A malformed file returns
// the default configuration alongside the error so callers can log it
// and keep running.
func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Config{}, nil
		}
		return Config{}, fmt.Errorf("config: read %s: %w", path, err)
	}
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(raw))
	// Reject unknown keys so a typo cannot silently do nothing.
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("config: parse %s: %w", path, err)
	}
	return cfg, nil
}

// SyncInterval returns the configured background sync interval.
// Missing, zero, or negative values fall back to the default.
func (c Config) SyncInterval() time.Duration {
	if c.SyncIntervalMinutes <= 0 {
		return DefaultSyncIntervalMinutes * time.Minute
	}
	return time.Duration(c.SyncIntervalMinutes) * time.Minute
}

// Validate reports whether the configuration values are usable.
func (c Config) Validate() error {
	if c.SyncIntervalMinutes < 1 {
		return fmt.Errorf("config: syncIntervalMinutes must be at least 1, got %d", c.SyncIntervalMinutes)
	}
	if c.RetentionDays < 1 || c.RetentionDays > MaxRetentionDays {
		return fmt.Errorf("config: retentionDays must be between 1 and %d, got %d", MaxRetentionDays, c.RetentionDays)
	}
	switch c.Theme {
	case "", DefaultTheme, "light", "dark":
	default:
		return fmt.Errorf("config: theme must be %q, %q or %q, got %q",
			DefaultTheme, "light", "dark", c.Theme)
	}
	return nil
}

// Save validates cfg and writes it to path as JSON, creating the
// parent directory if needed.
func Save(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("config: encode: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("config: create dir: %w", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("config: write %s: %w", path, err)
	}
	return nil
}

// withDefaults fills unset or out-of-range values so readers of a
// Store always see effective settings.
func (c Config) withDefaults() Config {
	if c.SyncIntervalMinutes <= 0 {
		c.SyncIntervalMinutes = DefaultSyncIntervalMinutes
	}
	if c.RetentionDays <= 0 {
		c.RetentionDays = DefaultRetentionDays
	}
	if c.RetentionDays > MaxRetentionDays {
		c.RetentionDays = MaxRetentionDays
	}
	switch c.Theme {
	case "light", "dark":
	default:
		// Unknown or unset themes fall back to following the system,
		// matching how out-of-range numbers fall back to defaults.
		c.Theme = DefaultTheme
	}
	return c
}

// Store is a live view of the configuration file: Get returns the
// latest values, Save persists changes and wakes the scheduler so a
// changed interval applies immediately.
type Store struct {
	mu   sync.Mutex
	path string
	cfg  Config
	wake chan struct{}
}

// OpenStore loads the configuration at path. A missing file yields the
// defaults; a malformed file returns the store (holding defaults)
// alongside the error so callers can log it and keep running.
func OpenStore(path string) (*Store, error) {
	cfg, err := Load(path)
	return &Store{
		path: path,
		cfg:  cfg.withDefaults(),
		wake: make(chan struct{}, 1),
	}, err
}

// Get returns the current effective configuration.
func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// Save validates cfg, persists it, and updates the live view. The
// scheduler is woken only when the sync interval changed — every
// other setting is read live on each sync, and re-arming the timer
// would postpone the next sync for no reason (a theme toggle must
// not delay a sync). Invalid values leave everything unchanged.
func (s *Store) Save(cfg Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := Save(s.path, cfg); err != nil {
		return err
	}
	intervalChanged := s.cfg.SyncInterval() != cfg.SyncInterval()
	s.cfg = cfg
	if intervalChanged {
		select {
		case s.wake <- struct{}{}:
		default: // a wake is already pending; one is enough
		}
	}
	return nil
}

// Wake returns the channel the scheduler watches for configuration
// changes.
func (s *Store) Wake() <-chan struct{} { return s.wake }
