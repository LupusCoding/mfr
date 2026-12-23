package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/api"
	"github.com/lupuscoding/mfr/internal/config"
	"github.com/lupuscoding/mfr/internal/store"
)

// fakeRepo is an in-memory repository recording the calls it receives.
type fakeRepo struct {
	feeds   []store.Feed
	counts  map[int64]int
	entries []store.Entry
	entry   *store.Entry

	listErr        error
	countsErr      error
	entryErr       error
	addErr         error
	listEntriesErr error

	addedURL       string
	addedTitle     string
	addedSite      string
	addedName      string
	addedFilter    string
	addedContent   bool
	addedFolders   []int64 // one per AddFeed call, in order
	updatedID      int64
	updatedName    string
	updatedFilter  string
	updatedFolder  int64
	updatedContent bool
	updateErr      error
	deletedID      int64
	gotFilter      store.EntryFilter
	markedIDs      []int64
	markedRead     bool
	markedFeedID   int64
	markFeedErr    error
	starredID      int64
	starred        bool
	exists         map[string]bool // URLs whose AddFeed fails with ErrFeedExists

	folders         []store.Folder
	folderErr       error
	createdFolders  []folderCall // one per CreateFolder call, in order
	nextFolderID    int64        // CreateFolder hands out 1, 2, ...
	createFolderErr error
	renamedID       int64
	renamedName     string
	renameFolderErr error
	deletedFolderID int64
	deletedFeeds    int64
	deleteFolderErr error
	countedID       int64
	countedFeeds    int64
	countFolderErr  error
}

// folderCall records one CreateFolder invocation.
type folderCall struct {
	parent int64
	name   string
}

func (f *fakeRepo) ListFeeds(context.Context) ([]store.Feed, error) {
	return f.feeds, f.listErr
}

func (f *fakeRepo) UnreadCounts(context.Context) (map[int64]int, error) {
	return f.counts, f.countsErr
}

func (f *fakeRepo) AddFeed(_ context.Context, d store.FeedDraft) (*store.Feed, error) {
	f.addedURL, f.addedTitle, f.addedSite = d.URL, d.Title, d.SiteURL
	f.addedName, f.addedFilter, f.addedContent = d.Name, d.Filter, d.FilterContent
	f.addedFolders = append(f.addedFolders, d.FolderID)
	if f.addErr != nil {
		return nil, f.addErr
	}
	if f.exists[d.URL] {
		return nil, store.ErrFeedExists
	}
	return &store.Feed{
		ID: 42, URL: d.URL, Title: d.Title, SiteURL: d.SiteURL,
		Name: d.Name, Filter: d.Filter, FilterContent: d.FilterContent, FolderID: d.FolderID,
	}, nil
}

func (f *fakeRepo) UpdateFeed(_ context.Context, id int64, name, filter string, folderID int64, filterContent bool) error {
	f.updatedID, f.updatedName, f.updatedFilter = id, name, filter
	f.updatedFolder, f.updatedContent = folderID, filterContent
	return f.updateErr
}

func (f *fakeRepo) DeleteFeed(_ context.Context, id int64) error {
	f.deletedID = id
	return nil
}

func (f *fakeRepo) ListFolders(context.Context) ([]store.Folder, error) {
	return f.folders, f.folderErr
}

func (f *fakeRepo) CreateFolder(_ context.Context, parentID int64, name string) (*store.Folder, error) {
	f.createdFolders = append(f.createdFolders, folderCall{parent: parentID, name: name})
	if f.createFolderErr != nil {
		return nil, f.createFolderErr
	}
	f.nextFolderID++
	return &store.Folder{ID: f.nextFolderID, ParentID: parentID, Name: name}, nil
}

func (f *fakeRepo) RenameFolder(_ context.Context, id int64, name string) error {
	f.renamedID, f.renamedName = id, name
	return f.renameFolderErr
}

