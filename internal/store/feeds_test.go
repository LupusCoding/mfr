package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/store"
)

func TestAddFeed_RoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	feed, err := s.AddFeed(ctx, store.FeedDraft{
		URL:           "https://example.com/feed.xml",
		Title:         "Example",
		SiteURL:       "https://example.com",
		Name:          "My example",
		Filter:        "release",
		FilterContent: true,
	})
	require.NoError(t, err)
	require.NotZero(t, feed.ID)

	got, err := s.GetFeed(ctx, feed.ID)
	require.NoError(t, err)
	assert.Equal(t, feed.ID, got.ID)
	assert.Equal(t, "https://example.com/feed.xml", got.URL)
	assert.Equal(t, "Example", got.Title)
	assert.Equal(t, "https://example.com", got.SiteURL)
	assert.Equal(t, "My example", got.Name)
	assert.Equal(t, "release", got.Filter)
	assert.True(t, got.FilterContent)
	assert.True(t, got.LastFetchedAt.IsZero(), "never fetched")
	assert.Empty(t, got.LastError)
}

func TestAddFeed_ExactDuplicate_ErrFeedExists(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	draft := store.FeedDraft{URL: "https://example.com/feed.xml", Name: "News", Filter: "go"}
	_, err := s.AddFeed(ctx, draft)
	require.NoError(t, err)

	_, err = s.AddFeed(ctx, draft)
	require.ErrorIs(t, err, store.ErrFeedExists)

	feeds, err := s.ListFeeds(ctx)
	require.NoError(t, err)
	assert.Len(t, feeds, 1, "duplicate must not create a second feed")

	// The content flag is part of the subscription's identity: the
	// same triple with the other match mode is a different feed —
	// and an exact duplicate of it fails like any other.
	withFlag := draft
	withFlag.FilterContent = true
	_, err = s.AddFeed(ctx, withFlag)
	require.NoError(t, err, "same url, name and filter, other match mode")
	_, err = s.AddFeed(ctx, withFlag)
	require.ErrorIs(t, err, store.ErrFeedExists)

	feeds, err = s.ListFeeds(ctx)
	require.NoError(t, err)
	assert.Len(t, feeds, 2, "one subscription per match mode")
}

// The subscription is unique on (url, name, filter), not on the URL:
// one feed URL may be subscribed repeatedly under different settings.
func TestAddFeed_SameURLDifferentSettings_Allowed(t *testing.T) {
	tests := []struct {
		name  string
		other store.FeedDraft
	}{
		{"different name", store.FeedDraft{URL: "https://example.com/feed.xml", Name: "Second"}},
		{"different filter", store.FeedDraft{URL: "https://example.com/feed.xml", Filter: "rust"}},
		{"different name and filter", store.FeedDraft{URL: "https://example.com/feed.xml", Name: "X", Filter: "y"}},
		{"different content flag", store.FeedDraft{URL: "https://example.com/feed.xml", FilterContent: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s := newTestStore(t)
			_, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://example.com/feed.xml"})
			require.NoError(t, err)

			_, err = s.AddFeed(ctx, tt.other)
			require.NoError(t, err)

			feeds, err := s.ListFeeds(ctx)
			require.NoError(t, err)
			assert.Len(t, feeds, 2)
		})
	}
}

func TestUpdateFeed_RoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://example.com/feed.xml", Title: "Original"})
	require.NoError(t, err)
	require.NoError(t, s.UpdateFeedMeta(ctx, feed.ID, "Feed title", "https://example.com"))

	require.NoError(t, s.UpdateFeed(ctx, feed.ID, "Renamed", "golang", 0, true))

	got, err := s.GetFeed(ctx, feed.ID)
	require.NoError(t, err)
	assert.Equal(t, "Renamed", got.Name)
	assert.Equal(t, "golang", got.Filter)
	assert.True(t, got.FilterContent, "content flag round-trips")
	assert.Equal(t, "Feed title", got.Title, "sync-discovered title is untouched")
	assert.Equal(t, "https://example.com/feed.xml", got.URL, "the URL is not editable")
}

