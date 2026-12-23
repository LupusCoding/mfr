package api

import (
	"fmt"
	"time"

	"github.com/lupuscoding/mfr/internal/store"
)

// entryFilter is the bridge shape of an entry list request.
type entryFilter struct {
	FeedID     int64  `json:"feedId"`
	UnreadOnly bool   `json:"unreadOnly"`
	Query      string `json:"query"`
	Limit      int    `json:"limit"`
	Offset     int    `json:"offset"`
}

func (f entryFilter) toStore() store.EntryFilter {
	return store.EntryFilter{
		FeedID:     f.FeedID,
		UnreadOnly: f.UnreadOnly,
		Query:      f.Query,
		Limit:      f.Limit,
		Offset:     f.Offset,
	}
}

type entryJSON struct {
	ID          int64  `json:"id"`
	FeedID      int64  `json:"feedId"`
	Title       string `json:"title"`
	Link        string `json:"link,omitempty"`
	Author      string `json:"author,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
	IsRead      bool   `json:"isRead"`
	Starred     bool   `json:"starred"`
}

type entryDetailJSON struct {
	entryJSON
	ContentHTML string `json:"contentHtml"`
}

type listEntriesResponse struct {
	Entries []entryJSON `json:"entries"`
}

type getEntryResponse struct {
	Entry entryDetailJSON `json:"entry"`
}

func newEntryJSON(e store.Entry) entryJSON {
	out := entryJSON{
		ID:      e.ID,
		FeedID:  e.FeedID,
		Title:   e.Title,
		Link:    e.Link,
		Author:  e.Author,
		IsRead:  e.IsRead,
		Starred: e.Starred,
	}
	if !e.PublishedAt.IsZero() {
		out.PublishedAt = e.PublishedAt.Format(time.RFC3339)
	}
	return out
}

func (a *API) listEntries(f entryFilter) (any, error) {
	entries, err := a.repo.ListEntries(a.ctx, f.toStore())
	if err != nil {
		return nil, fmt.Errorf("api: list entries: %w", err)
	}
	out := listEntriesResponse{Entries: make([]entryJSON, 0, len(entries))}
	for _, e := range entries {
		out.Entries = append(out.Entries, newEntryJSON(e))
	}
	return out, nil
}

func (a *API) getEntry(id int64) (any, error) {
	e, err := a.repo.GetEntry(a.ctx, id)
	if err != nil {
		return nil, fmt.Errorf("api: get entry: %w", err)
	}
	detail := entryDetailJSON{entryJSON: newEntryJSON(*e)}
	// Feed HTML is untrusted; only sanitized markup reaches the DOM.
	detail.ContentHTML = a.sanitize.Sanitize(e.ContentHTML)
	return getEntryResponse{Entry: detail}, nil
}

func (a *API) markRead(ids []int64, read bool) (any, error) {
	if err := a.repo.MarkRead(a.ctx, ids, read); err != nil {
		return nil, fmt.Errorf("api: mark read: %w", err)
	}
	return nil, nil
}

// markFeedRead is the bulk path behind the entry-list button: one
// store call for the whole feed, no id round-trip.
func (a *API) markFeedRead(id int64) (any, error) {
	if err := a.repo.MarkFeedRead(a.ctx, id); err != nil {
		return nil, fmt.Errorf("api: mark feed read: %w", err)
	}
	return nil, nil
}

func (a *API) starEntry(id int64, starred bool) (any, error) {
	if err := a.repo.SetStarred(a.ctx, id, starred); err != nil {
		return nil, fmt.Errorf("api: star entry: %w", err)
	}
	return nil, nil
}
