package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/config"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestLoad_MissingFile_ReturnsDefaultWithoutError(t *testing.T) {
	cfg, err := config.Load(filepath.Join(t.TempDir(), "nope.json"))

	require.NoError(t, err)
	assert.Equal(t, config.Config{}, cfg)
	assert.Equal(t, 15*time.Minute, cfg.SyncInterval())
}

func TestLoad_ReadsConfiguredValues(t *testing.T) {
	path := writeConfig(t, `{"syncIntervalMinutes": 42}`)

	cfg, err := config.Load(path)

	require.NoError(t, err)
	assert.Equal(t, config.Config{SyncIntervalMinutes: 42}, cfg)
	assert.Equal(t, 42*time.Minute, cfg.SyncInterval())
}

func TestLoad_MalformedFile_ReturnsErrorAndDefault(t *testing.T) {
	path := writeConfig(t, `{"syncIntervalMinutes":`)

	cfg, err := config.Load(path)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "config: parse")
	assert.Equal(t, config.Config{}, cfg)
}

func TestLoad_UnknownField_ReturnsError(t *testing.T) {
	// A typo must not silently keep the default interval.
	path := writeConfig(t, `{"syncIntervallMinutes": 5}`)

	_, err := config.Load(path)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "syncIntervallMinutes")
}

func TestSyncInterval_FallsBackForNonPositiveValues(t *testing.T) {
	tests := []struct {
		name string
		min  int
		want time.Duration
	}{
		{"zero (field absent)", 0, 15 * time.Minute},
		{"negative", -5, 15 * time.Minute},
		{"one minute", 1, time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.Config{SyncIntervalMinutes: tt.min}
			assert.Equal(t, tt.want, cfg.SyncInterval())
		})
	}
}
