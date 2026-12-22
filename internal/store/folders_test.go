package store_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/store"
)

// The root folder is seeded on every Open but never listed: the UI
// shows root feeds at the sidebar top instead.
func TestOpen_SeedsInvisibleRootFolder(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	folders, err := s.ListFolders(ctx)
	require.NoError(t, err)
	assert.Empty(t, folders, "root must not be listed")

	// Usable as a feed's folder, but not renameable or deletable —
	// the three guards that keep the reserved row reserved.
	_, err = s.AddFeed(ctx, store.FeedDraft{URL: "https://a.example/feed", FolderID: store.RootFolderID})
	require.NoError(t, err)
	require.ErrorIs(t, s.RenameFolder(ctx, store.RootFolderID, "x"), store.ErrRootFolder)
	_, err = s.DeleteFolder(ctx, store.RootFolderID)
	require.ErrorIs(t, err, store.ErrRootFolder)
}

func TestCreateFolder_RoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	top, err := s.CreateFolder(ctx, store.RootFolderID, "Security")
	require.NoError(t, err)
	require.NotZero(t, top.ID)
	assert.Equal(t, int64(store.RootFolderID), top.ParentID)

	sub, err := s.CreateFolder(ctx, top.ID, "CISA")
	require.NoError(t, err)
	assert.Equal(t, top.ID, sub.ParentID)

	folders, err := s.ListFolders(ctx)
	require.NoError(t, err)
	require.Len(t, folders, 2)
	assert.Equal(t, "Security", folders[0].Name)
	assert.Equal(t, top.ID, folders[0].ID)
	assert.Equal(t, "CISA", folders[1].Name)
}

// Parent 0 is the dialog's implicit root, so the bridge's "no
// folder" id works even when a caller passes zero.
func TestCreateFolder_ParentZero_MeansRoot(t *testing.T) {
	s := newTestStore(t)

	folder, err := s.CreateFolder(context.Background(), 0, "News")
	require.NoError(t, err)
	assert.Equal(t, int64(store.RootFolderID), folder.ParentID)
}

// Names are unique per parent: "News" twice under root fails, but
// the same name in another folder (or a subfolder) is fine.
func TestCreateFolder_NameUniquePerParent(t *testing.T) {
	tests := []struct {
		name       string
		makeParent func(*testing.T, *store.Store) int64
		wantErr    error
	}{
		{
			name: "duplicate under root",
			makeParent: func(t *testing.T, s *store.Store) int64 {
				_, err := s.CreateFolder(context.Background(), store.RootFolderID, "News")
				require.NoError(t, err)
				return store.RootFolderID
			},
			wantErr: store.ErrFolderExists,
		},
		{
			name: "same name under another folder",
			makeParent: func(t *testing.T, s *store.Store) int64 {
				parent, err := s.CreateFolder(context.Background(), store.RootFolderID, "Tech")
				require.NoError(t, err)
				return parent.ID
			},
			wantErr: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s := newTestStore(t)
			parent := tt.makeParent(t, s)

			_, err := s.CreateFolder(ctx, parent, "News")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// The one-level rule lives at creation: only root and top-level
// folders may be parents, which is what keeps the tree at
// root -> folder -> subfolder -> feeds.
func TestCreateFolder_InvalidParent_ErrInvalidFolder(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	top, err := s.CreateFolder(ctx, store.RootFolderID, "Tech")
	require.NoError(t, err)
	sub, err := s.CreateFolder(ctx, top.ID, "Golang")
	require.NoError(t, err)

	tests := []struct {
		name   string
		parent int64
	}{
		{"unknown parent", 999},
		{"subfolder as parent", sub.ID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.CreateFolder(ctx, tt.parent, "Deep")
			require.ErrorIs(t, err, store.ErrInvalidFolder)
		})
	}
}

func TestCreateFolder_EmptyName_ErrFolderName(t *testing.T) {
	s := newTestStore(t)

	_, err := s.CreateFolder(context.Background(), store.RootFolderID, "   ")
	require.ErrorIs(t, err, store.ErrFolderName)
}

func TestRenameFolder_RoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	folder, err := s.CreateFolder(ctx, store.RootFolderID, "Old name")
	require.NoError(t, err)

	require.NoError(t, s.RenameFolder(ctx, folder.ID, "New name"))

	folders, err := s.ListFolders(ctx)
	require.NoError(t, err)
	require.Len(t, folders, 1)
	assert.Equal(t, "New name", folders[0].Name)
}

func TestRenameFolder_Errors(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	first, err := s.CreateFolder(ctx, store.RootFolderID, "First")
	require.NoError(t, err)
	_, err = s.CreateFolder(ctx, store.RootFolderID, "Second")
	require.NoError(t, err)

	tests := []struct {
		name    string
		id      int64
		newName string
		want    error
	}{
		{"root", store.RootFolderID, "x", store.ErrRootFolder},
		{"unknown", 999, "x", store.ErrNotFound},
		{"empty name", first.ID, "  ", store.ErrFolderName},
		{"duplicate", first.ID, "Second", store.ErrFolderExists},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.ErrorIs(t, s.RenameFolder(ctx, tt.id, tt.newName), tt.want)
		})
	}
}

