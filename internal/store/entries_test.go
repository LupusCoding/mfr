package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/store"
)

func TestUpsertEntries_RoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	pub := time.Date(2024, 5, 1, 10, 30, 0, 0, time.UTC)
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{
		GUID:        "g1",
		Title:       "Hello",
		Link:        "https://example.com/1",
		Author:      "Ada",
		PublishedAt: pub,
		ContentHTML: "<p>Hi</p>",
	}}))

	entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	require.Len(t, entries, 1)
	got := entries[0]
	assert.NotZero(t, got.ID)
	assert.Equal(t, feed.ID, got.FeedID)
	assert.Equal(t, "g1", got.GUID)
	assert.Equal(t, "Hello", got.Title)
	assert.Equal(t, "https://example.com/1", got.Link)
	assert.Equal(t, "Ada", got.Author)
	assert.True(t, got.PublishedAt.Equal(pub))
	assert.Equal(t, "<p>Hi</p>", got.ContentHTML)
	assert.False(t, got.IsRead, "new entries start unread")
	assert.False(t, got.Starred, "new entries start unstarred")
}

func TestSetStarred_TogglesStarState(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "g1"}}))
	id := idOf(t, listEntries(t, s, store.EntryFilter{FeedID: feed.ID}), "g1")

	require.NoError(t, s.SetStarred(ctx, id, true))
	got, err := s.GetEntry(ctx, id)
	require.NoError(t, err)
	assert.True(t, got.Starred)

	require.NoError(t, s.SetStarred(ctx, id, false))
	got, err = s.GetEntry(ctx, id)
	require.NoError(t, err)
	assert.False(t, got.Starred)
}

func TestSetStarred_UnknownID_SkippedWithoutError(t *testing.T) {
	require.NoError(t, newTestStore(t).SetStarred(context.Background(), 999, true))
}

// A starred entry survives retention: the reader flagged it as worth
// having, so pruning must not delete it even when it is old.
func TestPruneEntries_KeepsStarredEntries(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	day := func(d int) time.Time { return time.Date(2024, 5, d, 0, 0, 0, 0, time.UTC) }
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
		{GUID: "old-unstarred", Title: "Old unstarred", PublishedAt: day(1)},
		{GUID: "old-starred", Title: "Old starred", PublishedAt: day(1)},
	}))
	entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	require.NoError(t, s.SetStarred(ctx, idOf(t, entries, "old-starred"), true))

	n, err := s.PruneEntries(ctx, day(10))
	require.NoError(t, err)
	assert.EqualValues(t, 1, n, "only the unstarred old entry is deleted")

	remaining := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	require.Len(t, remaining, 1)
	assert.Equal(t, "Old starred", remaining[0].Title)
	assert.True(t, remaining[0].Starred)
}

// published_at is written once: undated entries are stamped with the
// pull time, and a later sync must never move that stamp — or the
// entry would stay at the top of the list and never age out of
// retention.
func TestUpsertEntries_PublishedAtWrittenOnce(t *testing.T) {
	first := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)
	second := time.Date(2024, 6, 2, 9, 30, 0, 0, time.UTC)
	tests := []struct {
		name  string
		first time.Time
		next  time.Time
		want  time.Time
	}{
		{"undated row is healed by the next date", time.Time{}, first, first},
		{"a later correction is ignored", first, second, first},
		{"a missing date does not clear it", first, time.Time{}, first},
		{"the same date is kept", first, first, first},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s := newTestStore(t)
			feed := seedFeed(t, s)

			require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "g1", PublishedAt: tt.first}}))
			require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "g1", Title: "refreshed", PublishedAt: tt.next}}))

			entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
			require.Len(t, entries, 1)
			assert.True(t, entries[0].PublishedAt.Equal(tt.want),
				"got %v, want %v", entries[0].PublishedAt, tt.want)
			assert.Equal(t, "refreshed", entries[0].Title, "other fields still refresh")
		})
	}
}

func TestPruneEntries_DeletesOnlyEntriesOlderThanCutoff(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	day := func(d int) time.Time { return time.Date(2024, 5, d, 0, 0, 0, 0, time.UTC) }
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
		{GUID: "old", Title: "Old", PublishedAt: day(1)},
		{GUID: "edge", Title: "Edge", PublishedAt: day(10)},
		{GUID: "new", Title: "New", PublishedAt: day(20)},
		{GUID: "undated", Title: "Undated"}, // published_at 0: age unknown, keep
	}))

	n, err := s.PruneEntries(ctx, day(10))
	require.NoError(t, err)
	assert.EqualValues(t, 1, n, "only the strictly older entry is deleted")

	remaining := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	titles := make([]string, 0, len(remaining))
	for _, e := range remaining {
		titles = append(titles, e.Title)
	}
	assert.ElementsMatch(t, []string{"Edge", "New", "Undated"}, titles)
}

