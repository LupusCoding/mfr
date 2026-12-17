package api

import "encoding/json"

type syncNowResponse struct {
	Scheduled bool `json:"scheduled"`
}

// syncDonePayload tells the UI how a background sync ended.
type syncDonePayload struct {
	Error string `json:"error,omitempty"`
}

// syncNow starts a sync in the background and returns immediately;
// the outcome reaches the UI later as a sync-done event.
func (a *API) syncNow() (any, error) {
	go func() {
		payload := syncDonePayload{}
		if err := a.syncer.Sync(a.ctx); err != nil {
			payload.Error = err.Error()
		}
		data, err := json.Marshal(payload)
		if err != nil {
			// Unreachable: the payload is a flat string struct.
			data = []byte(`{}`)
		}
		a.notify("sync-done", string(data))
	}()
	return syncNowResponse{Scheduled: true}, nil
}
