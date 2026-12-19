package api

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lupuscoding/mfr/internal/opml"
	"github.com/lupuscoding/mfr/internal/store"
)

type importOPMLResponse struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
}

type exportOPMLResponse struct {
	OPML string `json:"opml"`
}

// importOPML parses an OPML document and subscribes to every feed it
// lists. Feeds already subscribed are skipped, so re-importing a file
// is harmless.
func (a *API) importOPML(text string) (any, error) {
	subs, err := opml.Parse(strings.NewReader(text))
	if err != nil {
		return nil, fmt.Errorf("api: import opml: %w", err)
	}
	out := importOPMLResponse{}
	for _, sub := range subs {
		_, err := a.repo.AddFeed(a.ctx, store.FeedDraft{
			URL:     sub.XMLURL,
			Title:   sub.Title,
			SiteURL: sub.HTMLURL,
		})
		switch {
		case err == nil:
			out.Added++
		case errors.Is(err, store.ErrFeedExists):
			out.Skipped++
		default:
			return nil, fmt.Errorf("api: import feed %s: %w", sub.XMLURL, err)
		}
	}
	return out, nil
}

// exportOPML serializes the current subscriptions as OPML 2.0.
func (a *API) exportOPML() (any, error) {
	feeds, err := a.repo.ListFeeds(a.ctx)
	if err != nil {
		return nil, fmt.Errorf("api: export opml: %w", err)
	}
	subs := make([]opml.Subscription, 0, len(feeds))
	for _, f := range feeds {
		subs = append(subs, opml.Subscription{
			Title:   f.Title,
			XMLURL:  f.URL,
			HTMLURL: f.SiteURL,
		})
	}
	var buf strings.Builder
	if err := opml.Export(&buf, subs); err != nil {
		return nil, fmt.Errorf("api: export opml: %w", err)
	}
	return exportOPMLResponse{OPML: buf.String()}, nil
}
