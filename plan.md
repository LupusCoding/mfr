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
| Formats | RSS + Atom (JSON Feed deferred to post-v1) |
| Scope v1 | Core reading loop: add/list/remove feeds, sync, mark read/unread, browse & read articles, OPML import/export |
| Module path | `github.com/lupuscoding/mfr` |
| Quality gates | AGENTS.md: SOLID + clean code, ≥ 70% coverage over `./internal/...`, only valuable tests |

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
| Feed parsing | `github.com/mmcdole/gofeed` (RSS + Atom + OPML) |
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
│   └── opml/                # import/export
├── web/                     # index.html, app.js, style.css (embedded)
├── AGENTS.md                # architecture, coding & testing guidelines
├── plan.md
└── README.md
```

## Data model

```sql
feeds   (id, url UNIQUE, title, site_url, last_fetched_at, last_error)
entries (id, feed_id, guid, title, link, author, published_at,
         content_html, is_read, UNIQUE(feed_id, guid))
```

- Unread counts derived: `SELECT feed_id, COUNT(*) ... WHERE is_read = 0`.
- `guid` falls back to link, then to a hash of title+date when missing.
- `feeds.last_error` holds fetch failures so one broken feed never blocks others.

## JS↔Go bridge

Bound object `window.mfr`, methods return JSON strings (synchronous):

- `listFeeds()` — feeds + unread counts
- `listEntries(filter)` — filter: feedID, unreadOnly, limit, offset
- `getEntry(id)` — full sanitized content
- `addFeed(url)` / `removeFeed(id)`
- `markRead(ids, bool)`
- `syncNow()` — kicks off async sync, returns immediately
- `exportOPML()` / `importOPML(xml)`

Async pattern: sync runs in a Go goroutine; on completion it notifies the UI
via `w.Dispatch()` + `w.Eval("window.mfr.emit('sync-done')")` so the bridge
never blocks on network I/O.

## UI (single page, three panes)

- **Sidebar**: feeds with unread counts, add-feed input, OPML import/export,
  per-feed error indicator
- **List pane**: entries (title · feed · date), unread highlighted
- **Reader**: sanitized article HTML, auto-mark-read on open
- **Keyboard**: `j/k` navigate, `m` toggle read, `r` refresh

All feed-provided HTML is sanitized in Go with bluemonday before it reaches
the DOM.

## Sync strategy

- Fetch on startup
- Background ticker (default 15 min)
- Manual refresh button / `r`
- Failures recorded in `feeds.last_error`, shown in the sidebar

## Build / platform notes

- **Linux**: `webkit2gtk` dev libraries required to build; WebKitGTK at runtime
- **macOS**: works out of the box (WKWebView)
- **Windows**: WebView2 runtime (preinstalled on Windows 11)

## Implementation order

0. **Docs** — `AGENTS.md` with approved content ✅
1. **Skeleton** — `go mod init github.com/lupuscoding/mfr`, empty webview window opens
2. **Store** — schema + CRUD (feeds, entries, read state)
3. **Fetch** — add feed → parse → store; sync loop + scheduler
4. **Bridge + UI** — list feeds/entries, read article, mark read end-to-end
5. **OPML** — import/export, unread counts, error display
6. **Polish** — keyboard shortcuts, sanitization pass, scheduling config

## Quality gates (from AGENTS.md)

- `gofmt` + `go vet` clean; SOLID and clean code are prerequisites
- **≥ 70% statement coverage** across `./internal/...`
  (`cmd/` and webview glue excluded)
- Only valuable tests: behavior/regression-catching; no third-party,
  trivial, or implementation-detail tests
- Table-driven, deterministic, no real network, no sleeps, testify for
  assertions

## Deferred (post-v1)

JSON Feed support, full-text search, full-text fetch (readability-style),
stars/folders/filters, dark mode.
