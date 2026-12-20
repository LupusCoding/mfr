# Folders

Status: **draft** · Added: 2026-12-20

## Motivation

Beyond a dozen subscriptions the flat sidebar stops scaling: news,
security advisories, tech blogs and personal sites all sit in one
list. Readers expect to group feeds (Google Reader called them
folders, many readers call them collections).

## Proposal

Feeds belong to at most one folder. The sidebar shows folders as
groups with a collapsed/expanded state and an aggregate unread badge;
feeds without a folder stay at the top level. The feed dialog gains a
folder field; folders are renamed or removed from a small management
UI.

## Design notes

- **Schema** (SQLite cannot alter constraints — follow the
  `addColumn` / `rebuildFeeds` precedent in `store`):
  - `folders(id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE)`
  - `feeds.folder_id INTEGER REFERENCES folders(id) ON DELETE SET
    NULL` — deleting a folder keeps the feeds, ungrouped.
  - Both are additive: `CREATE TABLE IF NOT EXISTS` for `folders`,
    `addColumn` for `feeds.folder_id`, so fresh and legacy databases
    converge without a rebuild. Row ids stay untouched, entries stay
    attached.
  - The `(url, name, filter)` uniqueness triple is unchanged —
    folders are not part of subscription identity.
- **Layering**: `store` owns the schema and queries (`ListFolders`,
  `RenameFolder`, `DeleteFolder`, `folder_id` in `FeedDraft`/`Feed`);
  `api` exposes `listFolders` / `saveFolder` / `deleteFolder` and the
  feed dialog's save path; `web` renders the grouped sidebar. `fetch`
  is unaffected (it reads `folder_id` only to pass it through).
- **Unread counts**: `UnreadCounts` already returns per-feed counts;
  the UI can sum per folder — no SQL change needed for the badge.
- **OPML**: groups map to nested `<outline>` elements on export, and
  nested outlines create folders on import — the natural OPML shape,
  currently flattened by `internal/opml`.
- Migration safety: a folder rename must not touch `feeds` rows;
  `ON DELETE SET NULL` keeps pruning/migrations simple.

## Open questions

- **One folder per feed vs many** (folders vs tags)? One keeps the
  sidebar a tree and OPML mapping trivial; many needs a join table
  and complicates every count. Recommend one folder per feed.
- **Where folders are managed**: in the feed dialog (a folder select
  with free text), a separate dialog, or right-click on the sidebar?
  The app has no context menus today — probably a small dialog off
  the sidebar.
- **Collapse state**: persisted where? No localStorage (opaque
  origin), so `config.json` via the settings bridge — is that worth
  it, or always-expanded for v1?
- **Ordering**: folders first, then folderless feeds? Alphabetical,
  or drag-reordered (drag-and-drop is a bigger UI project)?
- **Keyboard navigation** through groups (`j`/`k` crossing folder
  headers) — follow-up or part of the first cut?

## Out of scope

- Nested folders (folders of folders) — OPML allows it; readers
  rarely do.
- Per-folder settings (sync interval, retention overrides).
