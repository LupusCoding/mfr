package api

import (
	"fmt"
	"time"

	"github.com/lupuscoding/mfr/internal/store"
)

// feedJSON is the bridge shape of a feed, including its unread count.
type feedJSON struct {
	ID     int64  `json:"id"`
	URL    string `json:"url"`
	Name   string `json:"name,omitempty"`
	Filter string `json:"filter,omitempty"`
	// FilterContent widens the filter to the entry content; the UI
	// shows the checkbox state, default off like the store column.
	FilterContent bool   `json:"filterContent"`
	Title         string `json:"title"`
	SiteURL       string `json:"siteUrl,omitempty"`
	LastFetchedAt string `json:"lastFetchedAt,omitempty"`
	LastError     string `json:"lastError,omitempty"`
	Unread        int    `json:"unread"`
	// FolderID is the containing folder; the UI compares it against
	// listFolders' rootId for feeds placed nowhere.
	FolderID int64 `json:"folderId"`
}

type listFeedsResponse struct {
	Feeds []feedJSON `json:"feeds"`
}

type addFeedResponse struct {
	Feed feedJSON `json:"feed"`
}

func newFeedJSON(f store.Feed, unread int) feedJSON {
	out := feedJSON{
		ID:            f.ID,
		URL:           f.URL,
		Name:          f.Name,
		Filter:        f.Filter,
		FilterContent: f.FilterContent,
		Title:         f.Title,
		SiteURL:       f.SiteURL,
		LastError:     f.LastError,
		Unread:        unread,
		FolderID:      f.FolderID,
	}
	if !f.LastFetchedAt.IsZero() {
		out.LastFetchedAt = f.LastFetchedAt.Format(time.RFC3339)
	}
	return out
}

func (a *API) listFeeds() (any, error) {
	feeds, err := a.repo.ListFeeds(a.ctx)
	if err != nil {
		return nil, fmt.Errorf("api: list feeds: %w", err)
	}
	counts, err := a.repo.UnreadCounts(a.ctx)
	if err != nil {
		return nil, fmt.Errorf("api: unread counts: %w", err)
	}
	out := listFeedsResponse{Feeds: make([]feedJSON, 0, len(feeds))}
	for _, f := range feeds {
		out.Feeds = append(out.Feeds, newFeedJSON(f, counts[f.ID]))
	}
	return out, nil
}

func (a *API) addFeed(url, name, filter string, folderID int64, filterContent bool) (any, error) {
	feed, err := a.repo.AddFeed(a.ctx, store.FeedDraft{
		URL: url, Name: name, Filter: filter, FilterContent: filterContent, FolderID: folderID,
	})
	if err != nil {
		return nil, fmt.Errorf("api: add feed: %w", err)
	}
	return addFeedResponse{Feed: newFeedJSON(*feed, 0)}, nil
}

// updateFeed applies the pencil-modal save: name, filter, content
// match, and folder only — the URL stays with the subscription
// because its watermark and read state belong to it. A duplicate
// (url, name, filter, filter_content) propagates as ErrFeedExists;
// the UI recognizes the message to explain it.
func (a *API) updateFeed(id int64, name, filter string, folderID int64, filterContent bool) (any, error) {
	if err := a.repo.UpdateFeed(a.ctx, id, name, filter, folderID, filterContent); err != nil {
		return nil, fmt.Errorf("api: update feed: %w", err)
	}
	return nil, nil
}

func (a *API) removeFeed(id int64) (any, error) {
	if err := a.repo.DeleteFeed(a.ctx, id); err != nil {
		return nil, fmt.Errorf("api: remove feed: %w", err)
	}
	return nil, nil
}