func (f *fakeRepo) DeleteFolder(_ context.Context, id int64) (int64, error) {
	f.deletedFolderID = id
	return f.deletedFeeds, f.deleteFolderErr
}

func (f *fakeRepo) CountFolderFeeds(_ context.Context, id int64) (int64, error) {
	f.countedID = id
	return f.countedFeeds, f.countFolderErr
}

func (f *fakeRepo) ListEntries(_ context.Context, filter store.EntryFilter) ([]store.Entry, error) {
	f.gotFilter = filter
	return f.entries, f.listEntriesErr
}

func (f *fakeRepo) GetEntry(context.Context, int64) (*store.Entry, error) {
	if f.entryErr != nil {
		return nil, f.entryErr
	}
	return f.entry, nil
}

func (f *fakeRepo) MarkRead(_ context.Context, ids []int64, read bool) error {
	f.markedIDs, f.markedRead = ids, read
	return nil
}

func (f *fakeRepo) MarkFeedRead(_ context.Context, feedID int64) error {
	f.markedFeedID = feedID
	return f.markFeedErr
}

func (f *fakeRepo) SetStarred(_ context.Context, id int64, starred bool) error {
	f.starredID, f.starred = id, starred
	return nil
}

// dispatch mirrors how the webview delivers a call: arguments are
// JSON-encoded and arrive as raw messages.
func dispatch(t *testing.T, a *api.API, method string, args ...any) (any, error) {
	t.Helper()
	raw := make([]json.RawMessage, 0, len(args))
	for _, arg := range args {
		b, err := json.Marshal(arg)
		require.NoError(t, err)
		raw = append(raw, b)
	}
	return a.Dispatch(method, raw...)
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func TestDispatch_ListFeeds_MergesUnreadCounts(t *testing.T) {
	repo := &fakeRepo{
		feeds: []store.Feed{
			{
				ID: 1, URL: "https://a.example/feed", Title: "A",
				SiteURL: "https://a.example", Name: "Custom", Filter: "go",
			},
			{
				ID:            2,
				URL:           "https://b.example/feed",
				LastFetchedAt: time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC),
				LastError:     "503 Service Unavailable",
			},
		},
		counts: map[int64]int{2: 5},
	}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "listFeeds")
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"feeds": [
			{"id": 1, "url": "https://a.example/feed", "name": "Custom", "filter": "go", "filterContent": false, "title": "A", "siteUrl": "https://a.example", "unread": 0, "folderId": 0},
			{"id": 2, "url": "https://b.example/feed", "title": "", "lastFetchedAt": "2024-05-01T12:00:00Z", "lastError": "503 Service Unavailable", "unread": 5, "folderId": 0, "filterContent": false}
		]
	}`, mustJSON(t, res))
}

func TestDispatch_ListFeeds_RepositoryError_Propagates(t *testing.T) {
	want := errors.New("db down")
	a := api.New(context.Background(), &fakeRepo{listErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "listFeeds")

	require.ErrorIs(t, err, want)
}

func TestDispatch_ListEntries_PassesFilterAndShapesJSON(t *testing.T) {
	repo := &fakeRepo{
		entries: []store.Entry{{
			ID:          7,
			FeedID:      1,
			GUID:        "g1",
			Title:       "Hello",
			Link:        "https://x.example/1",
			Author:      "Ada",
			PublishedAt: time.Date(2024, 4, 1, 10, 0, 0, 0, time.UTC),
			IsRead:      true,
			Starred:     true,
		}},
	}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "listEntries", map[string]any{
		"feedId": 1, "unreadOnly": true, "query": "grafana", "limit": 20, "offset": 5,
	})
	require.NoError(t, err)
	assert.Equal(t, store.EntryFilter{FeedID: 1, UnreadOnly: true, Query: "grafana", Limit: 20, Offset: 5}, repo.gotFilter)
	assert.JSONEq(t, `{"entries": [{
		"id": 7, "feedId": 1, "title": "Hello",
		"link": "https://x.example/1", "author": "Ada",
		"publishedAt": "2024-04-01T10:00:00Z", "isRead": true, "starred": true
	}]}`, mustJSON(t, res))
}

func TestSyncStatus_ReflectsLastReportedSync(t *testing.T) {
	notified := make(chan string, 1)
	a := api.New(context.Background(), &fakeRepo{}, &stubSyncer{}, nil, func(event, _ string) {
		notified <- event
	}, nil)

	// Never synced: no timestamp yet.
	res, err := dispatch(t, a, "syncStatus")
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, mustJSON(t, res))

	// A reported sync fills it in (and still notifies the UI).
	a.NotifySyncDone(nil)
	assert.Equal(t, "sync-done", <-notified)

	res, err = dispatch(t, a, "syncStatus")
	require.NoError(t, err)
	var out struct {
		LastSyncedAt string `json:"lastSyncedAt"`
	}
	require.NoError(t, json.Unmarshal([]byte(mustJSON(t, res)), &out))
	assert.NotEmpty(t, out.LastSyncedAt)
}

func TestDispatch_UnknownMethod_Errors(t *testing.T) {
	a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "frobnicate")

	require.ErrorContains(t, err, "unknown method")
}

func TestDispatch_MissingArgument_Errors(t *testing.T) {
	a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "getEntry")

	require.ErrorContains(t, err, "missing argument")
}

func TestDispatch_GetEntry_SanitizesHTML(t *testing.T) {
	repo := &fakeRepo{
		entry: &store.Entry{
			ID:     3,
			FeedID: 1,
			Title:  "x",
			ContentHTML: `<p onclick="steal()">Hi</p>` +
				`<script>alert(1)</script>` +
				`<a href="javascript:evil()">bad</a>` +
				`<img src="https://ok.example/p.png">`,
		},
	}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "getEntry", int64(3))
	require.NoError(t, err)

	var out struct {
		Entry struct {
			ID          int64  `json:"id"`
			Title       string `json:"title"`
			ContentHTML string `json:"contentHtml"`
		} `json:"entry"`
	}
	require.NoError(t, json.Unmarshal([]byte(mustJSON(t, res)), &out))
	assert.Equal(t, int64(3), out.Entry.ID)
	assert.NotContains(t, out.Entry.ContentHTML, "<script")
	assert.NotContains(t, out.Entry.ContentHTML, "onclick")
	assert.NotContains(t, out.Entry.ContentHTML, "javascript:")
	assert.Contains(t, out.Entry.ContentHTML, "<p>Hi</p>")
	assert.Contains(t, out.Entry.ContentHTML, `src="https://ok.example/p.png"`)
}

func TestDispatch_GetEntry_RepositoryError_Propagates(t *testing.T) {
	want := store.ErrNotFound
	a := api.New(context.Background(), &fakeRepo{entryErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "getEntry", int64(99))

	require.ErrorIs(t, err, want)
}

func TestDispatch_AddFeed_PassesSettings(t *testing.T) {
	repo := &fakeRepo{}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "addFeed", "https://new.example/feed", "Go blog", "golang", int64(3), true)
	require.NoError(t, err)
	assert.Equal(t, "https://new.example/feed", repo.addedURL)
	assert.Equal(t, "Go blog", repo.addedName)
	assert.Equal(t, "golang", repo.addedFilter)
	assert.True(t, repo.addedContent, "the content-match flag must reach the store")
	assert.Equal(t, []int64{3}, repo.addedFolders, "the folder id must reach the store")
	assert.JSONEq(t, `{"feed": {"id": 42, "url": "https://new.example/feed",
		"name": "Go blog", "filter": "golang", "filterContent": true,
		"title": "", "unread": 0, "folderId": 3}}`, mustJSON(t, res))
}

// The UI explains a duplicate subscription by matching the error
// message (the bridge delivers errors as text), so the phrase must
// survive wrapping through the API.
func TestDispatch_AddFeed_Duplicate_ErrorMessageRecognizableByUI(t *testing.T) {
	repo := &fakeRepo{exists: map[string]bool{"https://dup.example/feed": true}}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	_, err := dispatch(t, a, "addFeed", "https://dup.example/feed", "", "", int64(1), false)

	require.ErrorIs(t, err, store.ErrFeedExists)
	assert.Contains(t, err.Error(), "feed already exists",
		"web/app.js matches this phrase to show the duplicate toast")
}

func TestDispatch_UpdateFeed_PassesIDNameFilterFolderContent(t *testing.T) {
	repo := &fakeRepo{}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "updateFeed", int64(7), "Renamed", "golang", int64(4), true)
	require.NoError(t, err)
	assert.Nil(t, res)
	assert.Equal(t, int64(7), repo.updatedID)
	assert.Equal(t, "Renamed", repo.updatedName)
	assert.Equal(t, "golang", repo.updatedFilter)
	assert.Equal(t, int64(4), repo.updatedFolder, "the folder id must reach the store")
	assert.True(t, repo.updatedContent, "the content-match flag must reach the store")
}

func TestDispatch_UpdateFeed_StoreError_Propagates(t *testing.T) {
	want := store.ErrFeedExists
	a := api.New(context.Background(), &fakeRepo{updateErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "updateFeed", int64(7), "x", "", int64(1), false)

	require.ErrorIs(t, err, want)
}

func TestDispatch_RemoveFeed_PassesID(t *testing.T) {
	repo := &fakeRepo{}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "removeFeed", int64(9))
	require.NoError(t, err)
	assert.Equal(t, int64(9), repo.deletedID)
	assert.Nil(t, res)
}

func TestDispatch_MarkRead_PassesIDsAndFlag(t *testing.T) {
	tests := []struct {
		name string
		ids  []int64
		read bool
	}{
		{"mark read", []int64{3, 4}, true},
		{"mark unread", []int64{7}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{}
			a := api.New(context.Background(), repo, nil, nil, nil, nil)

			_, err := dispatch(t, a, "markRead", tt.ids, tt.read)
			require.NoError(t, err)
			assert.Equal(t, tt.ids, repo.markedIDs)
			assert.Equal(t, tt.read, repo.markedRead)
		})
	}
}

func TestDispatch_MarkFeedRead_PassesFeedID(t *testing.T) {
	repo := &fakeRepo{}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	_, err := dispatch(t, a, "markFeedRead", int64(9))

	require.NoError(t, err)
	assert.Equal(t, int64(9), repo.markedFeedID, "the feed id must reach the store")
}

func TestDispatch_MarkFeedRead_RepositoryError_Propagates(t *testing.T) {
	want := store.ErrNotFound
	a := api.New(context.Background(), &fakeRepo{markFeedErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "markFeedRead", int64(99))

	require.ErrorIs(t, err, want)
}

func TestDispatch_StarEntry_PassesIDAndFlag(t *testing.T) {
	tests := []struct {
		name    string
		id      int64
		starred bool
	}{
		{"star", 7, true},
		{"unstar", 7, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{}
			a := api.New(context.Background(), repo, nil, nil, nil, nil)

			res, err := dispatch(t, a, "starEntry", tt.id, tt.starred)
			require.NoError(t, err)
			assert.Nil(t, res)
			assert.Equal(t, tt.id, repo.starredID)
			assert.Equal(t, tt.starred, repo.starred)
		})
	}
}

func TestDispatch_StarEntry_MissingArgument_Errors(t *testing.T) {
	a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "starEntry", int64(7))

	require.ErrorContains(t, err, "missing argument")
}

// fakeOpener records the URLs it is asked to open.
type fakeOpener struct {
	urls []string
	err  error
}

func (f *fakeOpener) open(url string) error {
	f.urls = append(f.urls, url)
	return f.err
}

func TestDispatch_OpenExternal_PassesHTTPURLToOpener(t *testing.T) {
	tests := []string{
		"https://example.com/article?x=1",
		"http://example.com/",
	}
	for _, link := range tests {
		t.Run(link, func(t *testing.T) {
			opener := &fakeOpener{}
			a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, opener.open)

			res, err := dispatch(t, a, "openExternal", link)

			require.NoError(t, err)
			assert.Nil(t, res)
			assert.Equal(t, []string{link}, opener.urls, "the opener receives the URL untouched")
		})
	}
}

// Feed content is untrusted: a javascript: link would execute code
// in the window and file: would read local files, so only http(s)
// with a host may reach the opener.
func TestDispatch_OpenExternal_RejectsNonHTTPURL(t *testing.T) {
	tests := []struct {
		name string
		link string
	}{
		{"javascript scheme", "javascript:alert(1)"},
		{"file scheme", "file:///etc/passwd"},
		{"data scheme", "data:text/html,<script>x</script>"},
		{"relative url", "/article/1"},
		{"missing host", "https:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opener := &fakeOpener{}
			a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, opener.open)

			_, err := dispatch(t, a, "openExternal", tt.link)

			require.Error(t, err)
			assert.Empty(t, opener.urls, "rejected URLs never reach the opener")
		})
	}
}

func TestDispatch_OpenExternal_OpenerErrorPropagates(t *testing.T) {
	want := errors.New("xdg-open failed")
	opener := &fakeOpener{err: want}
	a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, opener.open)

	_, err := dispatch(t, a, "openExternal", "https://example.com/")

	require.ErrorIs(t, err, want)
}

func TestDispatch_OpenExternal_NoOpener_Errors(t *testing.T) {
	a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "openExternal", "https://example.com/")

	require.ErrorContains(t, err, "no opener")
}

func TestDispatch_ImportOPML_AddsNewAndSkipsExisting(t *testing.T) {
	repo := &fakeRepo{exists: map[string]bool{"https://old.example/rss.xml": true}}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)
	doc := `<opml version="2.0"><body>
		<outline text="Old" xmlUrl="https://old.example/rss.xml"/>
		<outline text="New" xmlUrl="https://new.example/feed" htmlUrl="https://new.example"/>
	</body></opml>`

	res, err := dispatch(t, a, "importOPML", doc)
	require.NoError(t, err)
	assert.JSONEq(t, `{"added": 1, "skipped": 1}`, mustJSON(t, res))
	// The last attempted feed carries its OPML metadata into the store.
	assert.Equal(t, "https://new.example/feed", repo.addedURL)
	assert.Equal(t, "New", repo.addedTitle)
	assert.Equal(t, "https://new.example", repo.addedSite)
	assert.Empty(t, repo.addedName, "OPML carries no custom name")
	assert.Empty(t, repo.addedFilter, "OPML carries no filter")
}

func TestDispatch_ImportOPML_Malformed_Errors(t *testing.T) {
	a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "importOPML", `<opml><body><outline`)

	require.ErrorContains(t, err, "parse")
}

func TestDispatch_ImportOPML_StoreError_Propagates(t *testing.T) {
	want := errors.New("db down")
	a := api.New(context.Background(), &fakeRepo{addErr: want}, nil, nil, nil, nil)
	doc := `<opml version="2.0"><body><outline text="X" xmlUrl="https://x.example/feed"/></body></opml>`

	_, err := dispatch(t, a, "importOPML", doc)

	require.ErrorIs(t, err, want)
}

func TestDispatch_ExportOPML_SerializesFeeds(t *testing.T) {
	repo := &fakeRepo{feeds: []store.Feed{
		{ID: 1, URL: "https://a.example/feed", Title: "A", SiteURL: "https://a.example"},
		{ID: 2, URL: "https://b.example/feed", Title: "B"},
	}}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "exportOPML")
	require.NoError(t, err)

	var out struct {
		OPML string `json:"opml"`
	}
	require.NoError(t, json.Unmarshal([]byte(mustJSON(t, res)), &out))
	assert.Contains(t, out.OPML, `<opml version="2.0">`)
	assert.Contains(t, out.OPML, `xmlUrl="https://a.example/feed"`)
	assert.Contains(t, out.OPML, `xmlUrl="https://b.example/feed"`)
	assert.Contains(t, out.OPML, `htmlUrl="https://a.example"`)
}

func TestDispatch_ExportOPML_RepositoryError_Propagates(t *testing.T) {
	want := errors.New("db down")
	a := api.New(context.Background(), &fakeRepo{listErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "exportOPML")

	require.ErrorIs(t, err, want)
}

// blockingSyncer simulates a long-running sync.
type blockingSyncer struct {
	started chan struct{}
	release chan struct{}
	err     error
}

func (s *blockingSyncer) Sync(context.Context) error {
	close(s.started)
	<-s.release
	return s.err
}

type stubSyncer struct{ err error }

func (s *stubSyncer) Sync(context.Context) error { return s.err }

func TestSyncNow_RunsInBackgroundAndNotifies(t *testing.T) {
	notified := make(chan string, 1)
	syncer := &blockingSyncer{started: make(chan struct{}), release: make(chan struct{})}
	a := api.New(context.Background(), &fakeRepo{}, syncer, nil, func(event, data string) {
		notified <- event + "|" + data
	}, nil)

	res, err := dispatch(t, a, "syncNow")
	require.NoError(t, err)
	assert.JSONEq(t, `{"scheduled": true}`, mustJSON(t, res))

	// SyncNow already returned; the sync is still running.
	select {
	case <-syncer.started:
	case <-time.After(5 * time.Second):
		t.Fatal("sync did not start in the background")
	}
	close(syncer.release)

	select {
	case got := <-notified:
		assert.Contains(t, got, "sync-done")
		assert.NotContains(t, got, "error")
	case <-time.After(5 * time.Second):
		t.Fatal("no sync-done notification")
	}
}

func TestSyncNow_ReportsSyncError(t *testing.T) {
	notified := make(chan string, 1)
	a := api.New(context.Background(), &fakeRepo{}, &stubSyncer{err: errors.New("boom")}, nil, func(event, data string) {
		notified <- event + "|" + data
	}, nil)

	_, err := dispatch(t, a, "syncNow")
	require.NoError(t, err)

	select {
	case got := <-notified:
		assert.Contains(t, got, "sync-done")
		assert.Contains(t, got, `"error":"boom"`)
	case <-time.After(5 * time.Second):
		t.Fatal("no sync-done notification")
	}
}

// fakeSettings is an in-memory settings store recording saves.
type fakeSettings struct {
	cfg     config.Config
	saved   *config.Config
	saveErr error
	wakes   int
	wake    chan struct{}
}

func (f *fakeSettings) Get() config.Config { return f.cfg }

func (f *fakeSettings) Save(cfg config.Config) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saved = &cfg
	f.cfg = cfg
	f.wakes++
	return nil
}

func (f *fakeSettings) Wake() <-chan struct{} { return f.wake }

func TestSettingsGet_ReturnsEffectiveValues(t *testing.T) {
	st := &fakeSettings{cfg: config.Config{SyncIntervalMinutes: 5, RetentionDays: 60, Theme: "dark"}}
	a := api.New(context.Background(), &fakeRepo{}, nil, st, nil, nil)

	res, err := dispatch(t, a, "settingsGet")
	require.NoError(t, err)
	assert.JSONEq(t, `{"syncIntervalMinutes":5,"retentionDays":60,"theme":"dark","loadOldEntries":false,"filterContentByDefault":false}`, mustJSON(t, res))
}

func TestSettingsGet_NoStore_Errors(t *testing.T) {
	a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "settingsGet")
	require.Error(t, err)
}

func TestSettingsSave_PersistsAndReturnsCurrentSettings(t *testing.T) {
	st := &fakeSettings{cfg: config.Config{SyncIntervalMinutes: 15, RetentionDays: 30, Theme: "dark"}}
	a := api.New(context.Background(), &fakeRepo{}, nil, st, nil, nil)

	res, err := dispatch(t, a, "settingsSave", map[string]any{
		"syncIntervalMinutes":    5,
		"retentionDays":          60,
		"loadOldEntries":         true,
		"filterContentByDefault": true,
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{"syncIntervalMinutes":5,"retentionDays":60,"theme":"dark","loadOldEntries":true,"filterContentByDefault":true}`, mustJSON(t, res))
	require.NotNil(t, st.saved)
	assert.Equal(t, 5, st.saved.SyncIntervalMinutes)
	assert.Equal(t, "dark", st.saved.Theme, "a modal save must not reset the theme")
	assert.True(t, st.saved.LoadOldEntries, "the backfill checkbox round-trips")
	assert.True(t, st.saved.FilterContentByDefault, "the content-default checkbox round-trips")
	assert.Equal(t, 1, st.wakes, "saving must wake the scheduler")
}

