# Folders

Status: **approved** · Added: 2026-12-20 · Milestone: 14

## Motivation

Beyond a dozen subscriptions the flat sidebar stops scaling: news,
security advisories, tech blogs and personal sites all sit in one
list. Readers expect to group feeds (Google Reader called them
folders, many readers call them collections).

## Proposal (decided)

- **One invisible `<root>` folder** holds everything at the top
  level: feeds without a folder and the top-level folders. Every
  feed therefore always belongs to exactly one folder, and every
  folder has a parent — the UI still calls a root feed "folderless"
  and never shows the root itself.
- **Nesting one level**: top-level folders (children of root)
  contain feeds and may contain subfolders; subfolders contain feeds
  only and can never have subfolders of their own. Only the manage
  dialog enforces this — every other code path treats folders
  uniformly.
- **Ordering applies at every level**: within any folder, feeds
  first, then subfolders, each group alphabetical. At the sidebar
  top this reads as: folderless feeds, then folders.
- Each folder row shows an **unread dot** (no number) to the left of
  its name whenever any feed it contains has unread entries — the
  same dot style as unread entries in the list.
- **Clicking a folder row collapses or expands it** — expanded by
  default, the state lasts for the session. Folders are pure
  grouping, never a selection: the entry list only changes when a
  feed is clicked.
- **Folders are created before feeds**: the Add feed and Edit feed
  dialogs contain a dropdown of existing folders (plus a "no folder"
  choice, which means root); creating, renaming and deleting folders
  happens in a separate **Manage folders** dialog off the sidebar.
- Feeds can be **moved between folders** through the edit dialog.
  Folders cannot be moved (no reparenting, no drag-reorder).
- **Deleting a non-empty folder deletes its feeds** (and, through the
  existing cascade, their entries) — including feeds in subfolders.
  A confirmation modal must show **how many feeds** the deletion
  removes. The root folder can never be deleted.

## Design notes

- **Schema** (SQLite cannot alter constraints — follow the
  `addColumn` / `rebuildFeeds` precedent in `store`):
  - `folders(id INTEGER PRIMARY KEY, name TEXT NOT NULL,
    parent_id INTEGER REFERENCES folders(id),
    UNIQUE(parent_id, name))` — the **root row is seeded** with the
    reserved constant `store.RootFolderID` (parent NULL) on every
    `Open` (`INSERT OR IGNORE`); top-level folders have
    `parent_id = RootFolderID`, subfolders have a top-level folder as
    parent. Names are unique per parent, so "News" may exist twice
    under different parents but not twice in one.
  - `feeds.folder_id INTEGER NOT NULL DEFAULT RootFolderID` — no
    NULLs anywhere: "no folder" in the dialog means root. The column
    deliberately carries **no `REFERENCES` clause**: SQLite refuses
    `ALTER TABLE … ADD COLUMN … REFERENCES` together with a non-NULL
    default ("Cannot add a REFERENCES column with non-NULL default
    value"), and a fresh database must keep the same shape as a
    migrated one — so the `addColumn folder_id … DEFAULT <root id>`
    migration adds a plain column and `feedFolder` validates the
    folder on every add/update instead (guards in code, like the
    root protections). Legacy migration: create `folders` + seed
    root **first**, then the addColumn — existing feeds land in root
    with no backfill `UPDATE`.
  - The `(url, name, filter)` uniqueness triple is unchanged —
    folders are not part of subscription identity.
  - Guards in code (not constraints): root is unlistable,
    unrenamable, undeletable; a folder's parent may only be root or
    a top-level folder, which makes "never deeper than one level" a
    single check at creation time.
- **Deletion**: not a blind FK cascade — the store gets an explicit
  `DeleteFolder` that rejects root, then runs in one transaction:
  count the affected feeds (the confirmation modal needs this number
  anyway), delete the folder subtree, delete its feeds (entries
  follow the existing `ON DELETE CASCADE`). One query path, one
  count, no surprise. `foreign_keys` stays ON; the
  `PRAGMA foreign_keys = OFF` dance remains exclusive to the
  one-time `rebuildFeeds` migration.
- **Layering**: `store` owns schema and queries (`ListFolders`,
  `CreateFolder`, `RenameFolder`, `DeleteFolder` + count,
  `folder_id` in `FeedDraft`/`Feed`); `api` exposes the folder bridge
  methods and passes `folder_id` through `addFeed`/`updateFeed`;
  `web` renders the grouped sidebar, the dialog dropdown and the
  manage dialog; `fetch` only passes `folder_id` through.
- **Unread dot**: the sidebar already sums `UnreadCounts` per feed —
  the UI ORs them per folder, no SQL change.
- **OPML**: parent folders and subfolders map to nested `<outline>`
  elements on export; nested outlines create folders on import — the
  natural OPML shape, currently flattened by `internal/opml`.
- **i18n**: all new UI strings go through `t()` (Add/manage/confirm
  dialogs, folder field labels).

## Decisions (2026-12-20)

| Question | Decision |
|---|---|
| Model | Invisible `<root>` folder (seeded, reserved id) holds top-level feeds and folders — every feed and folder always has a parent, no NULLs |
| Folders vs tags | One folder per feed |
| Nesting | One level below root: root → folder → subfolder → feeds, deeper rejected at creation |
| Unread indicator | Dot, no number, left of the folder name; on if any contained feed has unread |
| Folder required? | No — "no folder" choice maps to root; root feeds render at the sidebar top as today |
| Where managed | Dropdown in add/edit feed dialog + separate Manage folders dialog (create/rename/delete) |
| Moving feeds | Via the edit dialog; folders themselves are never moved |
| Deleting non-empty folder | Deletes the contained feeds; confirmation modal showing the feed count is mandatory; root is never deletable |
| Ordering | Within any folder: feeds first, then subfolders, each alphabetical (no drag-reorder) |

Implementation follow-ups (2026-12-21):

| Question | Decision |
|---|---|
| Folder row click | Collapse/expand toggle (default expanded, session-only) — folders group the sidebar and are never selectable, so `listEntries` and the entries pane stay untouched |
| `folder_id` FK clause | None: SQLite rejects `ADD COLUMN … REFERENCES` with a non-NULL default, so the store validates the target folder in code on add/update; fresh and migrated database shapes stay identical |

## Out of scope

- Folders deeper than one level.
- Per-folder settings (sync interval, retention overrides).
- Drag-and-drop anywhere in the sidebar.
