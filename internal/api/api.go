// Package api exposes the application to the user interface as the
// window.mfr bridge.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/microcosm-cc/bluemonday"

	"github.com/lupuscoding/mfr/internal/config"
	"github.com/lupuscoding/mfr/internal/store"
)

// repository is the store surface the bridge needs. It is defined on
// the consumer side so the bridge depends on an abstraction and can be
// tested without a database.
type repository interface {
	ListFeeds(ctx context.Context) ([]store.Feed, error)
	UnreadCounts(ctx context.Context) (map[int64]int, error)
	AddFeed(ctx context.Context, d store.FeedDraft) (*store.Feed, error)
	// UpdateFeed writes name, filter, folder and the content-match
	// flag of an existing subscription.
	UpdateFeed(ctx context.Context, id int64, name, filter string, folderID int64, filterContent bool) error
	DeleteFeed(ctx context.Context, id int64) error
	ListFolders(ctx context.Context) ([]store.Folder, error)
	CreateFolder(ctx context.Context, parentID int64, name string) (*store.Folder, error)
	RenameFolder(ctx context.Context, id int64, name string) error
	DeleteFolder(ctx context.Context, id int64) (int64, error)
	CountFolderFeeds(ctx context.Context, id int64) (int64, error)
	ListEntries(ctx context.Context, filter store.EntryFilter) ([]store.Entry, error)
	GetEntry(ctx context.Context, id int64) (*store.Entry, error)
	MarkRead(ctx context.Context, ids []int64, read bool) error
	MarkFeedRead(ctx context.Context, feedID int64) error
	SetStarred(ctx context.Context, id int64, starred bool) error
}

// syncer refreshes the feeds in the background.
type syncer interface {
	Sync(ctx context.Context) error
}

// settingsStore is the settings surface the bridge needs: read the
// current values, persist new ones, and wake the scheduler.
type settingsStore interface {
	Get() config.Config
	Save(config.Config) error
	Wake() <-chan struct{}
}

// API serves bridge calls from the UI. Its methods return data, which
// the webview JSON-marshals to JavaScript, or an error, which the UI
// sees as a rejected promise.
type API struct {
	ctx      context.Context
	repo     repository
	syncer   syncer
	settings settingsStore
	notify   func(event, data string)
	// openExternal asks the platform to open a URL in the default
	// browser. nil when the process has no opener.
	openExternal func(url string) error
	sanitize     *bluemonday.Policy

	// mu guards lastSynced, which sync notifications write from any
	// goroutine and syncStatus reads.
	mu         sync.Mutex
	lastSynced time.Time
}

// New creates the bridge. notify pushes an event with a JSON payload
// to the UI and must be safe to call from any goroutine. syncer and
// settings may be nil when the process has no scheduler or no
// writable settings; openExternal may be nil when the platform has
// no opener, in which case openExternal bridge calls fail.
func New(ctx context.Context, repo repository, syncer syncer, settings settingsStore, notify func(event, data string), openExternal func(url string) error) *API {
	return &API{
		ctx:          ctx,
		repo:         repo,
		syncer:       syncer,
		settings:     settings,
		notify:       notify,
		openExternal: openExternal,
		sanitize:     bluemonday.UGCPolicy(),
	}
}

// Dispatch routes one bridge call; it is bound to JavaScript as
// window.mfr(method, ...args). Arguments arrive as raw JSON exactly
// like the webview delivers them.
func (a *API) Dispatch(method string, args ...json.RawMessage) (any, error) {
	switch method {
	case "listFeeds":
		return a.listFeeds()
	case "listEntries":
		var f entryFilter
		if err := decodeArg(args, 0, &f); err != nil {
			return nil, err
		}
		return a.listEntries(f)
	case "getEntry":
		var id int64
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, err
		}
		return a.getEntry(id)
	case "addFeed":
		var url, name, filter string
		var folderID int64
		var filterContent bool
		if err := decodeArg(args, 0, &url); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 1, &name); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 2, &filter); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 3, &folderID); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 4, &filterContent); err != nil {
			return nil, err
		}
		return a.addFeed(url, name, filter, folderID, filterContent)
	case "updateFeed":
		var id, folderID int64
		var name, filter string
		var filterContent bool
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 1, &name); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 2, &filter); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 3, &folderID); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 4, &filterContent); err != nil {
			return nil, err
		}
		return a.updateFeed(id, name, filter, folderID, filterContent)
	case "removeFeed":
		var id int64
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, err
		}
		return a.removeFeed(id)
	case "listFolders":
		return a.listFolders()
	case "createFolder":
		var parentID int64
		var name string
		if err := decodeArg(args, 0, &parentID); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 1, &name); err != nil {
			return nil, err
		}
		return a.createFolder(parentID, name)
	case "renameFolder":
		var id int64
		var name string
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 1, &name); err != nil {
			return nil, err
		}
		return a.renameFolder(id, name)
	case "deleteFolder":
		var id int64
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, err
		}
		return a.deleteFolder(id)
	case "countFolderFeeds":
		var id int64
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, err
		}
		return a.countFolderFeeds(id)
	case "markRead":
		var ids []int64
		var read bool
		if err := decodeArg(args, 0, &ids); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 1, &read); err != nil {
			return nil, err
		}
		return a.markRead(ids, read)
	case "markFeedRead":
		var id int64
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, err
		}
		return a.markFeedRead(id)
	case "starEntry":
		var id int64
		var starred bool
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, err
		}
		if err := decodeArg(args, 1, &starred); err != nil {
			return nil, err
		}
		return a.starEntry(id, starred)
	case "openExternal":
		var link string
		if err := decodeArg(args, 0, &link); err != nil {
			return nil, err
		}
		return a.openExternalURL(link)
	case "syncNow":
		return a.syncNow()
	case "settingsGet":
		return a.settingsGet()
	case "settingsSave":
		return a.settingsSave(args)
	case "setTheme":
		return a.setTheme(args)
	case "syncStatus":
		return a.syncStatus()
	case "importOPML":
		var text string
		if err := decodeArg(args, 0, &text); err != nil {
			return nil, err
		}
		return a.importOPML(text)
	case "exportOPML":
		return a.exportOPML()
	default:
		return nil, fmt.Errorf("api: unknown method %q", method)
	}
}

// decodeArg unmarshals the i-th bridge argument into dest.
func decodeArg(args []json.RawMessage, i int, dest any) error {
	if i >= len(args) {
		return fmt.Errorf("api: missing argument %d", i+1)
	}
	if err := json.Unmarshal(args[i], dest); err != nil {
		return fmt.Errorf("api: argument %d: %w", i+1, err)
	}
	return nil
}
