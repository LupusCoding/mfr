// Package fetch downloads and parses feeds and keeps the store in
// sync with their remote state.
package fetch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mmcdole/gofeed"

	"github.com/lupuscoding/mfr/internal/store"
)

const (
	// maxFeedSize caps downloads so a runaway endpoint cannot exhaust
	// memory.
	maxFeedSize = 10 << 20
	// userAgent identifies mfr; some feeds reject unknown agents.
	userAgent = "mfr/0.1 (+https://github.com/lupuscoding/mfr)"
)

// ParsedFeed is remote feed content ready to be stored.
type ParsedFeed struct {
	Title   string
	SiteURL string
	Entries []store.Entry
}

// Client downloads and parses feeds over HTTP.
type Client struct {
	http *http.Client
}

// NewClient returns a client with a timeout suited to feed downloads.
func NewClient() *Client {
	return &Client{http: &http.Client{Timeout: 30 * time.Second}}
}

// Fetch downloads url and converts it into store-ready data.
func (c *Client) Fetch(ctx context.Context, url string) (*ParsedFeed, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch: build request for %s: %w", url, err)
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		// Cloudflare marks its bot-challenge responses with the
		// cf-mitigated header; a bare 403 reads like a missing page
		// when the real cause is protection that needs a browser to
		// solve.
		if resp.Header.Get("cf-mitigated") != "" {
			return nil, fmt.Errorf("fetch: %s: blocked by Cloudflare bot protection", url)
		}
		return nil, fmt.Errorf("fetch: %s: unexpected status %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedSize))
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: read body: %w", url, err)
	}
	parsed, err := gofeed.NewParser().Parse(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: parse: %w", url, err)
	}
	return convert(parsed), nil
}

func convert(f *gofeed.Feed) *ParsedFeed {
	out := &ParsedFeed{Title: f.Title, SiteURL: f.Link}
	for _, item := range f.Items {
		out.Entries = append(out.Entries, store.Entry{
			GUID:        entryGUID(item),
			Title:       item.Title,
			Link:        item.Link,
			Author:      authorOf(item),
			PublishedAt: publishedOf(item),
			ContentHTML: contentOf(item),
		})
	}
	return out
}

// entryGUID keys an entry for re-sync deduplication: the feed's own
// guid, else the link, else a stable hash of title and date so the
// same entry maps to the same row across syncs.
func entryGUID(item *gofeed.Item) string {
	if item.GUID != "" {
		return item.GUID
	}
	if item.Link != "" {
		return item.Link
	}
	sum := sha256.Sum256([]byte(item.Title + "\x00" + dateKey(item)))
	return hex.EncodeToString(sum[:])
}

func dateKey(item *gofeed.Item) string {
	if item.Published != "" {
		return item.Published
	}
	return item.Updated
}

func authorOf(item *gofeed.Item) string {
	if len(item.Authors) > 0 {
		return item.Authors[0].Name
	}
	if item.Author != nil {
		return item.Author.Name
	}
	return ""
}

func publishedOf(item *gofeed.Item) time.Time {
	switch {
	case item.PublishedParsed != nil:
		return item.PublishedParsed.UTC()
	case item.UpdatedParsed != nil:
		return item.UpdatedParsed.UTC()
	default:
		return time.Time{}
	}
}

// contentOf prefers the full content and falls back to the summary.
func contentOf(item *gofeed.Item) string {
	if item.Content != "" {
		return item.Content
	}
	return item.Description
}
