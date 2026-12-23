# MFR — Minimalistic Feed Reader

## Vision

A single-binary desktop feed reader with a web-like UI in a native window.
No server, no frontend build step, no npm — plain HTML/CSS/JS embedded in
the binary.

## Decisions

| Topic | Decision |
|---|---|
| Interface | Native window via embedded WebView (`webview/webview_go`); UI embedded with `//go:embed`, no server |
| Storage | SQLite — single file DB (`modernc.org/sqlite`, pure Go) |
| Formats | RSS, Atom, JSON Feed (milestone 13) |
| Scope v1 | Core reading loop: add/list/remove feeds, sync, mark read/unread, browse & read articles, OPML import/export |
| Module path | `github.com/lupuscoding/mfr` |
| Quality gates | AGENTS.md: SOLID + clean code, ≥ 70% coverage over `./internal/...`, only valuable tests |
| Theming | Light/dark, default = system (`prefers-color-scheme`), header toggle cycles system → light → dark, persisted in `config.json` via the bridge (the webview's opaque origin makes `localStorage` unusable) |
| i18n | English default; all UI strings in `web/i18n.js` behind `t()`; tool UI only, feed contents never translated |

### Rejected alternatives
- **CLI / TUI**: user wants a window with a web-like UI.
- **Localhost server + browser or WebView frame**: rejected in favor of the
  strict "no server at all" WebView approach.
- **Plain-file storage**: read-state and unread counts get clumsy.

## Tech stack

| Concern | Choice |
|---|---|
| Window | `github.com/webview/webview_go` (WKWebView / WebView2 / WebKitGTK) |
| DB | `modernc.org/sqlite` (pure Go) |
| Feed parsing | `github.com/mmcdole/gofeed` (RSS, Atom, JSON Feed); OPML via `internal/opml` |
| HTML sanitization | `github.com/microcosm-cc/bluemonday` (feed content is untrusted) |
| UI | Vanilla HTML/CSS/JS via `//go:embed` — no npm, no bundler |
| Assertions (tests) | `github.com/stretchr/testify` (`require`/`assert`) |

## Project layout

```
mfr/
├── cmd/mfr/main.go          # open DB, start sync scheduler, open window
├── internal/
│   ├── store/               # SQLite schema + queries (feeds, entries, read state)
│   ├── fetch/               # fetch + parse feeds, periodic scheduler
│   ├── api/                 # JS↔Go bridge (methods bound into the webview)
│   ├── config/              # optional JSON config (sync interval)
│   └── opml/                # import/export
├── web/                     # index.html, app.js, style.css (embedded)
├── AGENTS.md                # architecture, coding & testing guidelines
├── plan.md
└── README.md
```

## Data model

```sql
feeds   (id, url, name, filter, title, site_url, last_fetched_at,
         last_error, watermark, UNIQUE(url, name, filter))
entries (id, feed_id, guid, title, link, author, published_at,
         content_html, is_read, starred, UNIQUE(feed_id, guid))
```

- **`url` is not unique by itself — `(url, name, filter)` is.** The
  same feed URL can be subscribed multiple times under different
  names/filters; each subscription is its own row and is fetched
  separately. Only an exact duplicate is rejected.
- `name` is the user-set display name; `title` is what the feed
  itself reports, refreshed on every sync. The UI shows `name` when
  set, otherwise falls back to `title`.
- `filter` is include-only and applied when entries are stored: keep
  an entry when its title contains the filter text (case-insensitive
  substring). An empty filter keeps everything. Filtered-out entries
  still advance the watermark — it marks what the feed has published,
  so clearing a filter later cannot flood the list with the entries
  it hid. Milestone 17 adds an opt-in per-feed checkbox to match the
  entry's tag-stripped content as well (default off =
  title-only).
- Unread counts derived: `SELECT feed_id, COUNT(*) ... WHERE is_read = 0`.
- `guid` falls back to link, then to a hash of title+date when missing.
- `feeds.last_error` holds fetch failures so one broken feed never blocks others.

## JS↔Go bridge

Bound object `window.mfr`, an async dispatcher: methods take a method
name plus arguments and return Promises resolving to JSON:

- `listFeeds()` — feeds + unread counts
- `listEntries(filter)` — filter: feedID, unreadOnly, limit, offset
- `getEntry(id)` — full sanitized content
- `addFeed(url, name, filter)` / `removeFeed(id)`
- `updateFeed(id, name, filter)` — pencil-modal save; URL is not
  changeable here (watermark and read state belong to the subscription)
- `markRead(ids, bool)`
- `syncNow()` — kicks off async sync, returns immediately
- `exportOPML()` / `importOPML(xml)`

Async pattern: sync runs in a Go goroutine; on completion it notifies the UI
via `w.Dispatch()` + `w.Eval("window.mfr.emit('sync-done')")` so the bridge
never blocks on network I/O.

## UI (single page, three panes)

- **Sidebar**: feeds with unread counts, an "Add feed" button, per-feed
  error indicator; a pencil opens the feed modal for an existing feed
- **Feed modal** (shared by add and edit): url (required, URL input),
  name (optional display name), filter (optional title substring),
  Save + Cancel. Add mode: all three fields editable. Edit mode: URL
  is shown but locked, name and filter editable. Empty name falls
  back to the feed-provided title
- **List pane**: entries (title · feed · date), unread marked with a
  dot and bold text, read entries dimmed
- **Reader**: sanitized article HTML, auto-mark-read on open
- **Settings**: gear in the header opens a modal with the sync interval,
  the retention window, and OPML import/export
- **Header**: last-synced indicator, theme toggle, manual sync
- **Keyboard**: `j/k` navigate, `m` toggle read, `s` star, `r` refresh

All feed-provided HTML is sanitized in Go with bluemonday before it reaches
the DOM.

## Theming (light/dark)

- Default follows the system via the `prefers-color-scheme` media query.
- A header toggle button cycles **system → light → dark** (icon shows the
  active mode); the choice persists in `config.json` via the `setTheme`
  bridge call and is restored on start (never `localStorage`: the webview
  serves the page from an opaque origin where storage throws).
- Implementation: CSS custom properties for the palette;
  `data-theme="light|dark"` on `<html>` overrides the media query, while
  unset means "follow system".
- Feed content only changes colors with the theme — it is never altered.

## Internationalization (i18n)

- English is the default and, for v1, the only locale.
- **Only the tool's UI is translated**, never feed contents.
- All user-visible strings live in `web/i18n.js` as a per-locale
  dictionary; `t('key')` looks the string up with an English fallback.
  Adding a language later = adding a dictionary (and later a language
  picker) — no strings need to be touched in the HTML/JS logic.
- Hardcoded user-visible English in `web/` is prohibited (see AGENTS.md).
- **Multi-locale delivery (decided)**: one `web/locales/<lang>.js`
  per language, inlined by `web/embed.go` — the page has a null base
  URL, so neither relative script tags nor `fetch()` can load locale
  files at runtime. Language resolves from `navigator.language` with
  a `language` override in `config.json`; a Go test enforces key
  parity against `en`. Milestone 15 ships this infrastructure only;
  the translations themselves are deferred (see
  docs/concepts/i18n-languages.md).

## Sync strategy

- Fetch on startup
- Background ticker (default 15 min, tunable via `syncIntervalMinutes`
  in `~/.config/mfr/config.json`)
- Manual refresh button / `r`
- Every sync — startup, ticker, or manual — notifies the UI: refresh
  the lists, show the toast, update the last-synced indicator
- Failures recorded in `feeds.last_error`, shown in the sidebar

## Build / platform notes

- **Linux**: `webkit2gtk` dev libraries required to build; WebKitGTK at
  runtime. `make build` / `make check` set `PKG_CONFIG_PATH` to the
  bundled 4.0→4.1 pkg-config shim automatically.
- **macOS**: works out of the box (WKWebView) but can only be **built
  on a Mac** — cgo needs the Apple SDK and the WebKit framework, so a
  Linux machine cannot cross-compile it. With Xcode CLT installed:
  `make build-macos` (no shim needed there).
- **Windows**: WebView2 runtime (preinstalled on Windows 11).
  Builds **on Windows** with the mingw-w64 toolchain (`make
  build-windows` from an MSYS2 shell). The build has not been tested yet.