func TestUpdateFeed_UnknownID_ErrNotFound(t *testing.T) {
	err := newTestStore(t).UpdateFeed(context.Background(), 999, "x", "y", 0, false)
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestUpdateFeed_DuplicateSubscription_ErrFeedExists(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	first, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://a.example/feed", Name: "News"})
	require.NoError(t, err)
	second, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://a.example/feed", Name: "Other"})
	require.NoError(t, err)
	require.NotEqual(t, first.ID, second.ID, "same URL, different name: two subscriptions")

	// Renaming the second to match the first would make the
	// (url, name, filter) triples identical.
	err = s.UpdateFeed(ctx, second.ID, "News", "", 0, false)
	require.ErrorIs(t, err, store.ErrFeedExists)
}

func TestGetFeed_UnknownID_NotFound(t *testing.T) {
	s := newTestStore(t)

	_, err := s.GetFeed(context.Background(), 999)
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestListFeeds_ReturnsFeedsInSubscriptionOrder(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	for _, url := range []string{"https://a.example/feed", "https://b.example/feed", "https://c.example/feed"} {
		_, err := s.AddFeed(ctx, store.FeedDraft{URL: url})
		require.NoError(t, err)
	}

	feeds, err := s.ListFeeds(ctx)
	require.NoError(t, err)
	require.Len(t, feeds, 3)
	assert.Equal(t, "https://a.example/feed", feeds[0].URL)
	assert.Equal(t, "https://b.example/feed", feeds[1].URL)
	assert.Equal(t, "https://c.example/feed", feeds[2].URL)
}

func TestDeleteFeed_RemovesFeedAndEntries(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	feed := seedFeed(t, s)
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
		{GUID: "g1", Title: "One"},
		{GUID: "g2", Title: "Two"},
	}))

	require.NoError(t, s.DeleteFeed(ctx, feed.ID))

	_, err := s.GetFeed(ctx, feed.ID)
	require.ErrorIs(t, err, store.ErrNotFound)
	assert.Empty(t, listEntries(t, s, store.EntryFilter{}), "entries must be deleted with the feed")
}

func TestDeleteFeed_UnknownID_NotFound(t *testing.T) {
	s := newTestStore(t)

	err := s.DeleteFeed(context.Background(), 999)
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestSetFeedResult_RecordsFetchOutcome(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	at := time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, s.SetFeedResult(ctx, feed.ID, at, "connection refused"))

	got, err := s.GetFeed(ctx, feed.ID)
	require.NoError(t, err)
	assert.True(t, got.LastFetchedAt.Equal(at))
	assert.Equal(t, "connection refused", got.LastError)

	// A later successful fetch clears the error.
	ok := at.Add(15 * time.Minute)
	require.NoError(t, s.SetFeedResult(ctx, feed.ID, ok, ""))
	got, err = s.GetFeed(ctx, feed.ID)
	require.NoError(t, err)
	assert.True(t, got.LastFetchedAt.Equal(ok))
	assert.Empty(t, got.LastError)
}

func TestUpdateFeedMeta_OverwritesFields(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	feed, err := s.AddFeed(ctx, store.FeedDraft{
		URL:     "https://example.com/feed.xml",
		Title:   "Old title",
		SiteURL: "https://old.example",
	})
	require.NoError(t, err)

	require.NoError(t, s.UpdateFeedMeta(ctx, feed.ID, "New title", "https://new.example"))

	got, err := s.GetFeed(ctx, feed.ID)
	require.NoError(t, err)
	assert.Equal(t, "New title", got.Title)
	assert.Equal(t, "https://new.example", got.SiteURL)
}

