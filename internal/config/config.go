// Package config reads the optional MFR configuration file.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// DefaultSyncIntervalMinutes is the background sync ticker interval
// used when the configuration file does not set one.
const DefaultSyncIntervalMinutes = 15

// Config holds the settings read from the configuration file. A zero
// value (no file, or fields left out) means "use the defaults".
type Config struct {
	SyncIntervalMinutes int `json:"syncIntervalMinutes"`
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
