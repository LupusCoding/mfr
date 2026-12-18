package fetch_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/fetch"
	"github.com/lupuscoding/mfr/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

func TestSync_UpdatesStoreFromRemote(t *testing.T) {
	ctx := context.Background()
	srv := serveFile(t, "rss.xml")
	s := newTestStore(t)

	feed, err := s.AddFeed(ctx, srv.URL, "", "") // title unknown until first sync
	require.NoError(t, err)

	require.NoError(t, fetch.NewSyncer(s, fetch.NewClient()).Sync(ctx))

	got, err := s.GetFeed(ctx, feed.ID)
	require.NoError(t, err)
	assert.Equal(t, "Example News", got.Title, "title discovered on first sync")
	assert.Equal(t, "https://example.com/", got.SiteURL)
	assert.Empty(t, got.LastError)
	assert.False(t, got.LastFetchedAt.IsZero())

	entries, err := s.ListEntries(ctx, store.EntryFilter{FeedID: feed.ID})
	require.NoError(t, err)
	require.Len(t, entries, 3)
	// Newest first: Third was undated and is now stamped with the pull
	// time (today), so it leads; then Second (Apr 2), First (Apr 1).
	assert.Equal(t, "Third article", entries[0].Title)
	assert.Equal(t, "https://example.com/2", entries[1].GUID)
	assert.Equal(t, "https://example.com/1?guid=1", entries[2].GUID)
}

// An entry without a publication date is dated when it is pulled, so
// the retention window can delete it like any other entry instead of
// keeping it forever.
func TestSync_UndatedEntry_DatedAtPullTime(t *testing.T) {
	ctx := context.Background()
	srv := serveFile(t, "rss.xml")
	s := newTestStore(t)
	feed, err := s.AddFeed(ctx, srv.URL, "", "")
	require.NoError(t, err)

	before := time.Now()
	require.NoError(t, fetch.NewSyncer(s, fetch.NewClient()).Sync(ctx))
	after := time.Now()

	entries, err := s.ListEntries(ctx, store.EntryFilter{FeedID: feed.ID})
	require.NoError(t, err)
	var undated *store.Entry
	for i := range entries {
		if entries[i].Title == "Third article" {
			undated = &entries[i]
		}
	}
	require.NotNil(t, undated, "fixture entry missing")
	// published_at has second precision, so compare unix seconds.
	assert.GreaterOrEqual(t, undated.PublishedAt.Unix(), before.Unix())
	assert.LessOrEqual(t, undated.PublishedAt.Unix(), after.Unix())
}

func TestSync_BrokenFeed_DoesNotBlockOthers(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(broken.Close)
	good := serveFile(t, "rss.xml")

	// The broken feed is listed first, so it must not abort the run.
	brokenFeed, err := s.AddFeed(ctx, broken.URL, "", "")
	require.NoError(t, err)
	goodFeed, err := s.AddFeed(ctx, good.URL, "", "")
	require.NoError(t, err)

	require.NoError(t, fetch.NewSyncer(s, fetch.NewClient()).Sync(ctx))

	b, err := s.GetFeed(ctx, brokenFeed.ID)
	require.NoError(t, err)
	assert.Contains(t, b.LastError, "500", "failure recorded on the broken feed")

	g, err := s.GetFeed(ctx, goodFeed.ID)
	require.NoError(t, err)
	assert.Empty(t, g.LastError)
	entries, err := s.ListEntries(ctx, store.EntryFilter{FeedID: goodFeed.ID})
	require.NoError(t, err)
	assert.Len(t, entries, 3, "good feed still synced")
}

func TestSync_EmptyStore_NoError(t *testing.T) {
	require.NoError(t, fetch.NewSyncer(newTestStore(t), fetch.NewClient()).Sync(context.Background()))
}

// Retention keeps storage bounded: old fetched entries never land,
// undated ones always do, and pre-existing old rows are pruned.
func TestSync_RetentionDropsOldEntriesAndPrunesStore(t *testing.T) {
	ctx := context.Background()
	srv := serveFile(t, "rss.xml")
	s := newTestStore(t)
	feed, err := s.AddFeed(ctx, srv.URL, "", "")
	require.NoError(t, err)

	// A row from before the retention window must go away on sync.
	old := store.Entry{
		GUID:        "https://example.com/old",
		Title:       "Ancient",
		PublishedAt: time.Now().AddDate(0, 0, -120),
	}
	require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{old}))

	syncer := fetch.NewSyncer(s, fetch.NewClient(), fetch.WithRetention(
		func() time.Duration { return 30 * 24 * time.Hour },
	))
	require.NoError(t, syncer.Sync(ctx))

	entries, err := s.ListEntries(ctx, store.EntryFilter{FeedID: feed.ID})
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotEqual(t, "Ancient", e.Title, "entry outside the retention window was pruned")
	}
	// The 2024 fixtures are older than 30 days, so only the undated
	// entry survives: age unknown, deleting it would be a guess.
	require.Len(t, entries, 1)
	assert.Equal(t, "Third article", entries[0].Title)
}

