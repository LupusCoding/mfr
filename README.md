# MFR - Minimalistic Feed Reader

A single-binary desktop feed reader with a native window (WebView) and an
embedded HTML/JS UI. No server, no frontend build step.

## Build

Requires GTK3 and WebKitGTK development libraries:

    sudo apt-get install -y libgtk-3-dev libwebkit2gtk-4.1-dev

Ubuntu 26.04+ no longer ships `webkit2gtk-4.0`, which `webview_go` expects
via pkg-config — use the bundled compatibility shim:

    PKG_CONFIG_PATH=$PWD/build/pkgconfig go build -o build/$(go env GOOS)/mfr ./cmd/mfr

Binaries are written to `build/{os}/{binary}` — e.g. `build/linux/mfr`.

## Configuration

Background sync runs every 15 minutes by default. To change the
interval, create `~/.config/mfr/config.json` (or
`$XDG_CONFIG_HOME/mfr/config.json`):

    {"syncIntervalMinutes": 30}

Omitted or non-positive values fall back to the default. Unknown keys
are reported on startup instead of being silently ignored. The
effective interval is printed on startup, e.g.
`mfr: background sync every 15m0s`.

## Keyboard shortcuts

| Key | Action |
|---|---|
| `j` / `k` | Next / previous entry — opens it and marks it read |
| `m` | Toggle read / unread of the open entry |
| `r` | Sync now |
| `Esc` | Close the export dialog |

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