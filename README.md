# MFR - Minimalistic Feed Reader

A single-binary desktop feed reader with a native window (WebView) and an
embedded HTML/JS UI. No server, no frontend build step.

Documentation:

- [docs/manual.md](docs/manual.md) — user manual: panes, dialogs,
  settings, shortcuts, where data lives, known limitations.
- [docs/concepts/](docs/concepts/) — drafts of features planned for
  after v1.

## Build

Requires GTK3 and WebKitGTK development libraries:

    sudo apt-get install -y libgtk-3-dev libwebkit2gtk-4.1-dev

Ubuntu 26.04+ no longer ships `webkit2gtk-4.0`, which `webview_go` expects
via pkg-config — use the bundled compatibility shim. The Makefile puts it
on `PKG_CONFIG_PATH` for you:

    make build     # host OS binary -> build/<os>/mfr
    make check     # gofmt + vet + JS syntax + tests + coverage + build
    make test      # go test ./...
    make cover     # coverage over ./internal/... (gate: >= 70%)
    make run       # build and start

Other targets: `build-linux`, `build-macos`, `build-windows`, `vet`,
`fmt`, `js`, `clean`. Cross-arch builds take `GOARCH`, e.g.
`make build-linux GOARCH=arm64`.

Without make:

    PKG_CONFIG_PATH=$PWD/build/pkgconfig go build -o build/$(go env GOOS)/mfr ./cmd/mfr

Binaries are written to `build/{os}/{binary}` — e.g. `build/linux/mfr`.

### macOS

macOS binaries can only be built **on macOS**: `webview_go` is cgo and
needs the Apple SDK plus the WebKit framework, so a Linux machine cannot
cross-compile them. On a Mac with the Xcode Command Line Tools
(`xcode-select --install`), clone the repository and run

    make build-macos        # -> build/darwin/mfr

The pkg-config shim is Linux-only and unnecessary on macOS.

### Windows (deferred)

Cross-compiling windows/amd64 from Linux needs a mingw-w64 C compiler
(`sudo apt install gcc-mingw-w64`); no code changes are required, but the
build has never been run — Windows stays on the deferred list in
plan.md. `make build-windows` fails with that hint when the compiler is
missing.

## Configuration

Settings live in `~/.config/mfr/config.json` (or
`$XDG_CONFIG_HOME/mfr/config.json`) and can be edited in the app via
the gear button in the header — changes apply immediately, no restart:

    {"syncIntervalMinutes": 30, "retentionDays": 45}

- `syncIntervalMinutes` — background sync interval (default 15).
- `retentionDays` — entries older than this are deleted on every
  sync and never stored in the first place (default 30, max 90).
  Entries without a publication date and starred entries are always
  kept.

Editing the file by hand works too: omitted or non-positive values
fall back to the defaults, and unknown keys are reported on startup
instead of being silently ignored. The effective settings are printed
on startup, e.g. `mfr: background sync every 15m0s, entries kept 30 days`.

## Feeds

"Add feed" at the top of the sidebar opens a dialog with three
fields; the ✎ button on a feed row reopens it for an existing feed:

- **Feed URL** — the feed's XML address. Required, and locked once
  the subscription exists.
- **Display name** — optional; the sidebar shows it instead of the
  title the feed itself reports. Syncs never overwrite it.
- **Title filter** — optional, include-only: from then on only
  entries whose title contains this text (ignoring case) are
  stored. It never removes entries already in the database; leave
  it empty to keep everything.

The same URL can be subscribed several times with different names or
filters — each subscription has its own entries and read state. Only
an exact duplicate is rejected.

## Reading

Clicking an entry opens it in the reader pane. The toolbar above the
article stars it, marks it unread again, or opens the original with
↗ — links inside the article open in your default browser too, never
inside the app. Only `http`/`https` links are handed to the browser.

Known limitation: if the browser is already running and minimized,
it may open the link without restoring its window. That focus
decision belongs to the browser and window manager, not MFR.

## Keyboard shortcuts

| Key | Action |
|---|---|
| `j` / `k` | Next / previous entry — opens it and marks it read |
| `m` | Toggle read / unread of the open entry |
| `s` | Star / unstar the open entry |
| `r` | Sync now |
| `Esc` | Close a dialog |

`j`/`k` follow the vim convention used by Google Reader, Feedly and
friends. Shortcuts are ignored while you are typing in a text field.

## Syncing

All three triggers run the **same sync** — fetch every feed, store new
articles, record per-feed errors, then refresh the lists and show a
"Sync complete" toast:

- once at startup,
- in the background every `syncIntervalMinutes` (default 15),
- on demand with `r` or the refresh button in the header.

If no feed published anything new, the only visible change is the brief
toast. To verify the background ticker, set a short interval, restart,
and check the startup log line.