// The count the confirmation modal shows covers the folder's own
// feeds and the feeds of its subfolders.
func TestCountFolderFeeds_IncludesSubfolders(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	top, err := s.CreateFolder(ctx, store.RootFolderID, "Tech")
	require.NoError(t, err)
	sub, err := s.CreateFolder(ctx, top.ID, "Golang")
	require.NoError(t, err)
	for i, folder := range []int64{top.ID, sub.ID, store.RootFolderID} {
		_, err := s.AddFeed(ctx, store.FeedDraft{
			URL:      fmt.Sprintf("https://x%d.example/feed", i),
			FolderID: folder,
		})
		require.NoError(t, err)
	}

	n, err := s.CountFolderFeeds(ctx, top.ID)
	require.NoError(t, err)
	assert.EqualValues(t, 2, n, "own feed plus subfolder feed; the root feed is not counted")

	_, err = s.CountFolderFeeds(ctx, store.RootFolderID)
	require.ErrorIs(t, err, store.ErrRootFolder, "root is not countable, like it is not deletable")
}

// Deleting a folder removes its whole subtree: subfolders, feeds
// (entries cascade with them), and nothing outside the subtree.
func TestDeleteFolder_RemovesSubtreeFeedsAndEntries(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	top, err := s.CreateFolder(ctx, store.RootFolderID, "Tech")
	require.NoError(t, err)
	sub, err := s.CreateFolder(ctx, top.ID, "Golang")
	require.NoError(t, err)
	keep, err := s.CreateFolder(ctx, store.RootFolderID, "Keep")
	require.NoError(t, err)

	inTop, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://top.example/feed", FolderID: top.ID})
	require.NoError(t, err)
	inSub, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://sub.example/feed", FolderID: sub.ID})
	require.NoError(t, err)
	kept, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://keep.example/feed", FolderID: keep.ID})
	require.NoError(t, err)
	for _, feed := range []*store.Feed{inTop, inSub, kept} {
		require.NoError(t, s.UpsertEntries(ctx, feed.ID, []store.Entry{{GUID: "g1"}}))
	}

	count, err := s.DeleteFolder(ctx, top.ID)
	require.NoError(t, err)
	assert.EqualValues(t, 2, count, "both feeds of the subtree went away")

	folders, err := s.ListFolders(ctx)
	require.NoError(t, err)
	require.Len(t, folders, 1, "subfolder and folder deleted, other folder untouched")
	assert.Equal(t, keep.ID, folders[0].ID)

	_, err = s.GetFeed(ctx, kept.ID)
	require.NoError(t, err, "feeds outside the subtree survive")
	assert.Empty(t, listEntries(t, s, store.EntryFilter{FeedID: inTop.ID}), "entries cascade with the feed")
	assert.Empty(t, listEntries(t, s, store.EntryFilter{FeedID: inSub.ID}))
	assert.Len(t, listEntries(t, s, store.EntryFilter{FeedID: kept.ID}), 1, "kept feed keeps its entry")
}