## Implementation order

Milestones 13+ come from docs/concepts/: their numbers are **stable
identifiers** (never renumbered) — the living build order is the
priority list in docs/concepts/README.md.

**Version 1.1.0 scope** (decided 2026-12-21): folders (14), mark
feed as read (16), content-aware filter (17), full-text search (21);
built in that order.

0. **Docs** — `AGENTS.md` with approved content ✅
1. **Skeleton** — `go mod init github.com/lupuscoding/mfr`, empty webview window opens ✅
2. **Store** — schema + CRUD (feeds, entries, read state) ✅
3. **Fetch** — add feed → parse → store; sync loop + scheduler ✅
4. **Bridge + UI** — list feeds/entries, read article, mark read
   end-to-end; three-pane layout, theming (system/light/dark toggle),
   all strings via `t()` from day one ✅
5. **OPML** — import/export, unread counts, error display ✅
6. **Polish** — keyboard shortcuts, scheduling config; make read vs
   unread entries clearly distinguishable; theme contrast tweaks ✅
7. **Sync visibility** — last-synced indicator; startup and ticker
   syncs notify the UI like manual syncs ✅
8. **Settings menu** — sync interval + retention window + OPML
   import/export in a modal; changes apply without restart ✅
9. **Feed editing** — "Add feed" button opens the feed modal (url,
   name, filter, Save/Cancel); pencil reopens it for an existing feed
   with the URL locked; custom name is the display name (falls back
   to the feed title) and survives sync; per-feed filter stores only
   entries whose title contains the filter text (case-insensitive
   substring, empty = keep all); subscriptions unique on
   (url, name, filter) so one URL can be added repeatedly ✅
10. **Retention & filtering** — ~~drop entries older than N days~~
    (done in 8: prune + skip on fetch), store only entries matching
    a feed's filter (semantics decided in 9, applied at store time);
    unfiltered feeds keep everything in the window ✅
11. **Stars & mark-unread** — star button (star replaces the unread
    dot and survives read state, starred entries exempt from pruning),
    visible mark-unread button, `s` keybinding ✅
12. **Link-out** — per-article ↗ button opening it in the default
    browser via an `openExternal` bridge (http/https only, validated
    in Go since feed content is untrusted); in-article links route
    through the same bridge instead of `window.open` ✅
13. **JSON Feed** — JSON Feed URLs subscribe like RSS/Atom; `gofeed`
    already sniffs the format (spike verified), so this is fixtures +
    tests in `internal/fetch` — no new dependency, no schema or UI
    change, no `Accept`-header change. Details:
    docs/concepts/json-feed.md
14. **Folders** — sidebar groups feeds around an invisible **root
    folder** that holds top-level feeds and folders, so every feed
    always belongs to a folder ("no folder" = root, rendered at the
    sidebar top as today); nesting one level below root (root →
    folder → subfolder → feeds, deeper rejected at creation); within
    any folder feeds are listed first, then subfolders, each
    alphabetical; a folder row shows an unread **dot** (no number)
    when any contained feed has unread; folders are created first via
    a Manage folders dialog and chosen from a dropdown in the
    add/edit feed dialog; feeds move between folders through the edit
    dialog, folders are never moved; deleting a non-empty folder
    deletes its feeds behind a confirmation modal showing the feed
    count (root is never deletable); OPML import/export keeps the
    nesting. Details: docs/concepts/folders.md ✅
15. **Language infrastructure** — one `web/locales/<lang>.js` per
    language, inlined by `web/embed.go` (the null base URL rules out
    runtime loading); `t()` resolves `navigator.language` with a
    `language` override in `config.json`; a Go test enforces key
    parity against `en`. No second language and no language picker
    yet — both arrive with the first contributed translation.
    Details: docs/concepts/i18n-languages.md
16. **Mark feed as read** — "Mark all as read" button in the entry
    list heading next to the feed title; marks every entry of the
    currently opened feed as read in one click (store-side single
    `UPDATE`, `markFeedRead` bridge method). Read-only direction (no
    bulk mark-unread), hidden in the All feeds view, no
    confirmation, failure via the existing toast. Details:
    docs/concepts/mark-feed-read.md