// A non-positive retention window means "keep everything".
func TestSync_RetentionDisabled_StoresOldEntries(t *testing.T) {
	ctx := context.Background()
	srv := serveFile(t, "rss.xml")
	s := newTestStore(t)
	feed, err := s.AddFeed(ctx, srv.URL, "", "")
	require.NoError(t, err)

	syncer := fetch.NewSyncer(s, fetch.NewClient(), fetch.WithRetention(
		func() time.Duration { return 0 },
	))
	require.NoError(t, syncer.Sync(ctx))

	entries, err := s.ListEntries(ctx, store.EntryFilter{FeedID: feed.ID})
	require.NoError(t, err)
	assert.Len(t, entries, 3)
}

// failingStore fails ListFeeds; any other call is a test bug.
type failingStore struct{ err error }

func (f *failingStore) ListFeeds(context.Context) ([]store.Feed, error) { return nil, f.err }
func (f *failingStore) UpsertEntries(context.Context, int64, []store.Entry) error {
	panic("unexpected UpsertEntries")
}
func (f *failingStore) SetFeedResult(context.Context, int64, time.Time, string) error {
	panic("unexpected SetFeedResult")
}
func (f *failingStore) UpdateFeedMeta(context.Context, int64, string, string) error {
	panic("unexpected UpdateFeedMeta")
}
func (f *failingStore) PruneEntries(context.Context, time.Time) (int64, error) {
	panic("unexpected PruneEntries")
}

func TestSync_ListFeedsError_Propagates(t *testing.T) {
	want := errors.New("db exploded")

	err := fetch.NewSyncer(&failingStore{err: want}, fetch.NewClient()).Sync(context.Background())

	require.ErrorIs(t, err, want)
}

// signalingStore reports the first ListFeeds call and holds no feeds.
type signalingStore struct{ listed chan struct{} }

func (s *signalingStore) ListFeeds(context.Context) ([]store.Feed, error) {
	select {
	case s.listed <- struct{}{}:
	default:
	}
	return nil, nil
}
func (s *signalingStore) UpsertEntries(context.Context, int64, []store.Entry) error {
	panic("unexpected UpsertEntries")
}
func (s *signalingStore) SetFeedResult(context.Context, int64, time.Time, string) error {
	panic("unexpected SetFeedResult")
}
func (s *signalingStore) UpdateFeedMeta(context.Context, int64, string, string) error {
	panic("unexpected UpdateFeedMeta")
}
func (s *signalingStore) PruneEntries(context.Context, time.Time) (int64, error) {
	panic("unexpected PruneEntries")
}

func TestRun_SyncsInitiallyAndStopsOnCancel(t *testing.T) {
	st := &signalingStore{listed: make(chan struct{}, 1)}
	syncer := fetch.NewSyncer(st, fetch.NewClient())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		syncer.Run(ctx, fetch.Schedule{Next: func() time.Duration { return time.Hour }}) // long interval: only the initial sync runs
		close(done)
	}()

	select {
	case <-st.listed:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not perform the initial sync")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}

func TestRun_ReportsEverySyncToObserver(t *testing.T) {
	st := &signalingStore{listed: make(chan struct{}, 1)}
	syncer := fetch.NewSyncer(st, fetch.NewClient())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	reported := make(chan error, 4)
	go func() {
		syncer.Run(ctx, fetch.Schedule{
			Next:   func() time.Duration { return time.Millisecond },
			OnSync: func(err error) { reported <- err },
		})
		close(done)
	}()

	// The initial sync and at least one ticker-driven sync are reported.
	for i := 0; i < 2; i++ {
		select {
		case err := <-reported:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatalf("sync %d was not reported to the observer", i+1)
		}
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}

// A settings change must shorten the wait without restarting the app:
// the schedule re-reads Next after every wake.
func TestRun_WakeReArmsWithNewInterval(t *testing.T) {
	st := &signalingStore{listed: make(chan struct{}, 1)}
	syncer := fetch.NewSyncer(st, fetch.NewClient())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wake := make(chan struct{})
	interval := time.Hour // first arm: too long for the test to observe
	done := make(chan struct{})
	reported := make(chan error, 4)
	go func() {
		syncer.Run(ctx, fetch.Schedule{
			Next:   func() time.Duration { return interval },
			Wake:   wake,
			OnSync: func(err error) { reported <- err },
		})
		close(done)
	}()

	<-reported // initial sync
	interval = time.Millisecond
	wake <- struct{}{}

	select {
	case err := <-reported:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not re-arm with the new interval after a wake")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}