func TestDeleteFolder_Errors(t *testing.T) {
	s := newTestStore(t)

	_, err := s.DeleteFolder(context.Background(), store.RootFolderID)
	require.ErrorIs(t, err, store.ErrRootFolder)

	_, err = s.DeleteFolder(context.Background(), 999)
	require.ErrorIs(t, err, store.ErrNotFound)
}

// Feeds carry their folder through the store: 0 maps to root on the
// way in, unknown folders are rejected, and moving a feed between
// folders (or back to root) round-trips.
func TestFeedFolder_RoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	folder, err := s.CreateFolder(ctx, store.RootFolderID, "Security")
	require.NoError(t, err)

	created, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://a.example/feed", FolderID: folder.ID})
	require.NoError(t, err)
	assert.Equal(t, folder.ID, created.FolderID)

	placed, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://b.example/feed"})
	require.NoError(t, err)
	assert.Equal(t, int64(store.RootFolderID), placed.FolderID, "no folder means root")

	require.NoError(t, s.UpdateFeed(ctx, created.ID, "", "", 0, false))
	moved, err := s.GetFeed(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(store.RootFolderID), moved.FolderID, "0 moves the feed back to root")

	require.NoError(t, s.UpdateFeed(ctx, created.ID, "", "", folder.ID, false))
	moved, err = s.GetFeed(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, folder.ID, moved.FolderID)

	// Listed feeds carry the folder too — the sidebar groups from it.
	feeds, err := s.ListFeeds(ctx)
	require.NoError(t, err)
	require.Len(t, feeds, 2)
	assert.Equal(t, folder.ID, feeds[0].FolderID)
	assert.Equal(t, int64(store.RootFolderID), feeds[1].FolderID)
}

// feeds.folder_id has no REFERENCES clause (SQLite cannot add one
// later), so the store rejects a folder that is not there instead of
// letting a feed point nowhere and vanish from the sidebar.
func TestFeedFolder_UnknownFolder_ErrInvalidFolder(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	feed, err := s.AddFeed(ctx, store.FeedDraft{URL: "https://a.example/feed"})
	require.NoError(t, err)

	_, err = s.AddFeed(ctx, store.FeedDraft{URL: "https://b.example/feed", FolderID: 999})
	require.ErrorIs(t, err, store.ErrInvalidFolder)

	err = s.UpdateFeed(ctx, feed.ID, "", "", 999, false)
	require.ErrorIs(t, err, store.ErrInvalidFolder)

	got, err := s.GetFeed(ctx, feed.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(store.RootFolderID), got.FolderID, "failed move leaves the feed untouched")
}

// A database created before folders gains the folder_id column with
// every feed in the root folder, and the root row is seeded.
func TestOpen_PreFolderSchema_MigratesFeedsToRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefolders.db")
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	// The schema as it shipped in v1.0.0: no folders, no folder_id.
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
		`INSERT INTO feeds (url, name) VALUES ('https://old.example/feed', 'Old')`,
	} {
		_, err := db.Exec(stmt)
		require.NoError(t, err)
	}
	require.NoError(t, db.Close())

	s, err := store.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	got, err := s.GetFeed(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, int64(store.RootFolderID), got.FolderID, "existing feeds land in root with no backfill UPDATE")

	folders, err := s.ListFolders(context.Background())
	require.NoError(t, err)
	assert.Empty(t, folders, "only the invisible root exists after migrating")

	// The seeded root accepts folders and feeds right away.
	_, err = s.CreateFolder(context.Background(), store.RootFolderID, "Fresh")
	require.NoError(t, err)
}
