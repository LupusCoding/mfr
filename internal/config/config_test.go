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

func TestLoad_ReadsLoadOldEntries(t *testing.T) {
	// The backfill flag is a known field: if it went missing from
	// Config, Load would reject it as unknown.
	path := writeConfig(t, `{"loadOldEntries": true}`)

	cfg, err := config.Load(path)

	require.NoError(t, err)
	assert.True(t, cfg.LoadOldEntries)
}

// The default-for-new-feeds flag is a known field too (Load rejects
// unknown keys), and absent from the file it stays off — title-only
// remains the default for feeds created afterwards.
func TestLoad_ReadsFilterContentByDefault_DefaultsOff(t *testing.T) {
	path := writeConfig(t, `{"filterContentByDefault": true}`)

	cfg, err := config.Load(path)

	require.NoError(t, err)
	assert.True(t, cfg.FilterContentByDefault)

	missing := writeConfig(t, `{}`)
	cfg, err = config.Load(missing)
	require.NoError(t, err)
	assert.False(t, cfg.FilterContentByDefault)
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

func TestValidate_RejectsOutOfRangeValues(t *testing.T) {
	tests := []struct {
		name    string
		cfg     config.Config
		wantErr string
	}{
		{"valid", config.Config{SyncIntervalMinutes: 5, RetentionDays: 30}, ""},
		{"valid themes", config.Config{SyncIntervalMinutes: 5, RetentionDays: 30, Theme: "dark"}, ""},
		{"empty theme means unset", config.Config{SyncIntervalMinutes: 5, RetentionDays: 30, Theme: ""}, ""},
		{"interval below one minute", config.Config{SyncIntervalMinutes: 0, RetentionDays: 30}, "syncIntervalMinutes"},
		{"retention below one day", config.Config{SyncIntervalMinutes: 5, RetentionDays: 0}, "retentionDays"},
		{"retention above the cap", config.Config{SyncIntervalMinutes: 5, RetentionDays: 91}, "retentionDays"},
		{"unknown theme", config.Config{SyncIntervalMinutes: 5, RetentionDays: 30, Theme: "neon"}, "theme"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestSave_RoundTripsThroughLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	want := config.Config{SyncIntervalMinutes: 7, RetentionDays: 60}

	require.NoError(t, config.Save(path, want))

	got, err := config.Load(path)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestSave_InvalidConfig_LeavesFileUntouched(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, config.Save(path, config.Config{SyncIntervalMinutes: 5, RetentionDays: 30}))

	err := config.Save(path, config.Config{SyncIntervalMinutes: 5, RetentionDays: 999})
	require.Error(t, err)

	got, err := config.Load(path)
	require.NoError(t, err)
	assert.Equal(t, 30, got.RetentionDays, "previous settings must survive a rejected save")
}

func TestOpenStore_MissingFile_YieldsDefaults(t *testing.T) {
	store, err := config.OpenStore(filepath.Join(t.TempDir(), "nope.json"))

	require.NoError(t, err)
	cfg := store.Get()
	assert.Equal(t, config.DefaultSyncIntervalMinutes, cfg.SyncIntervalMinutes)
	assert.Equal(t, config.DefaultRetentionDays, cfg.RetentionDays)
	assert.Equal(t, config.DefaultTheme, cfg.Theme)
}

func TestOpenStore_UnknownTheme_FallsBackToDefault(t *testing.T) {
	// A hand-edited config with a typo degrades to the system theme
	// instead of producing an unstyled page.
	path := writeConfig(t, `{"syncIntervalMinutes": 5, "retentionDays": 30, "theme": "neon"}`)

	store, err := config.OpenStore(path)

	require.NoError(t, err)
	assert.Equal(t, config.DefaultTheme, store.Get().Theme)
}

func TestStore_SaveUpdatesViewAndWakesScheduler(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store, err := config.OpenStore(path)
	require.NoError(t, err)

	require.NoError(t, store.Save(config.Config{SyncIntervalMinutes: 3, RetentionDays: 60}))
	assert.Equal(t, 3, store.Get().SyncIntervalMinutes)
	assert.Equal(t, 60, store.Get().RetentionDays)

	select {
	case <-store.Wake():
	default:
		t.Fatal("Save did not wake the scheduler")
	}

	// The change is on disk too, so it survives a restart.
	got, err := config.Load(path)
	require.NoError(t, err)
	assert.Equal(t, config.Config{SyncIntervalMinutes: 3, RetentionDays: 60}, got)
}

func TestStore_SaveInvalid_KeepsOldValuesAndDoesNotWake(t *testing.T) {
	store, err := config.OpenStore(filepath.Join(t.TempDir(), "config.json"))
	require.NoError(t, err)
	require.NoError(t, store.Save(config.Config{SyncIntervalMinutes: 3, RetentionDays: 30}))
	<-store.Wake() // consume the wake from the valid save

	require.Error(t, store.Save(config.Config{SyncIntervalMinutes: 0, RetentionDays: 30}))
	assert.Equal(t, 3, store.Get().SyncIntervalMinutes)

	select {
	case <-store.Wake():
		t.Fatal("a rejected save must not wake the scheduler")
	default:
	}
}

// The theme lives in config.json too: it must survive a restart
// (the webview has no usable localStorage, so this is the only
// persistence the theme gets).
func TestStore_SavePersistsThemeAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store, err := config.OpenStore(path)
	require.NoError(t, err)

	cfg := store.Get()
	cfg.Theme = "dark"
	require.NoError(t, store.Save(cfg))

	reopened, err := config.OpenStore(path)
	require.NoError(t, err)
	assert.Equal(t, "dark", reopened.Get().Theme)
}

// Only an interval change wakes the scheduler: retention and theme
// are read live, and re-arming the timer would postpone the next
// sync for nothing.
func TestStore_WakeOnlyOnIntervalChange(t *testing.T) {
	store, err := config.OpenStore(filepath.Join(t.TempDir(), "config.json"))
	require.NoError(t, err)

	require.NoError(t, store.Save(config.Config{SyncIntervalMinutes: 15, RetentionDays: 45, Theme: "dark"}))
	select {
	case <-store.Wake():
		t.Fatal("a save without an interval change must not wake the scheduler")
	default:
	}

	require.NoError(t, store.Save(config.Config{SyncIntervalMinutes: 5, RetentionDays: 45, Theme: "dark"}))
	select {
	case <-store.Wake():
	default:
		t.Fatal("an interval change must wake the scheduler")
	}
}