func TestUpdateFeedMeta_UnknownID_NotFound(t *testing.T) {
	err := newTestStore(t).UpdateFeedMeta(context.Background(), 999, "x", "y")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestSetFeedResult_UnknownID_NotFound(t *testing.T) {
	s := newTestStore(t)

	err := s.SetFeedResult(context.Background(), 999, time.Now(), "")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestSetFeedWatermark_RoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	at := time.Date(2024, 5, 9, 10, 0, 0, 0, time.UTC)
	require.NoError(t, s.SetFeedWatermark(ctx, feed.ID, at))

	got, err := s.GetFeed(ctx, feed.ID)
	require.NoError(t, err)
	assert.True(t, got.Watermark.Equal(at))

	feeds, err := s.ListFeeds(ctx)
	require.NoError(t, err)
	assert.True(t, feeds[0].Watermark.Equal(at), "ListFeeds must carry the watermark too")
}

func TestSetFeedWatermark_UnknownID_NotFound(t *testing.T) {
	err := newTestStore(t).SetFeedWatermark(context.Background(), 999, time.Now())
	require.ErrorIs(t, err, store.ErrNotFound)
}

// A database created before the watermark column is upgraded in
// place, and its watermark starts at the newest cached entry: the
// first sync after upgrading must not reload the whole feed as
// unread. Undated rows (published_at 0) do not count.
func TestOpen_LegacySchema_BackfillsWatermarkFromCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	// The schema as it shipped before the watermark column existed.
	for _, stmt := range []string{
		`CREATE TABLE feeds (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			url TEXT NOT NULL UNIQUE,
			title TEXT NOT NULL DEFAULT '',
			site_url TEXT NOT NULL DEFAULT '',
			last_fetched_at INTEGER,
			last_error TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			feed_id INTEGER NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
			guid TEXT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			link TEXT NOT NULL DEFAULT '',
			author TEXT NOT NULL DEFAULT '',
			published_at INTEGER NOT NULL DEFAULT 0,
			content_html TEXT NOT NULL DEFAULT '',
			is_read INTEGER NOT NULL DEFAULT 0,
			UNIQUE(feed_id, guid)
		)`,
	} {
		_, err := db.Exec(stmt)
		require.NoError(t, err)
	}
	_, err = db.Exec(`INSERT INTO feeds (url) VALUES (?)`, "https://legacy.example/feed")
	require.NoError(t, err)
	older := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)
	newest := time.Date(2024, 5, 9, 10, 0, 0, 0, time.UTC)
	for _, e := range []struct {
		guid string
		at   int64
	}{
		{"older", older.Unix()},
		{"newest", newest.Unix()},
		{"undated", 0},
	} {
		_, err = db.Exec(`INSERT INTO entries (feed_id, guid, published_at) VALUES (1, ?, ?)`, e.guid, e.at)
		require.NoError(t, err)
	}
	require.NoError(t, db.Close())

	s, err := store.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	got, err := s.GetFeed(context.Background(), 1)
	require.NoError(t, err)
	assert.True(t, got.Watermark.Equal(newest),
		"watermark backfilled from the newest cached entry, got %v", got.Watermark)
	assert.Equal(t, "https://legacy.example/feed", got.URL, "row copied by the rebuild")
	assert.Empty(t, got.Name, "rebuild adds the name column")
	assert.Empty(t, got.Filter, "rebuild adds the filter column")

	// The entries table also predates the starred column; reading it
	// back proves the migration added it (the scan needs it).
	legacy, err := s.ListEntries(context.Background(), store.EntryFilter{FeedID: 1})
	require.NoError(t, err)
	require.Len(t, legacy, 3)
	for _, e := range legacy {
		assert.False(t, e.Starred, "legacy rows start unstarred")
	}

	// The old table was unique on url alone; the rebuilt one is
	// unique on (url, name, filter), so the same URL can be
	// subscribed again under different settings.
	_, err = s.AddFeed(context.Background(), store.FeedDraft{
		URL:  "https://legacy.example/feed",
		Name: "Second subscription",
	})
	require.NoError(t, err, "unique(url) must be gone after the rebuild")
	feeds, err := s.ListFeeds(context.Background())
	require.NoError(t, err)
	assert.Len(t, feeds, 2)
}

// The content-flag column arrives through the rebuild path: an
// existing subscription keeps its name and filter (the rebuild copies
// them — only a pre-subscription table has none), starts with the
// flag off, and uniqueness grows to four columns so the same triple
// may exist once per match mode.
func TestOpen_MissingFilterContent_RebuildPreservesSubscriptions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	// The released feeds shape: name and filter exist, the content
	// flag and its uniqueness column do not.
	for _, stmt := range []string{
		`CREATE TABLE feeds (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			url TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			"filter" TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			site_url TEXT NOT NULL DEFAULT '',
			last_fetched_at INTEGER,
			last_error TEXT NOT NULL DEFAULT '',
			watermark INTEGER NOT NULL DEFAULT 0,
			folder_id INTEGER NOT NULL DEFAULT 1,
			UNIQUE(url, name, "filter")
		)`,
		`CREATE TABLE entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			feed_id INTEGER NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
			guid TEXT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			link TEXT NOT NULL DEFAULT '',
			author TEXT NOT NULL DEFAULT '',
			published_at INTEGER NOT NULL DEFAULT 0,
			content_html TEXT NOT NULL DEFAULT '',
			is_read INTEGER NOT NULL DEFAULT 0,
			starred INTEGER NOT NULL DEFAULT 0,
			UNIQUE(feed_id, guid)
		)`,
	} {
		_, err := db.Exec(stmt)
		require.NoError(t, err)
	}
	_, err = db.Exec(`INSERT INTO feeds (url, name, "filter") VALUES (?, 'News', 'go')`,
		"https://example.com/feed.xml")
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO entries (feed_id, guid, title) VALUES (1, 'g1', 'Hello')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	s, err := store.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	got, err := s.GetFeed(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, "News", got.Name, "the rebuild copies the name, it does not blank it")
	assert.Equal(t, "go", got.Filter, "the rebuild copies the filter")
	assert.False(t, got.FilterContent, "existing feeds keep the flag off (migration is inert)")

	entries, err := s.ListEntries(context.Background(), store.EntryFilter{FeedID: 1})
	require.NoError(t, err)
	require.Len(t, entries, 1, "entries keep pointing at their feed")

	// Same triple, other match mode: now a distinct subscription.
	_, err = s.AddFeed(context.Background(), store.FeedDraft{
		URL: "https://example.com/feed.xml", Name: "News", Filter: "go", FilterContent: true,
	})
	require.NoError(t, err, "uniqueness must include the content flag")
	_, err = s.AddFeed(context.Background(), store.FeedDraft{
		URL: "https://example.com/feed.xml", Name: "News", Filter: "go",
	})
	require.ErrorIs(t, err, store.ErrFeedExists, "the original triple still collides")
}
