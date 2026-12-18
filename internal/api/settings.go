package api

import (
	"encoding/json"
	"fmt"

	"github.com/lupuscoding/mfr/internal/config"
)

// settingsRequest is what the settings modal sends: the raw field
// values, which the config package validates.
type settingsRequest struct {
	SyncIntervalMinutes int `json:"syncIntervalMinutes"`
	RetentionDays       int `json:"retentionDays"`
}

// settingsGet returns the effective settings for the modal.
func (a *API) settingsGet() (any, error) {
	if a.settings == nil {
		return nil, fmt.Errorf("settings not available")
	}
	return a.settings.Get(), nil
}

// settingsSave validates and persists the settings, then wakes the
// scheduler so a changed sync interval applies without a restart.
func (a *API) settingsSave(args []json.RawMessage) (any, error) {
	if a.settings == nil {
		return nil, fmt.Errorf("settings not available")
	}
	var req settingsRequest
	if err := json.Unmarshal(args[0], &req); err != nil {
		return nil, fmt.Errorf("settingsSave: %w", err)
	}
	cfg := config.Config{
		SyncIntervalMinutes: req.SyncIntervalMinutes,
		RetentionDays:       req.RetentionDays,
	}
	if err := a.settings.Save(cfg); err != nil {
		return nil, err
	}
	return a.settings.Get(), nil
}