func TestUpsertEntries_UpdatesExistingWithoutResettingRead(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "g1", Title: "Old"}}))
	entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	require.NoError(t, s.MarkRead(ctx, []int64{idOf(t, entries, "g1")}, true))

	// Re-sync with refreshed content.
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
		{GUID: "g1", Title: "New"},
		{GUID: "g2", Title: "Fresh"},
	}))

	entries = listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	require.Len(t, entries, 2)

	byGUID := map[string]store.Entry{}
	for _, e := range entries {
		byGUID[e.GUID] = e
	}
	assert.Equal(t, "New", byGUID["g1"].Title, "existing entry refreshed")
	assert.True(t, byGUID["g1"].IsRead, "re-sync must not reset read state")
	assert.Equal(t, "Fresh", byGUID["g2"].Title)
	assert.False(t, byGUID["g2"].IsRead, "new entry starts unread")
}

func TestUpsertEntries_RejectsEmptyGUIDAtomically(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	err := s.UpsertEntries(ctx, feed.ID, []store.Entry{
		{GUID: "valid", Title: "Kept?"},
		{GUID: "", Title: "No guid"},
	})
	require.ErrorIs(t, err, store.ErrEmptyGUID)

	assert.Empty(t, listEntries(t, s, store.EntryFilter{FeedID: feed.ID}),
		"failed batch must roll back")
}

func TestUpsertEntries_UnknownFeed_Errors(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	// Guards the foreign_keys pragma: without it this would silently
	// create an orphaned entry.
	err := s.UpsertEntries(ctx, 999, []store.Entry{{GUID: "g1"}})
	require.Error(t, err)
}

func TestUpsertEntries_EmptyBatch_NoError(t *testing.T) {
	s := newTestStore(t)

	require.NoError(t, s.UpsertEntries(context.Background(), 1, nil))
}

func TestListEntries_FilterCombinations(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	feed1 := seedFeed(t, s)
	feed2, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://other.example/feed"})
	require.NoError(t, err)

	day := func(d int) time.Time { return time.Date(2024, 5, d, 0, 0, 0, 0, time.UTC) }
	require.NoError(t, s.UpsertEntries(ctx, feed1.ID, []store.Entry{
		{GUID: "a", Title: "A", PublishedAt: day(1)},
		{GUID: "b", Title: "B", PublishedAt: day(2)},
		{GUID: "c", Title: "C", PublishedAt: day(3)},
	}))
	require.NoError(t, s.UpsertEntries(ctx, feed2.ID, []store.Entry{
		{GUID: "d", Title: "D", PublishedAt: day(4)},
	}))

	// Mark "A" read so the unread filter has something to exclude.
	all := listEntries(t, s, store.EntryFilter{FeedID: feed1.ID})
	require.NoError(t, s.MarkRead(ctx, []int64{idOf(t, all, "a")}, true))

	tests := []struct {
		name   string
		filter store.EntryFilter
		want   []string // guids, newest first
	}{
		{"all entries", store.EntryFilter{}, []string{"d", "c", "b", "a"}},
		{"by feed", store.EntryFilter{FeedID: feed1.ID}, []string{"c", "b", "a"}},
		{"unread only", store.EntryFilter{UnreadOnly: true}, []string{"d", "c", "b"}},
		{"feed and unread", store.EntryFilter{FeedID: feed1.ID, UnreadOnly: true}, []string{"c", "b"}},
		{"limit", store.EntryFilter{Limit: 2}, []string{"d", "c"}},
		{"offset", store.EntryFilter{Offset: 1}, []string{"c", "b", "a"}},
		{"limit and offset", store.EntryFilter{Limit: 2, Offset: 1}, []string{"c", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries := listEntries(t, s, tt.filter)
			got := make([]string, 0, len(entries))
			for _, e := range entries {
				got = append(got, e.GUID)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestListEntries_SameTime_OrdersByNewestInsert(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	same := time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
		{GUID: "first", PublishedAt: same},
		{GUID: "second", PublishedAt: same},
		{GUID: "third", PublishedAt: same},
	}))

	entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	require.Len(t, entries, 3)
	assert.Equal(t, "third", entries[0].GUID)
	assert.Equal(t, "second", entries[1].GUID)
	assert.Equal(t, "first", entries[2].GUID)
}

func TestGetEntry_RoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "g1", Title: "Hello"}}))
	seeded := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})

	got, err := s.GetEntry(ctx, seeded[0].ID)
	require.NoError(t, err)
	assert.Equal(t, seeded[0], *got)
}

