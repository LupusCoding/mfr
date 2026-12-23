package api

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lupuscoding/mfr/internal/opml"
	"github.com/lupuscoding/mfr/internal/store"
)

type importOPMLResponse struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
}

type exportOPMLResponse struct {
	OPML string `json:"opml"`
}

// importOPML parses an OPML document and subscribes to every feed it
// lists, creating the folders its outlines name (one level below
// root, like the rest of the app). Feeds already subscribed are
// skipped, so re-importing a file is harmless.
func (a *API) importOPML(text string) (any, error) {
	subs, err := opml.Parse(strings.NewReader(text))
	if err != nil {
		return nil, fmt.Errorf("api: import opml: %w", err)
	}
	ensurer, err := a.newFolderEnsurer()
	if err != nil {
		return nil, err
	}
	out := importOPMLResponse{}
	for _, sub := range subs {
		folderID, err := ensurer(sub.Folder, sub.Subfolder)
		if err != nil {
			return nil, fmt.Errorf("api: import folder %q: %w", sub.Folder, err)
		}
		_, err = a.repo.AddFeed(a.ctx, store.FeedDraft{
			URL:      sub.XMLURL,
			Title:    sub.Title,
			SiteURL:  sub.HTMLURL,
			FolderID: folderID,
		})
		switch {
		case err == nil:
			out.Added++
		case errors.Is(err, store.ErrFeedExists):
			out.Skipped++
		default:
			return nil, fmt.Errorf("api: import feed %s: %w", sub.XMLURL, err)
		}
	}
	return out, nil
}

// newFolderEnsurer returns a resolver from a parsed subscription's
// (folder, subfolder) names to a folder id, creating missing folders
// on the way. Existing folders are cached up front so a folder
// shared by many feeds is created once.
func (a *API) newFolderEnsurer() (func(folder, subfolder string) (int64, error), error) {
	folders, err := a.repo.ListFolders(a.ctx)
	if err != nil {
		return nil, fmt.Errorf("api: import opml: %w", err)
	}
	// key identifies a folder by parent and name within one import.
	type key struct {
		parent int64
		name   string
	}
	ids := make(map[key]int64, len(folders))
	for _, f := range folders {
		ids[key{f.ParentID, f.Name}] = f.ID
	}
	// ensure resolves one level of the path, creating the folder on
	// a cache miss. The bridge handles one call at a time, so the
	// cache cannot go stale mid-import.
	ensure := func(parent int64, name string) (int64, error) {
		k := key{parent, name}
		if id, ok := ids[k]; ok {
			return id, nil
		}
		f, err := a.repo.CreateFolder(a.ctx, parent, name)
		if err != nil {
			return 0, err
		}
		ids[k] = f.ID
		return f.ID, nil
	}
	return func(folder, subfolder string) (int64, error) {
		if folder == "" {
			return 0, nil // root: "no folder"
		}
		parent, err := ensure(store.RootFolderID, folder)
		if err != nil {
			return 0, err
		}
		if subfolder == "" {
			return parent, nil
		}
		return ensure(parent, subfolder)
	}, nil
}

// exportOPML serializes the current subscriptions as OPML 2.0, with
// each feed nested under its folder outlines. A feed whose folder
// cannot be resolved lands at the document root.
func (a *API) exportOPML() (any, error) {
	feeds, err := a.repo.ListFeeds(a.ctx)
	if err != nil {
		return nil, fmt.Errorf("api: export opml: %w", err)
	}
	folders, err := a.repo.ListFolders(a.ctx)
	if err != nil {
		return nil, fmt.Errorf("api: export opml: %w", err)
	}
	byID := make(map[int64]store.Folder, len(folders))
	for _, f := range folders {
		byID[f.ID] = f
	}
	subs := make([]opml.Subscription, 0, len(feeds))
	for _, f := range feeds {
		folder, subfolder := folderPathOf(f.FolderID, byID)
		subs = append(subs, opml.Subscription{
			Title:     f.Title,
			XMLURL:    f.URL,
			HTMLURL:   f.SiteURL,
			Folder:    folder,
			Subfolder: subfolder,
		})
	}
	var buf strings.Builder
	if err := opml.Export(&buf, subs); err != nil {
		return nil, fmt.Errorf("api: export opml: %w", err)
	}
	return exportOPMLResponse{OPML: buf.String()}, nil
}

// folderPathOf maps a feed's folder id to its (folder, subfolder)
// names: top-level folders report just their own name, subfolders
// their parent's name plus theirs, and root feeds — like feeds with
// an unresolvable folder — report nothing.
func folderPathOf(folderID int64, byID map[int64]store.Folder) (string, string) {
	folder, ok := byID[folderID]
	if !ok {
		return "", ""
	}
	if parent, ok := byID[folder.ParentID]; ok {
		return parent.Name, folder.Name
	}
	return folder.Name, ""
}
