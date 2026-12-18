package api

import (
	"encoding/json"
	"time"
)

type syncNowResponse struct {
	Scheduled bool `json:"scheduled"`
}

// syncDonePayload tells the UI how a background sync ended.
type syncDonePayload struct {
	Error string `json:"error,omitempty"`
}

// syncStatusResponse reports when the last sync finished; the field is
// omitted while no sync has been reported yet.
type syncStatusResponse struct {
	LastSyncedAt string `json:"lastSyncedAt,omitempty"`
}

// NotifySyncDone records the finished sync and pushes the sync-done
// event to the UI. It doubles as the scheduler's callback for startup
// and background syncs and is safe to call from any goroutine.
func (a *API) NotifySyncDone(err error) {
	a.mu.Lock()
	a.lastSynced = time.Now()
	a.mu.Unlock()

	payload := syncDonePayload{}
	if err != nil {
		payload.Error = err.Error()
	}
	data, marshalErr := json.Marshal(payload)
	if marshalErr != nil {
		// Unreachable: the payload is a flat string struct.
		data = []byte(`{}`)
	}
	a.notify("sync-done", string(data))
}

// syncNow starts a sync in the background and returns immediately;
// the outcome reaches the UI later as a sync-done event.
func (a *API) syncNow() (any, error) {
	go func() {
		a.NotifySyncDone(a.syncer.Sync(a.ctx))
	}()
	return syncNowResponse{Scheduled: true}, nil
}

// syncStatus returns the time of the last reported sync so the UI can
// show it on startup, before any event has fired.
func (a *API) syncStatus() (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := syncStatusResponse{}
	if !a.lastSynced.IsZero() {
		out.LastSyncedAt = a.lastSynced.UTC().Format(time.RFC3339)
	}
	return out, nil
}
