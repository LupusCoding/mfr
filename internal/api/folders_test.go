package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/api"
	"github.com/lupuscoding/mfr/internal/opml"
	"github.com/lupuscoding/mfr/internal/store"
)

// The sidebar shows root feeds at the top and the folders below, so
// the bridge exposes the root id explicitly and never lists the root
// folder itself.
func TestDispatch_ListFolders_ReturnsRootAndFolders(t *testing.T) {
	repo := &fakeRepo{folders: []store.Folder{
		{ID: 2, ParentID: store.RootFolderID, Name: "Tech"},
		{ID: 3, ParentID: 2, Name: "Golang"},
	}}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "listFolders")
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"rootId": 1,
		"folders": [
			{"id": 2, "parentId": 1, "name": "Tech"},
			{"id": 3, "parentId": 2, "name": "Golang"}
		]
	}`, mustJSON(t, res))
}

// The UI iterates the list directly; an empty database must yield an
// empty array, not null.
func TestDispatch_ListFolders_NoFolders_ReturnsEmptyArray(t *testing.T) {
	a := api.New(context.Background(), &fakeRepo{}, nil, nil, nil, nil)

	res, err := dispatch(t, a, "listFolders")
	require.NoError(t, err)
	assert.JSONEq(t, `{"rootId": 1, "folders": []}`, mustJSON(t, res))
}

func TestDispatch_ListFolders_RepositoryError_Propagates(t *testing.T) {
	want := errors.New("db down")
	a := api.New(context.Background(), &fakeRepo{folderErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "listFolders")

	require.ErrorIs(t, err, want)
}

func TestDispatch_CreateFolder_PassesParentAndName(t *testing.T) {
	repo := &fakeRepo{}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "createFolder", int64(2), "Security")
	require.NoError(t, err)
	assert.Equal(t, []folderCall{{parent: 2, name: "Security"}}, repo.createdFolders)
	assert.JSONEq(t, `{"folder": {"id": 1, "parentId": 2, "name": "Security"}}`,
		mustJSON(t, res))
}

// The manage-folders dialog recognizes a duplicate by matching the
// error text (duplicateFolder in web/app.js), so the phrase must
// survive wrapping through the API.
func TestDispatch_CreateFolder_Duplicate_ErrorMessageRecognizableByUI(t *testing.T) {
	a := api.New(context.Background(),
		&fakeRepo{createFolderErr: store.ErrFolderExists}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "createFolder", int64(1), "Tech")

	require.ErrorIs(t, err, store.ErrFolderExists)
	assert.Contains(t, err.Error(), "folder already exists",
		"web/app.js matches this phrase to show the duplicate-folder toast")
}

func TestDispatch_CreateFolder_ErrorPropagates(t *testing.T) {
	want := store.ErrFolderExists
	a := api.New(context.Background(), &fakeRepo{createFolderErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "createFolder", int64(1), "Tech")

	require.ErrorIs(t, err, want)
}

func TestDispatch_RenameFolder_PassesIDAndName(t *testing.T) {
	repo := &fakeRepo{}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "renameFolder", int64(5), "Renamed")
	require.NoError(t, err)
	assert.Nil(t, res)
	assert.Equal(t, int64(5), repo.renamedID)
	assert.Equal(t, "Renamed", repo.renamedName)
}

func TestDispatch_RenameFolder_ErrorPropagates(t *testing.T) {
	want := store.ErrRootFolder
	a := api.New(context.Background(), &fakeRepo{renameFolderErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "renameFolder", int64(1), "x")

	require.ErrorIs(t, err, want)
}

// deleteFolder returns no payload: the store's feed count stays
// internal because the confirmation modal already showed it — the UI
// just reloads the sidebar after the call.
func TestDispatch_DeleteFolder_NoPayload(t *testing.T) {
	repo := &fakeRepo{deletedFeeds: 3}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "deleteFolder", int64(2))
	require.NoError(t, err)
	assert.Nil(t, res)
	assert.Equal(t, int64(2), repo.deletedFolderID)
}

func TestDispatch_DeleteFolder_ErrorPropagates(t *testing.T) {
	want := store.ErrNotFound
	a := api.New(context.Background(), &fakeRepo{deleteFolderErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "deleteFolder", int64(999))

	require.ErrorIs(t, err, want)
}

// The confirmation modal asks "delete N feeds?" — countFolderFeeds
// feeds it the number before anything is removed.
func TestDispatch_CountFolderFeeds_ReturnsCount(t *testing.T) {
	repo := &fakeRepo{countedFeeds: 4}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "countFolderFeeds", int64(2))
	require.NoError(t, err)
	assert.Equal(t, int64(2), repo.countedID)
	assert.JSONEq(t, `{"feeds": 4}`, mustJSON(t, res))
}

func TestDispatch_CountFolderFeeds_ErrorPropagates(t *testing.T) {
	want := store.ErrRootFolder
	a := api.New(context.Background(), &fakeRepo{countFolderErr: want}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "countFolderFeeds", int64(1))

	require.ErrorIs(t, err, want)
}

// Nested OPML outlines become folders on import: the outer outline
// creates the top-level folder, the inner one a subfolder under it,
// and every feed lands in the folder its outlines named. Folder ids
// start at 100 (see nextFolderID) so parent ids stay readable.
func TestDispatch_ImportOPML_CreatesFoldersFromOutlines(t *testing.T) {
	repo := &fakeRepo{nextFolderID: 99}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)
	doc := `<opml version="2.0"><body>
		<outline text="Tech">
			<outline text="Heise" xmlUrl="https://heise.example/atom.xml"/>
			<outline text="Golang">
				<outline text="Deep" xmlUrl="https://deep.example/feed"/>
			</outline>
		</outline>
		<outline text="Root" xmlUrl="https://root.example/feed"/>
	</body></opml>`

	res, err := dispatch(t, a, "importOPML", doc)
	require.NoError(t, err)
	assert.JSONEq(t, `{"added": 3, "skipped": 0}`, mustJSON(t, res))
	assert.Equal(t, []folderCall{
		{parent: store.RootFolderID, name: "Tech"},
		{parent: 100, name: "Golang"},
	}, repo.createdFolders, "each folder is created once, top-down")
	assert.Equal(t, []int64{100, 101, 0}, repo.addedFolders,
		"Heise → Tech, Deep → Golang, the root feed → no folder")
}

func TestDispatch_ImportOPML_FolderError_Propagates(t *testing.T) {
	want := store.ErrFolderExists
	a := api.New(context.Background(), &fakeRepo{createFolderErr: want}, nil, nil, nil, nil)
	doc := `<opml version="2.0"><body>
		<outline text="Tech"><outline text="H" xmlUrl="https://h.example/feed"/></outline>
	</body></opml>`

	_, err := dispatch(t, a, "importOPML", doc)

	require.ErrorIs(t, err, want)
}

// Exports group feeds under their folder outlines, so re-importing
// the file elsewhere rebuilds the same tree.
func TestDispatch_ExportOPML_NestsFeedsInFolders(t *testing.T) {
	repo := &fakeRepo{
		feeds: []store.Feed{
			{ID: 1, URL: "https://root.example/feed", Title: "Root",
				FolderID: store.RootFolderID},
			{ID: 2, URL: "https://heise.example/feed", Title: "Heise", FolderID: 2},
			{ID: 3, URL: "https://deep.example/feed", Title: "Deep", FolderID: 3},
		},
		folders: []store.Folder{
			{ID: 2, ParentID: store.RootFolderID, Name: "Tech"},
			{ID: 3, ParentID: 2, Name: "Golang"},
		},
	}
	a := api.New(context.Background(), repo, nil, nil, nil, nil)

	res, err := dispatch(t, a, "exportOPML")
	require.NoError(t, err)

	var out struct {
		OPML string `json:"opml"`
	}
	require.NoError(t, json.Unmarshal([]byte(mustJSON(t, res)), &out))
	got, err := opml.Parse(strings.NewReader(out.OPML))
	require.NoError(t, err)
	assert.Equal(t, []opml.Subscription{
		{Title: "Root", XMLURL: "https://root.example/feed"},
		{Title: "Heise", XMLURL: "https://heise.example/feed", Folder: "Tech"},
		{Title: "Deep", XMLURL: "https://deep.example/feed",
			Folder: "Tech", Subfolder: "Golang"},
	}, got, "feeds come back nested under their folders")
}

func TestDispatch_ExportOPML_FolderError_Propagates(t *testing.T) {
	want := errors.New("db down")
	a := api.New(context.Background(), &fakeRepo{
		feeds:     []store.Feed{{ID: 1, URL: "https://a.example/feed"}},
		folderErr: want,
	}, nil, nil, nil, nil)

	_, err := dispatch(t, a, "exportOPML")

	require.ErrorIs(t, err, want)
}
