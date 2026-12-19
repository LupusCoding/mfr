package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/store"
)

// newTestStore returns a store backed by a fresh database in the
// test's temp dir, closed automatically when the test ends.
func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

// seedFeed subscribes a feed with a unique URL and returns it.
func seedFeed(t *testing.T, s *store.Store) *store.Feed {
	t.Helper()
	f, err := s.AddFeed(context.Background(), store.FeedDraft{
		URL:   "https://example.com/feed.xml",
		Title: "Example",
	})
	require.NoError(t, err)
	return f
}

// listEntries returns all entries matching the filter or fails the test.
func listEntries(t *testing.T, s *store.Store, f store.EntryFilter) []store.Entry {
	t.Helper()
	entries, err := s.ListEntries(context.Background(), f)
	require.NoError(t, err)
	return entries
}

// idOf returns the ID of the entry with the given guid.
func idOf(t *testing.T, entries []store.Entry, guid string) int64 {
	t.Helper()
	for _, e := range entries {
		if e.GUID == guid {
			return e.ID
		}
	}
	t.Fatalf("entry %q not found", guid)
	return 0
}
