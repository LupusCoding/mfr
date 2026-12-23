# MFR user manual

MFR (Minimalistic Feed Reader) is a single-binary desktop app: one
executable, a native window, no server, no account. Feeds, entries and
read state live in a local SQLite file; the only network traffic is
fetching the feeds you subscribe to.

## Building and running

See the [README](../README.md) for dependencies and the one-line build.
With the Makefile:

    make build     # -> build/<os>/mfr
    make run       # build and start

## The window

Three panes plus a header:

| Area | What it does |
|---|---|
| Header, ⚙ | Settings dialog (sync interval, retention, OPML) |
| Header, ◐ | Cycles the theme: system → light → dark |
| Header, ↻ | Syncs now (same sync the timer runs) |
| Header, *Last synced …* | Age of the last completed sync |
| Left pane | Feed list — **Add feed** button, one row per subscription |
| Middle pane | Entry list for the selected feed (or *All feeds*) |
| Right pane | Reader for the open entry |

## Feeds

**Add feed** opens a dialog with these settings:

- **Feed URL** (required) — the feed's XML/JSON address. Once the
  subscription exists the URL is locked: it belongs to the
  subscription's watermark and read state, so editing shows it
  read-only.
- **Display name** (optional) — shown in the sidebar instead of the
  title the feed reports. Syncs never overwrite it.
- **Title filter** (optional) — include-only: from then on, only
  entries whose title contains this text (ignoring case) are stored.
  It never deletes entries already stored; empty keeps everything.
- **Also match content** — greyed out while the filter is empty;
  once the filter has text, an entry is stored when its title *or*
  its content (HTML tags stripped) contains it, ignoring case. Off
  by default, so title-only stays the norm; the Settings dialog can
  pre-check it for new feeds, and existing feeds keep their current
  behaviour until you switch them on here.

The ✎ button on a feed row reopens the same dialog for that feed, ✕
removes the feed together with its entries. Rows show an unread badge,
and a feed whose last sync failed gets a ⚠ in front of a muted name
(hover the row for the error).

The same URL may be subscribed several times with different names,
filters or match modes — each subscription keeps its own entries and
read state. Only an exact (URL, name, filter, content-flag)
duplicate is rejected.

## Folders

The sidebar groups feeds around folders: folderless feeds sit at the
top, folders follow alphabetically, and inside a folder come its
feeds first, then its subfolders — each alphabetically. A folder row
shows a dot when anything inside it (or in one of its subfolders) is
unread. Clicking a folder row collapses or expands it — folders are
pure grouping, so clicking never changes the entry list — and the
collapsed state lasts until the app closes.

Folders nest one level: a folder holds feeds and, optionally,
subfolders; subfolders hold feeds only.

- **Choosing a folder** — the Add feed and Edit feed dialogs have a
  **Folder** dropdown; *No folder* puts the feed at the sidebar top.
  The ✎ dialog also moves an existing feed between folders.
- **Manage folders** (button under the sidebar list) creates,
  renames, and deletes folders. Creating asks for a name and a
  location (top level or an existing folder); renaming happens
  inline in the list.
- **Deleting** a folder deletes its feeds too — including feeds in
  subfolders — after a confirmation that shows how many feeds go
  away. Entries follow their feeds.

OPML import creates the folders its outlines name (two levels deep
at most), and export nests feeds under folder outlines, so a round
trip keeps the grouping.

## Reading

Click an entry in the list to open it; opening marks it read. The
reader toolbar holds:

- **★ / ☆** — star or unstar. Stars survive read state and exempt the
  entry from retention pruning.
- **Mark unread / Mark read** — manual read-state toggle.
- **↗** — open the original article in the default browser (inert if
  the entry has no link).

**Mark all as read** (in the entry-list heading) marks every entry
of the open feed as read in one click. The button is hidden in the
*All feeds* view — it never marks everything at once; per-entry
**Mark unread** remains the way back.

**Search** — the box under the heading filters the list you are
looking at: in a feed that feed's entries, in *All feeds* everything.
It matches titles and article text from two characters on, ignoring
case, and results keep their normal newest-first order — open, star
and read-state actions work on them as usual. `Esc` clears the
query. Search only sees what is inside the retention window; pruned
entries cannot be found.

A feed whose last sync failed shows the reason below the posts
heading — "⚠ Sync failed: …" — until a sync succeeds again.

Links inside an article also open in the default browser — never
inside the window. Only `http`/`https` links are handed over.

Article HTML from feeds is untrusted and is sanitized before it
reaches the pane.

## Settings

- **Sync interval (minutes)** — background sync period, 1–1440.
- **Keep entries for (days)** — retention window, 1–90. Older entries
  are deleted on every sync and never stored in the first place.
  Entries without a publication date and starred entries are always
  kept.
- **Load old entries on sync** — off (default): a sync only stores
  entries *newer* than the newest one already stored, so adding a feed
  never floods the list with its whole archive. On: older entries
  inside the keep window are fetched too, marked as read.
- **Content filter on by default for new feeds** — off (default):
  the *Also match content* box in the add-feed dialog starts
  unchecked. On: it starts checked for new feeds. Existing feeds are
  unaffected either way — enable the content filter per feed in its
  edit dialog.
- **Import OPML / Export OPML** — import merges (existing
  subscriptions are skipped, a toast reports added/skipped counts);
  export shows the current subscriptions as OPML text to copy.

Changes apply immediately; no restart.

## Syncing

All three triggers run the same sync — fetch every feed, store new
entries, record per-feed errors, refresh the lists, toast *Sync
complete*:

- once at startup,
- in the background every sync interval,
- on demand with ↻ or `r`.

New entries are only those published after the newest entry already
stored (the feed's watermark), so routine syncs are quiet. Feeds that
never publish real dates don't advance it.

## Keyboard shortcuts

| Key | Action |
|---|---|
| `j` / `k` | Next / previous entry — opens it and marks it read |
| `m` | Toggle read / unread of the open entry |
| `s` | Star / unstar the open entry |
| `r` | Sync now |
| `/` | Focus the search box |
| `Esc` | Close the open dialog; in the search box, clear the query and leave it |

Shortcuts are ignored while you type in a text field — `/` only
jumps to the search box when no field has focus.

## Where data lives

| What | Path |
|---|---|
| Entries, feeds, read state | `$XDG_DATA_HOME/mfr/mfr.db` (default `~/.local/share/mfr/mfr.db`) |
| Settings | `$XDG_CONFIG_HOME/mfr/config.json` (default `~/.config/mfr/config.json`) |

The config file can be edited by hand; unknown keys are reported on
startup instead of ignored, and the effective settings are printed on
every start.

MFR stores no other state: there is no cache directory, no telemetry,
and nothing in the browser sense — the window's webview runs from an
opaque origin, which is why settings go through `config.json` rather
than `localStorage`.

## Known limitations

- **Browser focus** — if the browser is already running and
  minimized, it may open the link without restoring its window. That
  focus decision belongs to the browser and the window manager, not
  MFR.
- **macOS build** — macOS binaries must be built on a Mac
  (`make build-macos`); a Linux machine cannot cross-compile them.
- **Windows** — untested, deferred (see plan.md).
- **Language** — the UI is English-only for v1; translation
  infrastructure is a post-v1 concept
  ([concepts/i18n-languages.md](concepts/i18n-languages.md)).
- **Cloudflare-protected feeds** — sites behind Cloudflare's bot
  challenge (cults3d.com, for example) answer every non-browser
  client with 403; a real browser passes because it solves the
  challenge. MFR reports these feeds as "blocked by Cloudflare bot
  protection" — no user-agent or header change can get around it.
