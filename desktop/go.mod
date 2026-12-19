module github.com/carloslimasis/grimoire/desktop

go 1.26.12

// The desktop shell is part of the grimoire repository and imports its
// internal packages; always build against the code in this checkout.
replace github.com/carloslimasis/grimoire => ../

require (
	github.com/carloslimasis/grimoire v0.0.0-00010101000000-000000000000
	github.com/wailsapp/wails/v3 v3.1.0
)

require (
	github.com/BurntSushi/toml v1.6.0 // indirect
	github.com/coder/websocket v1.8.14 // indirect
	github.com/danieljoos/wincred v1.2.3 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	github.com/zalando/go-keyring v0.2.8 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)
