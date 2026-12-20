// Package windowstate remembers the desktop Reader's window — size,
// position and whether it was maximised (ROADMAP item 12) — in grimoire's
// config directory, next to the Reader's other state files. It has no Wails
// or cgo dependency, so it is tested on its own.
package windowstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// FileName sits next to reader-settings.json.
const FileName = "reader-window.json"

// Rect is a window's or a screen's bounds.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// State is the window as it was last left: its normal (unmaximised) bounds,
// so un-maximising after a restart returns to them, and whether it was
// maximised.
type State struct {
	Rect
	Maximised bool `json:"maximised,omitempty"`
}

// Load reads the saved state. ok is false when there is none, or it can't
// be used (unreadable, or not a real size): the window then opens as it
// would on a first run.
func Load(dir string) (State, bool) {
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return State{}, false
	}
	var s State
	if json.Unmarshal(data, &s) != nil || s.Width <= 0 || s.Height <= 0 {
		return State{}, false
	}
	return s, true
}

// Save writes the state atomically (temp file and rename).
func Save(dir string, s State) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding window state: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".tmp-window-*.json")
	if err != nil {
		return fmt.Errorf("saving window state: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return fmt.Errorf("saving window state: %w", err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, FileName)); err != nil {
		return fmt.Errorf("saving window state: %w", err)
	}
	return nil
}

// Clamp keeps a saved size at least the window's minimum.
func Clamp(s State, minWidth, minHeight int) State {
	s.Width = max(s.Width, minWidth)
	s.Height = max(s.Height, minHeight)
	return s
}

// minVisible is how much of the window must be on some screen, in each
// direction, for the user to grab its title bar and move it.
const minVisible = 100

// OnScreen reports whether enough of r is on one of the screens — false
// when the monitor it was on has been unplugged.
func OnScreen(r Rect, screens []Rect) bool {
	for _, s := range screens {
		w := min(r.X+r.Width, s.X+s.Width) - max(r.X, s.X)
		h := min(r.Y+r.Height, s.Y+s.Height) - max(r.Y, s.Y)
		if w >= min(minVisible, r.Width) && h >= min(minVisible/2, r.Height) {
			return true
		}
	}
	return false
}
