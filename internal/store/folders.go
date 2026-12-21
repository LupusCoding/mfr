package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Errors returned by folder operations.
var (
	ErrFolderExists  = errors.New("store: folder already exists")
	ErrFolderName    = errors.New("store: empty folder name")
	ErrInvalidFolder = errors.New("store: invalid folder")
	ErrRootFolder    = errors.New("store: root folder")
)

// RootFolderID is the reserved id of the invisible root folder. Every
// feed and folder lives below it: feeds without a user-chosen folder
// and the top-level folders are its direct children. It is seeded on
// every Open and is never listed, renamed, or deleted.
const RootFolderID = 1

// rootFolderName is the internal name of the reserved root row. The
// "<" prefix keeps it from colliding with a user folder under the
// root's NULL parent, where UNIQUE(parent_id, name) does not apply.
const rootFolderName = "<root>"

// Folder is a grouping for feeds. A folder's parent is RootFolderID
// for top-level folders and another folder for subfolders; nesting
// stops one level below root (enforced by CreateFolder).
type Folder struct {
	ID       int64
	ParentID int64 // RootFolderID's parent is 0, stored as NULL
	Name     string
}

// seedRootFolder inserts the reserved root row if it is missing. It
// runs on every Open, before any migration can default a column to
// RootFolderID.
func (s *Store) seedRootFolder(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO folders (id, name, parent_id) VALUES (?, ?, NULL)`,
		RootFolderID, rootFolderName)
	if err != nil {
		return fmt.Errorf("store: seed root folder: %w", err)
	}
	return nil
}

// ListFolders returns every folder except the invisible root, in
// creation order. The two levels are derived from ParentID.
func (s *Store) ListFolders(ctx context.Context) ([]Folder, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, parent_id, name FROM folders WHERE id != ? ORDER BY id`,
		RootFolderID)
	if err != nil {
		return nil, fmt.Errorf("store: list folders: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var folders []Folder
	for rows.Next() {
		var (
			f      Folder
			parent sql.NullInt64
		)
		if err := rows.Scan(&f.ID, &parent, &f.Name); err != nil {
			return nil, fmt.Errorf("store: list folders: %w", err)
		}
		if parent.Valid {
			f.ParentID = parent.Int64
		}
		folders = append(folders, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list folders: %w", err)
	}
	return folders, nil
}

// CreateFolder inserts a folder under parentID (0 means root) and
// returns it with its ID. The name is trimmed and must not be empty.
// Only root and top-level folders are valid parents: the one-level
// rule is a single check here, at creation time. A name may repeat
// under a different parent but not twice in the same one.
func (s *Store) CreateFolder(ctx context.Context, parentID int64, name string) (*Folder, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrFolderName
	}
	parent, err := s.validParent(ctx, parentID)
	if err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO folders (name, parent_id) VALUES (?, ?)`, name, parent)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("%w: %s", ErrFolderExists, name)
		}
		return nil, fmt.Errorf("store: create folder: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("store: create folder: %w", err)
	}
	return &Folder{ID: id, ParentID: parent, Name: name}, nil
}

// RenameFolder renames a folder in place — folders are never moved,
// only renamed. The root folder cannot be renamed.
func (s *Store) RenameFolder(ctx context.Context, id int64, name string) error {
	if id == RootFolderID {
		return ErrRootFolder
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrFolderName
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE folders SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: %s", ErrFolderExists, name)
		}
		return fmt.Errorf("store: rename folder: %w", err)
	}
	return affectedOne(res, fmt.Errorf("%w: folder %d", ErrNotFound, id))
}

// CountFolderFeeds returns how many feeds live in the folder and its
// subfolders — the number the confirmation modal shows before a
// deletion. The root folder is not countable, like it is not
// deletable.
func (s *Store) CountFolderFeeds(ctx context.Context, id int64) (int64, error) {
	if id == RootFolderID {
		return 0, ErrRootFolder
	}
	return s.countFolderFeeds(ctx, id)
}

// DeleteFolder removes the folder, its subfolders, and every feed in
// them (their entries follow the existing ON DELETE CASCADE), all in
// one transaction, and returns how many feeds went away. The root
// folder is never deletable; an unknown folder fails with ErrNotFound
// without deleting anything.
func (s *Store) DeleteFolder(ctx context.Context, id int64) (int64, error) {
	if id == RootFolderID {
		return 0, ErrRootFolder
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: delete folder: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// An unknown folder fails before anything is deleted: DELETE
	// matching zero rows is not an error, and a typo'd id must not
	// report success having removed nothing.
	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM folders WHERE id = ?`, id).Scan(&exists); err != nil {
		return 0, fmt.Errorf("store: delete folder: %w", err)
	}
	if exists == 0 {
		return 0, fmt.Errorf("%w: folder %d", ErrNotFound, id)
	}

	count, err := countFolderFeedsTx(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	// Feeds first (their folder_id has no cascade), then subfolders
	// (parent_id references folders), then the folder itself — the
	// FK-safe order inside the transaction.
	for _, stmt := range []struct {
		query string
		args  []any
	}{
		{`DELETE FROM feeds WHERE folder_id = ? OR
			folder_id IN (SELECT id FROM folders WHERE parent_id = ?)`, []any{id, id}},
		{`DELETE FROM folders WHERE parent_id = ?`, []any{id}},
		{`DELETE FROM folders WHERE id = ?`, []any{id}},
	} {
		if _, err := tx.ExecContext(ctx, stmt.query, stmt.args...); err != nil {
			return 0, fmt.Errorf("store: delete folder: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: delete folder: %w", err)
	}
	return count, nil
}

// countFolderFeeds counts the feeds in one folder plus its
// subfolders: the shared query behind the pre-delete modal count and
// the count taken inside the deletion transaction.
func (s *Store) countFolderFeeds(ctx context.Context, id int64) (int64, error) {
	row := s.db.QueryRowContext(ctx, folderFeedsSQL, id, id)
	var n int64
	if err := row.Scan(&n); err != nil {
		return 0, fmt.Errorf("store: count folder feeds: %w", err)
	}
	return n, nil
}

func countFolderFeedsTx(ctx context.Context, tx *sql.Tx, id int64) (int64, error) {
	row := tx.QueryRowContext(ctx, folderFeedsSQL, id, id)
	var n int64
	if err := row.Scan(&n); err != nil {
		return 0, fmt.Errorf("store: delete folder: count: %w", err)
	}
	return n, nil
}

// folderFeedsSQL counts a folder's own feeds plus the feeds of its
// direct subfolders — the one-level tree means this is the whole
// subtree. The two placeholders take the same id twice.
const folderFeedsSQL = `SELECT COUNT(*) FROM feeds
	WHERE folder_id = ?
	OR folder_id IN (SELECT id FROM folders WHERE parent_id = ?)`

// validParent resolves the parent a folder may be created under: 0
// maps to root, root and top-level folders are accepted, anything
// else (unknown id or a subfolder, which would nest too deep) fails.
func (s *Store) validParent(ctx context.Context, parentID int64) (int64, error) {
	if parentID == 0 {
		return RootFolderID, nil
	}
	if parentID == RootFolderID {
		return RootFolderID, nil
	}
	var parent sql.NullInt64
	err := s.db.QueryRowContext(ctx,
		`SELECT parent_id FROM folders WHERE id = ?`, parentID).Scan(&parent)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("%w: %d", ErrInvalidFolder, parentID)
	}
	if err != nil {
		return 0, fmt.Errorf("store: valid parent: %w", err)
	}
	if !parent.Valid || parent.Int64 != RootFolderID {
		// A subfolder of a subfolder would break the one-level rule.
		return 0, fmt.Errorf("%w: %d", ErrInvalidFolder, parentID)
	}
	return parentID, nil
}

// folderExists reports whether id names a usable folder for a feed:
// root itself or any listed folder. feeds.folder_id carries no
// REFERENCES (see migrate), so this check keeps feeds from pointing
// at a folder that is not there.
func (s *Store) folderExists(ctx context.Context, id int64) (bool, error) {
	if id == RootFolderID {
		return true, nil
	}
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM folders WHERE id = ?`, id).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("store: folder exists: %w", err)
	}
	return n > 0, nil
}

// feedFolder maps a dialog's "no folder" (0) to the root folder and
// verifies the target exists.
func (s *Store) feedFolder(ctx context.Context, id int64) (int64, error) {
	if id == 0 {
		return RootFolderID, nil
	}
	ok, err := s.folderExists(ctx, id)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, fmt.Errorf("%w: %d", ErrInvalidFolder, id)
	}
	return id, nil
}
