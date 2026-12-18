// Command mfr opens the MFR feed reader window.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/webview/webview_go"

	"github.com/lupuscoding/mfr/internal/api"
	"github.com/lupuscoding/mfr/internal/config"
	"github.com/lupuscoding/mfr/internal/fetch"
	"github.com/lupuscoding/mfr/internal/store"
	"github.com/lupuscoding/mfr/web"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	st, err := openStore()
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	// A broken config file must not stop the app: log it and run
	// with the defaults.
	cfg, err := config.Load(configPath())
	if err != nil {
		log.Printf("mfr: %v (using defaults)", err)
	}
	// The window has no status bar; the terminal is where users can
	// confirm which interval actually took effect.
	log.Printf("mfr: background sync every %s", cfg.SyncInterval())

	syncer := fetch.NewSyncer(st, fetch.NewClient())

	w := webview.New(false)
	defer w.Destroy()

	bridge := api.New(ctx, st, syncer, func(event, data string) {
		w.Dispatch(func() {
			w.Eval(fmt.Sprintf("window.__mfr_emit(%q, %s)", event, data))
		})
	})
	if err := w.Bind("mfr", bridge.Dispatch); err != nil {
		log.Fatal(err)
	}

	w.SetTitle("MFR — Minimalistic Feed Reader")
	w.SetSize(1100, 760, webview.HintNone)
	page, err := web.Page()
	if err != nil {
		log.Fatal(err)
	}
	w.SetHtml(page)

	go syncer.Run(ctx, cfg.SyncInterval(), bridge.NotifySyncDone)

	w.Run()
}

// openStore opens the database in the user's data directory.
func openStore() (*store.Store, error) {
	dir, err := dataDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return store.Open(filepath.Join(dir, "mfr.db"))
}

// dataDir resolves $XDG_DATA_HOME/mfr, falling back to
// ~/.local/share/mfr.
func dataDir() (string, error) {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "mfr"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home dir: %w", err)
	}
	return filepath.Join(home, ".local", "share", "mfr"), nil
}

// configPath resolves $XDG_CONFIG_HOME/mfr/config.json, falling back
// to ~/.config/mfr/config.json. It returns "" when no home is known;
// config.Load treats that as "no file" and uses the defaults.
func configPath() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "mfr", "config.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "mfr", "config.json")
}
