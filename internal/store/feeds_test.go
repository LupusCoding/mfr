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

	feed, err := s.AddFeed(ctx, "https://example.com/feed.xml", "Example", "https://example.com")
	require.NoError(t, err)
	require.NotZero(t, feed.ID)

	got, err := s.GetFeed(ctx, feed.ID)
	require.NoError(t, err)
	assert.Equal(t, feed.ID, got.ID)
	assert.Equal(t, "https://example.com/feed.xml", got.URL)
	assert.Equal(t, "Example", got.Title)
	assert.Equal(t, "https://example.com", got.SiteURL)
	assert.True(t, got.LastFetchedAt.IsZero(), "never fetched")
	assert.Empty(t, got.LastError)
}

func TestAddFeed_DuplicateURL_ErrFeedExists(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	_, err := s.AddFeed(ctx, "https://example.com/feed.xml", "First", "")
	require.NoError(t, err)

	_, err = s.AddFeed(ctx, "https://example.com/feed.xml", "Second", "")
	require.ErrorIs(t, err, store.ErrFeedExists)

	feeds, err := s.ListFeeds(ctx)
	require.NoError(t, err)
	assert.Len(t, feeds, 1, "duplicate must not create a second feed")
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
		_, err := s.AddFeed(ctx, url, "", "")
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

	feed, err := s.AddFeed(ctx, "https://example.com/feed.xml", "Old title", "https://old.example")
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

	// The entries table also predates the starred column; reading it
	// back proves the migration added it (the scan needs it).
	legacy, err := s.ListEntries(context.Background(), store.EntryFilter{FeedID: 1})
	require.NoError(t, err)
	require.Len(t, legacy, 3)
	for _, e := range legacy {
		assert.False(t, e.Starred, "legacy rows start unstarred")
	}
}