17. **Content-aware filter** — the feed dialog's title filter gains
    an "also match content" checkbox (default off = today's
    title-only behavior): with it on, an entry is stored when its
    title **or** its tag-stripped content contains the filter text
    (case-insensitive substring; empty filter keeps all). A settings
    checkbox (`filterContentByDefault`, default false) pre-checks
    the box for **new** feeds only — existing feeds stay disabled
    until enabled per feed. Uniqueness grows to
    `(url, name, filter, filter_content)` via the existing
    `rebuildFeeds` gate; watermark semantics unchanged (dropped
    entries still advance it); a future readability full text is
    never re-filtered. Details: docs/concepts/content-filter.md
18. **App tour** — first run offers a Start/Dismiss dialog
    (`tourSeen` flag in config.json, set on dismiss or completion;
    re-openable from settings); eight spotlighted steps with stable
    ids inserted relative to each other (after/before/append — a
    missing target element is skipped) so future features slot in
    without renumbering: layout (panes, indicators, All feeds),
    add-feed (full dialog + synthetic example feed), navigation
    (j/k inline), reader-actions (star/read-state buttons + sync
    and r), open-in-browser, remove-feed (removes the example),
    settings (incl. theme button), OPML. The example feed is an
    embedded 3–5-post fixture parsed via gofeed and added by a new
    `addExampleFeed` bridge method; the syncer skips non-http(s)
    URLs so it never records an error. Details:
    docs/concepts/app-tour.md
19. **Version hint** — a footer bar spans the bottom of the layout
    with the build version at its right side (left side empty). The
    version comes from a `version.Version` ldflags var (default
    `dev`); the Makefile `build-*` targets inject
    `git describe --tags --always`. Exposed to the UI by a
    `getVersion` bridge method called once at startup. Verbatim,
    not translated. Details: docs/concepts/version-hint.md
20. **Feed alerts** — per-feed "alert on new posts" checkbox
    (default off, inert migration). After an auto-sync only
    (scheduler `Run` incl. startup, never manual ↻), exactly one
    message lists each alerting feed with its count of newly
    inserted unread rows (filter/watermark/backfill rows never
    count): `Sync` returns a report carried only by `OnSync` into an
    `alerts` array on the `sync-done` payload; JS calls the new
    `notifyNative` bridge (injected func, `gen2brain/beeep` wired in
    `cmd/mfr`) only while the window is unfocused — the in-app toast
    stays unchanged (never shows alert content). Additive `alert`
    column — no uniqueness change.
    Details: docs/concepts/feed-alert.md
21. **Full-text search** — a persistent search box atop the entry
    list (`/` focuses it, `Esc` clears) filters the **current view**
    by title and body text: FTS5 (`entries_fts`, rowid =
    `entries.id`, unicode61), each query term quoted with a prefix
    wildcard and ANDed, diacritics folded, results in normal
    newest-first order, min 2 chars + 150 ms debounce. Index written
    beside the entry upsert (`RETURNING id`, same tx — re-syncs
    refresh it), kept consistent by an `AFTER DELETE` trigger (one
    statement covers prune and every cascade; orphans would
    otherwise accumulate), backfilled on open
    via `store.StripHTML` (shared with the content filter). No new
    dependency, no schema column on `entries`. Details:
    docs/concepts/full-text-search.md

## Quality gates (from AGENTS.md)

- `gofmt` + `go vet` clean; SOLID and clean code are prerequisites
- **≥ 70% statement coverage** across `./internal/...`
  (`cmd/` and webview glue excluded)
- Only valuable tests: behavior/regression-catching; no third-party,
  trivial, or implementation-detail tests
- Table-driven, deterministic, no real network, no sleeps, testify for
  assertions

## Deferred (post-v1)

Full-text search, full-text fetch (readability-style) — drafts in
docs/concepts/ awaiting their open questions.

- **Windows build** — native build on Windows with mingw-w64
  (`make build-windows` from an MSYS2 shell); no code changes
  expected, never tested.
- **Languages** — the infrastructure lands as milestone 15; the
  actual translations (German, Spanish, Chinese, Japanese, Swedish,
  Finnish) are contributed later, gated by the key-parity test.
