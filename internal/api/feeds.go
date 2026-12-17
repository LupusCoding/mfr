package api

import (
	"fmt"
	"time"

	"github.com/lupuscoding/mfr/internal/store"
)

// feedJSON is the bridge shape of a feed, including its unread count.
type feedJSON struct {
	ID            int64  `json:"id"`
	URL           string `json:"url"`
	Title         string `json:"title"`
	SiteURL       string `json:"siteUrl,omitempty"`
	LastFetchedAt string `json:"lastFetchedAt,omitempty"`
	LastError     string `json:"lastError,omitempty"`
	Unread        int    `json:"unread"`
}

type listFeedsResponse struct {
	Feeds []feedJSON `json:"feeds"`
}

type addFeedResponse struct {
	Feed feedJSON `json:"feed"`
}

func newFeedJSON(f store.Feed, unread int) feedJSON {
	out := feedJSON{
		ID:        f.ID,
		URL:       f.URL,
		Title:     f.Title,
		SiteURL:   f.SiteURL,
		LastError: f.LastError,
		Unread:    unread,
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

func (a *API) addFeed(url string) (any, error) {
	feed, err := a.repo.AddFeed(a.ctx, url, "", "")
	if err != nil {
		return nil, fmt.Errorf("api: add feed: %w", err)
	}
	return addFeedResponse{Feed: newFeedJSON(*feed, 0)}, nil
}

func (a *API) removeFeed(id int64) (any, error) {
	if err := a.repo.DeleteFeed(a.ctx, id); err != nil {
		return nil, fmt.Errorf("api: remove feed: %w", err)
	}
	return nil, nil
}
