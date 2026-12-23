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

// rawCount runs a single-value query directly against the database
// file. The search index is deliberately not exposed by the public
// API, but its consistency (trigger, backfill) is worth pinning from
// the outside.
func rawCount(t *testing.T, path, query string) int {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	var n int
	require.NoError(t, db.QueryRow(query).Scan(&n))
	return n
}

// rawExec runs one statement directly against the database file.
func rawExec(t *testing.T, path, query string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.Exec(query)
	require.NoError(t, err)
}

// guids extracts the entry guids in list order for readable assertions.
// An empty list yields nil so table expectations can use nil.
func guids(entries []store.Entry) []string {
	if len(entries) == 0 {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.GUID)
	}
	return out
}

func TestStripHTML(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"tags removed", "<p>Hello <b>world</b></p>", "Hello world"},
		{"entities decoded", "a &amp; b", "a & b"},
		{"attribute values are not text", `<p class="zebra">x</p>`, "x"},
		{"malformed tail keeps what was read", "<p>unclosed", "unclosed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, store.StripHTML(tt.in))
		})
	}
}

// TestListEntries_QueryMatchesTitleOrBody pins the search semantics:
// quoted prefix terms ANDed across title and stripped body, in normal
// list order, with garbage queries degrading to zero rows instead of
// errors and HTML never counting as text.
func TestListEntries_QueryMatchesTitleOrBody(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	day := func(d int) time.Time { return time.Date(2024, 5, d, 10, 0, 0, 0, time.UTC) }
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
		{GUID: "g1", Title: "Grafana alerting setup", PublishedAt: day(1),
			ContentHTML: `<p class="zebra">dashboards and panels</p>`},
		{GUID: "g2", Title: "Kubernetes weekly", PublishedAt: day(2),
			ContentHTML: "<p>grafana dashboards shipped</p>"},
		{GUID: "g3", Title: "Plain post", PublishedAt: day(3),
			ContentHTML: "<p>quantum computing explained</p>"},
	}))

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"title match, newest first", "grafana", []string{"g2", "g1"}},
		{"body match without title hit", "quantum", []string{"g3"}},
		{"case insensitive", "GRAFANA", []string{"g2", "g1"}},
		{"prefix of a token", "graf", []string{"g2", "g1"}},
		{"terms and across title and body", "grafana weekly", []string{"g2"}},
		{"terms and within the body", "dashboards shipped", []string{"g2"}},
		{"no match", "zzz", nil},
		{"punctuation matches nothing without error", "!!!", nil},
		{"attributes are not text", "zebra", nil},
		{"whitespace query keeps the list", "   ", []string{"g3", "g2", "g1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := listEntries(t, s, store.EntryFilter{Query: tt.query})
			assert.Equal(t, tt.want, guids(got))
		})
	}
}

// TestListEntries_QueryCombinesWithFilters: the search condition is
// ANDed with the ordinary ones, it never replaces them.
func TestListEntries_QueryCombinesWithFilters(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feedA := seedFeed(t, s)
	feedB, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://example.com/two.xml", Title: "Second"})
	require.NoError(t, err)

	day := func(d int) time.Time { return time.Date(2024, 5, d, 10, 0, 0, 0, time.UTC) }
	require.NoError(t, s.UpsertEntries(ctx, feedA.ID, []store.Entry{
		{GUID: "a1", Title: "grafana one", PublishedAt: day(1), IsRead: true},
		{GUID: "a2", Title: "grafana two", PublishedAt: day(2)},
	}))
	require.NoError(t, s.UpsertEntries(ctx, feedB.ID, []store.Entry{
		{GUID: "b1", Title: "grafana three", PublishedAt: day(3)},
	}))

	assert.Equal(t, []string{"b1", "a2", "a1"},
		guids(listEntries(t, s, store.EntryFilter{Query: "grafana"})))
	assert.Equal(t, []string{"a2", "a1"},
		guids(listEntries(t, s, store.EntryFilter{FeedID: feedA.ID, Query: "grafana"})))
	assert.Equal(t, []string{"b1", "a2"},
		guids(listEntries(t, s, store.EntryFilter{UnreadOnly: true, Query: "grafana"})))
}

