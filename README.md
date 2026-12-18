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
are reported on startup instead of being silently ignored.