package api

import (
	"fmt"

	"github.com/lupuscoding/mfr/internal/store"
)

// folderJSON is the bridge shape of a folder. ParentID is the root
// folder's id for top-level folders.
type folderJSON struct {
	ID       int64  `json:"id"`
	ParentID int64  `json:"parentId"`
	Name     string `json:"name"`
}

// listFoldersResponse carries the root id explicitly so the UI never
// hardcodes the reserved constant when deciding which feeds sit at
// the sidebar top.
type listFoldersResponse struct {
	RootID  int64        `json:"rootId"`
	Folders []folderJSON `json:"folders"`
}

type createFolderResponse struct {
	Folder folderJSON `json:"folder"`
}

type countFolderFeedsResponse struct {
	Feeds int64 `json:"feeds"`
}

func newFolderJSON(f store.Folder) folderJSON {
	return folderJSON{ID: f.ID, ParentID: f.ParentID, Name: f.Name}
}

// listFolders returns every folder except the invisible root, plus
// the root's id for the UI.
func (a *API) listFolders() (any, error) {
	folders, err := a.repo.ListFolders(a.ctx)
	if err != nil {
		return nil, fmt.Errorf("api: list folders: %w", err)
	}
	out := listFoldersResponse{
		RootID:  store.RootFolderID,
		Folders: make([]folderJSON, 0, len(folders)),
	}
	for _, f := range folders {
		out.Folders = append(out.Folders, newFolderJSON(f))
	}
	return out, nil
}

func (a *API) createFolder(parentID int64, name string) (any, error) {
	folder, err := a.repo.CreateFolder(a.ctx, parentID, name)
	if err != nil {
		return nil, fmt.Errorf("api: create folder: %w", err)
	}
	return createFolderResponse{Folder: newFolderJSON(*folder)}, nil
}

func (a *API) renameFolder(id int64, name string) (any, error) {
	if err := a.repo.RenameFolder(a.ctx, id, name); err != nil {
		return nil, fmt.Errorf("api: rename folder: %w", err)
	}
	return nil, nil
}

// deleteFolder removes a folder subtree; the UI counts the feeds
// first (countFolderFeeds) so the confirmation modal can show how
// many feeds go away.
func (a *API) deleteFolder(id int64) (any, error) {
	if _, err := a.repo.DeleteFolder(a.ctx, id); err != nil {
		return nil, fmt.Errorf("api: delete folder: %w", err)
	}
	return nil, nil
}

func (a *API) countFolderFeeds(id int64) (any, error) {
	n, err := a.repo.CountFolderFeeds(a.ctx, id)
	if err != nil {
		return nil, fmt.Errorf("api: count folder feeds: %w", err)
	}
	return countFolderFeedsResponse{Feeds: n}, nil
}
