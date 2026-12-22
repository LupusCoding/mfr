package api

import (
	"encoding/json"
	"fmt"
)

// settingsRequest is what the settings modal sends: the raw field
// values, which the config package validates.
type settingsRequest struct {
	SyncIntervalMinutes    int  `json:"syncIntervalMinutes"`
	RetentionDays          int  `json:"retentionDays"`
	LoadOldEntries         bool `json:"loadOldEntries"`
	FilterContentByDefault bool `json:"filterContentByDefault"`
}

// settingsGet returns the effective settings for the modal and the
// startup theme load.
func (a *API) settingsGet() (any, error) {
	if a.settings == nil {
		return nil, fmt.Errorf("settings not available")
	}
	return a.settings.Get(), nil
}

// settingsSave validates and persists the modal's values. The theme
// is not part of the modal, so it is carried over from the live
// settings instead of being reset.
func (a *API) settingsSave(args []json.RawMessage) (any, error) {
	if a.settings == nil {
		return nil, fmt.Errorf("settings not available")
	}
	var req settingsRequest
	if err := decodeArg(args, 0, &req); err != nil {
		return nil, fmt.Errorf("settingsSave: %w", err)
	}
	cfg := a.settings.Get()
	cfg.SyncIntervalMinutes = req.SyncIntervalMinutes
	cfg.RetentionDays = req.RetentionDays
	cfg.LoadOldEntries = req.LoadOldEntries
	cfg.FilterContentByDefault = req.FilterContentByDefault
	if err := a.settings.Save(cfg); err != nil {
		return nil, err
	}
	return a.settings.Get(), nil
}

// setTheme persists the theme choice. It is a separate call from
// settingsSave because the toggle changes one field without going
// through the settings modal; config validation rejects unknown
// themes.
func (a *API) setTheme(args []json.RawMessage) (any, error) {
	if a.settings == nil {
		return nil, fmt.Errorf("settings not available")
	}
	var theme string
	if err := decodeArg(args, 0, &theme); err != nil {
		return nil, fmt.Errorf("setTheme: %w", err)
	}
	cfg := a.settings.Get()
	cfg.Theme = theme
	if err := a.settings.Save(cfg); err != nil {
		return nil, err
	}
	return a.settings.Get(), nil
}
