# Folders

Status: **approved** · Added: 2026-12-20 · Milestone: 14

## Motivation

Beyond a dozen subscriptions the flat sidebar stops scaling: news,
security advisories, tech blogs and personal sites all sit in one
list. Readers expect to group feeds (Google Reader called them
folders, many readers call them collections).

## Proposal (decided)

- Feeds belong to **at most one folder**; folderless feeds stay at
  the top level of the sidebar, as today's list works.
- Folders may nest **one level**: a parent folder can contain
  subfolders, a subfolder contains feeds — never deeper.
- Each folder row shows an **unread dot** (no number) to the left of
  its name whenever any feed it contains has unread entries — the
  same dot style as unread entries in the list.
- **Folders are created before feeds**: the Add feed and Edit feed
  dialogs contain a dropdown of existing folders (plus a "no folder"
  choice); creating, renaming and deleting folders happens in a
  separate **Manage folders** dialog off the sidebar.
- Feeds can be **moved between folders** through the edit dialog.
  Folders cannot be moved (no reparenting, no drag-reorder).
- **Deleting a non-empty folder deletes its feeds** (and, through the
  existing cascade, their entries) — including feeds in subfolders.
  A confirmation modal must show **how many feeds** the deletion
  removes.

## Design notes

- **Schema** (SQLite cannot alter constraints — follow the
  `addColumn` / `rebuildFeeds` precedent in `store`):
  - `folders(id INTEGER PRIMARY KEY, name TEXT NOT NULL,
    parent_id INTEGER REFERENCES folders(id))` — `parent_id` NULL =
    top level; enforce "one level" in code (never accept a parent
    that itself has a parent) rather than with a constraint SQLite
    cannot express.
  - `feeds.folder_id INTEGER REFERENCES folders(id)` — NULL =
    folderless. Additive via `addColumn`, so fresh and legacy
    databases converge without a rebuild; row ids untouched, entries
    stay attached.
  - The `(url, name, filter)` uniqueness triple is unchanged —
    folders are not part of subscription identity.
- **Deletion**: not a blind FK cascade — the store gets an explicit
  `DeleteFolder` that runs in one transaction: count the affected
  feeds (the confirmation modal needs this number anyway), delete the
  folder subtree, delete its feeds (entries follow the existing
  `ON DELETE CASCADE`). One query path, one count, no surprise.
  `foreign_keys` stays ON; the `PRAGMA foreign_keys = OFF` dance
  remains exclusive to the one-time `rebuildFeeds` migration.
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
| Folders vs tags | One folder per feed |
| Nesting | One level allowed (parent → subfolder → feeds), deeper rejected in code |
| Unread indicator | Dot, no number, left of the folder name; on if any contained feed has unread |
| Folder required? | No — "no folder" choice, folderless feeds at the sidebar top |
| Where managed | Dropdown in add/edit feed dialog + separate Manage folders dialog (create/rename/delete) |
| Moving feeds | Via the edit dialog; folders themselves are never moved |
| Deleting non-empty folder | Deletes the contained feeds; confirmation modal showing the feed count is mandatory |
| Ordering | Alphabetical within each level (no drag-reorder) |

## Out of scope

- Folders deeper than one level.
- Per-folder settings (sync interval, retention overrides).
- Drag-and-drop anywhere in the sidebar.