func TestSettingsSave_InvalidSettings_ErrorPropagates(t *testing.T) {
	want := errors.New("retentionDays must be between 1 and 90")
	st := &fakeSettings{saveErr: want}
	a := api.New(context.Background(), &fakeRepo{}, nil, st, nil, nil)

	_, err := dispatch(t, a, "settingsSave", map[string]any{
		"syncIntervalMinutes": 5,
		"retentionDays":       999,
	})
	require.ErrorIs(t, err, want)
	assert.Equal(t, 0, st.wakes, "a rejected save must not wake the scheduler")
}

func TestSettingsSave_MalformedArguments_Error(t *testing.T) {
	st := &fakeSettings{}
	a := api.New(context.Background(), &fakeRepo{}, nil, st, nil, nil)

	_, err := dispatch(t, a, "settingsSave", `"not an object"`)
	require.Error(t, err)
	assert.Nil(t, st.saved)
}

func TestSetTheme_PersistsThemeAndKeepsOtherSettings(t *testing.T) {
	st := &fakeSettings{cfg: config.Config{SyncIntervalMinutes: 5, RetentionDays: 60, Theme: "system"}}
	a := api.New(context.Background(), &fakeRepo{}, nil, st, nil, nil)

	res, err := dispatch(t, a, "setTheme", "dark")
	require.NoError(t, err)
	require.NotNil(t, st.saved)
	assert.Equal(t, "dark", st.saved.Theme)
	assert.Equal(t, 5, st.saved.SyncIntervalMinutes, "setTheme must not touch the other settings")
	assert.Equal(t, 60, st.saved.RetentionDays)
	assert.JSONEq(t, `{"syncIntervalMinutes":5,"retentionDays":60,"theme":"dark","loadOldEntries":false,"filterContentByDefault":false}`, mustJSON(t, res))
}

func TestSetTheme_SaveError_Propagates(t *testing.T) {
	want := errors.New(`config: theme must be "system", "light" or "dark", got "neon"`)
	st := &fakeSettings{saveErr: want}
	a := api.New(context.Background(), &fakeRepo{}, nil, st, nil, nil)

	_, err := dispatch(t, a, "setTheme", "neon")

	require.ErrorIs(t, err, want)
	assert.Equal(t, 0, st.wakes, "a rejected theme must not wake the scheduler")
}

func TestSetTheme_NoStore_Errors(t *testing.T) {
	a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "setTheme", "dark")

	require.Error(t, err)
}

func TestSetTheme_MalformedArgument_Error(t *testing.T) {
	st := &fakeSettings{}
	a := api.New(context.Background(), &fakeRepo{}, nil, st, nil, nil)

	_, err := dispatch(t, a, "setTheme", 42)

	require.Error(t, err)
	assert.Nil(t, st.saved)
}