// TestUpsertEntries_RefreshesSearchIndex: a re-sync that corrects the
// title or the content must move the index with it — stale terms
// disappear, new ones find the entry.
func TestUpsertEntries_RefreshesSearchIndex(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{
		GUID: "g1", Title: "Old title", ContentHTML: "<p>original body</p>",
	}}))
	require.Len(t, listEntries(t, s, store.EntryFilter{Query: "original"}), 1)
	require.Empty(t, listEntries(t, s, store.EntryFilter{Query: "corrected"}))

	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{
		GUID: "g1", Title: "New title", ContentHTML: "<p>corrected body</p>",
	}}))
	assert.Empty(t, listEntries(t, s, store.EntryFilter{Query: "original"}),
		"the stale index row must be replaced, not kept alongside")
	assert.Empty(t, listEntries(t, s, store.EntryFilter{Query: "Old"}))
	assert.Len(t, listEntries(t, s, store.EntryFilter{Query: "corrected"}), 1)
	assert.Len(t, listEntries(t, s, store.EntryFilter{Query: "title"}), 1)
}

// TestSearchIndex_DeletedWithEntries: the AFTER DELETE trigger keeps
// the index in sync with both delete paths — the feed cascade and
// the retention prune. Orphaned index rows would never match
// (AUTOINCREMENT rowids) but would accumulate forever.
func TestSearchIndex_DeletedWithEntries(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	t.Run("feed delete cascades into the index", func(t *testing.T) {
		s, err := store.Open(path)
		require.NoError(t, err)
		feed := seedFeed(t, s)
		require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
			{GUID: "g1", Title: "one"},
			{GUID: "g2", Title: "two"},
		}))
		require.Equal(t, 2, rawCount(t, path, `SELECT COUNT(*) FROM entries_fts`))

		require.NoError(t, s.DeleteFeed(ctx, feed.ID))
		require.NoError(t, s.Close())
		assert.Zero(t, rawCount(t, path, `SELECT COUNT(*) FROM entries_fts`),
			"the delete trigger must fire on ON DELETE CASCADE")
	})

	t.Run("prune removes index rows with the entries", func(t *testing.T) {
		s, err := store.Open(path)
		require.NoError(t, err)
		feed := seedFeed(t, s)
		require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
			{GUID: "old", Title: "ancient", PublishedAt: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)},
			{GUID: "new", Title: "recent", PublishedAt: time.Now()},
		}))

		n, err := s.PruneEntries(ctx, time.Now().Add(-30*24*time.Hour))
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		require.NoError(t, s.Close())
		assert.Equal(t, 1, rawCount(t, path, `SELECT COUNT(*) FROM entries_fts`))
	})
}

// TestOpen_BackfillsSearchIndex: a database from before this feature
// has entries but no index rows; opening it fills the index (title
// plus stripped body), and a second open skips the now-equal counts
// without duplicating anything.
func TestOpen_BackfillsSearchIndex(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	s, err := store.Open(path)
	require.NoError(t, err)
	feed := seedFeed(t, s)
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
		{GUID: "g1", Title: "Grafana guide", ContentHTML: "<p>dashboards</p>"},
		{GUID: "g2", Title: "Other"},
	}))
	require.NoError(t, s.Close())

	// Simulate the pre-search-index state: entries exist, index empty.
	rawExec(t, path, `DELETE FROM entries_fts`)

	s, err = store.Open(path)
	require.NoError(t, err)
	assert.Len(t, listEntries(t, s, store.EntryFilter{Query: "grafana"}), 1)
	assert.Len(t, listEntries(t, s, store.EntryFilter{Query: "dashboards"}), 1,
		"the backfill indexes stripped body text, not raw HTML")
	require.NoError(t, s.Close())
	assert.Equal(t, 2, rawCount(t, path, `SELECT COUNT(*) FROM entries_fts`))

	// Counts now match: the next open takes the fast path.
	s, err = store.Open(path)
	require.NoError(t, err)
	assert.Len(t, listEntries(t, s, store.EntryFilter{Query: "grafana"}), 1)
	require.NoError(t, s.Close())
	assert.Equal(t, 2, rawCount(t, path, `SELECT COUNT(*) FROM entries_fts`),
		"the skip path must not insert duplicates")
}