func TestGetEntry_UnknownID_NotFound(t *testing.T) {
	s := newTestStore(t)

	_, err := s.GetEntry(context.Background(), 999)
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestMarkRead_TogglesReadState(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "g1"}}))
	entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	id := entries[0].ID

	require.NoError(t, s.MarkRead(ctx, []int64{id}, true))
	got, err := s.GetEntry(ctx, id)
	require.NoError(t, err)
	assert.True(t, got.IsRead)

	require.NoError(t, s.MarkRead(ctx, []int64{id}, false))
	got, err = s.GetEntry(ctx, id)
	require.NoError(t, err)
	assert.False(t, got.IsRead)
}

func TestMarkRead_EmptyIDs_NoError(t *testing.T) {
	s := newTestStore(t)

	require.NoError(t, s.MarkRead(context.Background(), nil, true))
}

func TestMarkRead_UnknownID_SkippedWithoutError(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)

	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "g1"}}))
	require.NoError(t, s.MarkRead(ctx, []int64{999}, true))

	entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	assert.False(t, entries[0].IsRead, "existing entry untouched")
}

func TestMarkFeedRead_AllFeedEntriesRead_OtherFeedUntouched(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)
	other, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://other.example/feed"})
	require.NoError(t, err)

	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{
		{GUID: "a"}, {GUID: "b"}, {GUID: "c"},
	}))
	require.NoError(t, s.UpsertEntries(ctx, other.ID, []store.Entry{{GUID: "x"}}))
	entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	require.NoError(t, s.MarkRead(ctx, []int64{idOf(t, entries, "a")}, true))
	// Starring is independent of read state (m11): the bulk mark
	// flips the star's read flag like any other row.
	require.NoError(t, s.SetStarred(ctx, idOf(t, entries, "c"), true))

	require.NoError(t, s.MarkFeedRead(ctx, feed.ID))

	for _, e := range listEntries(t, s, store.EntryFilter{FeedID: feed.ID}) {
		assert.True(t, e.IsRead, "entry %s of the target feed must be read", e.GUID)
	}
	starred, err := s.GetEntry(ctx, idOf(t, entries, "c"))
	require.NoError(t, err)
	assert.True(t, starred.Starred, "starring survives the bulk mark")
	otherEntries := listEntries(t, s, store.EntryFilter{FeedID: other.ID})
	assert.False(t, otherEntries[0].IsRead, "another feed must stay untouched")
}

func TestMarkFeedRead_AlreadyRead_NoError(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "a"}}))
	entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	require.NoError(t, s.MarkRead(ctx, []int64{idOf(t, entries, "a")}, true))

	require.NoError(t, s.MarkFeedRead(ctx, feed.ID)) // nothing unread left

	got, err := s.GetEntry(ctx, entries[0].ID)
	require.NoError(t, err)
	assert.True(t, got.IsRead)
}

func TestMarkFeedRead_UnknownFeed_NoError(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed := seedFeed(t, s)
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "a"}}))

	require.NoError(t, s.MarkFeedRead(ctx, 999))

	entries := listEntries(t, s, store.EntryFilter{FeedID: feed.ID})
	assert.False(t, entries[0].IsRead, "existing entry untouched")
}

func TestUnreadCounts_CountsUnreadPerFeed(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	feed1 := seedFeed(t, s)
	feed2, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://other.example/feed"})
	require.NoError(t, err)

	require.NoError(t, s.UpsertEntries(ctx, feed1.ID, []store.Entry{
		{GUID: "a"}, {GUID: "b"}, {GUID: "c"},
	}))
	require.NoError(t, s.UpsertEntries(ctx, feed2.ID, []store.Entry{
		{GUID: "d"},
	}))

	counts, err := s.UnreadCounts(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[int64]int{feed1.ID: 3, feed2.ID: 1}, counts)

	entries := listEntries(t, s, store.EntryFilter{FeedID: feed1.ID})
	require.NoError(t, s.MarkRead(ctx, []int64{idOf(t, entries, "a"), idOf(t, entries, "b")}, true))

	counts, err = s.UnreadCounts(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[int64]int{feed1.ID: 1, feed2.ID: 1}, counts)

	// Fully-read feeds drop out of the map entirely.
	require.NoError(t, s.MarkRead(ctx, []int64{idOf(t, entries, "c")}, true))
	counts, err = s.UnreadCounts(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[int64]int{feed2.ID: 1}, counts)
}

func TestUnreadCounts_NoEntries_ReturnsEmptyMap(t *testing.T) {
	counts, err := newTestStore(t).UnreadCounts(context.Background())
	require.NoError(t, err)
	assert.Empty(t, counts)
}
