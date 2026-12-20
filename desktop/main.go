// Command grimoire-reader is the desktop Reader (ADR-0004): a native window
// (Wails v3, the OS's own webview) showing the React UI in web/. The webview is fed by internal/reader's HTTP handler through Wails'
// in-process asset server, so no TCP port is ever opened.
//
// It lives in its own Go module so that the CLI module stays cgo-free: Wails
// needs cgo (WebKit on macOS, GTK4 + WebKitGTK on Linux), and keeping it out
// of the root module means `go test ./...`, lint, govulncheck and deadcode
// for the CLI never need those system libraries.
package main

import (
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/reader"
	"github.com/carloslimasis/grimoire/internal/reader/webdist"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	appName = "Grimoire Reader"
	// appID is the reverse-DNS id the packaged app is known by: the macOS
	// CFBundleIdentifier (build/darwin/Info.plist) and, on Linux, the GTK
	// application id — which becomes the Wayland app_id, so it must match the
	// installed .desktop file's name (build/linux/) for the window to get its
	// icon and group under the launcher entry.
	appID = "io.github.carloslimasis.grimoire.Reader"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("%s: %v", appName, err)
	}
}

func run() error {
	// Without the embedded UI the window would only show the API-only
	// placeholder page; fail loudly at startup instead.
	if !webdist.Enabled {
		return errors.New("built without the web UI: build with -tags embedweb (make desktop)")
	}

	// Same config and progress files as the CLI (ADR-0004). The env override
	// points the app at another library (development, demos).
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	libraryDir := cfg.LibraryDir
	if envDir := os.Getenv("GRIMOIRE_LIBRARY_DIR"); envDir != "" {
		libraryDir = envDir
	}

	srv, err := reader.NewServer(libraryDir, config.Dir())
	if err != nil {
		return fmt.Errorf("opening library: %w", err)
	}

	// GRIMOIRE_READER_DEBUG=1 logs every request the webview makes to the
	// asset server (method, path, status) — the quickest way to see what the
	// UI is doing when something doesn't load.
	logLevel := slog.LevelInfo
	if os.Getenv("GRIMOIRE_READER_DEBUG") != "" {
		logLevel = slog.LevelDebug
	}

	app := application.New(application.Options{
		Name:        appName,
		LogLevel:    logLevel,
		Description: "Read the books grimoire synced to your Local Library",
		Assets: application.AssetOptions{
			Handler: srv.Handler(),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Linux: application.LinuxOptions{
			ApplicationID: appID,
		},
	})

	// The Vault Folder is chosen with the OS's own folder dialog (vault.go).
	srv.PickFolder = func() (string, error) {
		return app.Dialog.OpenFile().
			SetTitle("Choose the Vault Folder").
			SetMessage("The folder in your Obsidian vault where Notebooks are kept").
			CanChooseFiles(false).
			CanChooseDirectories(true).
			CanCreateDirectories(true).
			PromptForSingleSelection()
	}
	// Bring every Notebook up to date with annotations made while the Vault
	// Folder was unreachable (ADR-0008), off the UI's path.
	go srv.SyncNotebooks()

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "shelf",
		Title:     appName,
		Width:     1280,
		Height:    860,
		MinWidth:  720,
		MinHeight: 520,
		URL:       "/",
		// Matches the Opening's night scene (web/src/index.css, .opening),
		// the first thing the UI paints, so the window doesn't flash before it.
		BackgroundColour: application.NewRGB(0x0b, 0x08, 0x06),
	})

	return app.Run()
}
