package windowstate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveThenLoad(t *testing.T) {
	dir := t.TempDir()
	want := State{Rect: Rect{X: 40, Y: 60, Width: 1400, Height: 900}, Maximised: true}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got, ok := Load(dir)
	if !ok || got != want {
		t.Errorf("Load = %+v, %v; want %+v", got, ok, want)
	}
}

func TestLoadWithoutAUsableFile(t *testing.T) {
	dir := t.TempDir()
	if _, ok := Load(dir); ok {
		t.Error("a missing file loaded")
	}
	for _, body := range []string{"{not json", `{"x":1,"y":1,"width":0,"height":500}`} {
		if err := os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := Load(dir); ok {
			t.Errorf("%q loaded", body)
		}
	}
}

func TestClamp(t *testing.T) {
	got := Clamp(State{Rect: Rect{Width: 300, Height: 900}}, 720, 520)
	if got.Width != 720 || got.Height != 900 {
		t.Errorf("Clamp = %+v", got)
	}
}

func TestOnScreen(t *testing.T) {
	screens := []Rect{{X: 0, Y: 0, Width: 1920, Height: 1080}, {X: 1920, Y: 0, Width: 1280, Height: 1024}}
	cases := map[string]struct {
		r    Rect
		want bool
	}{
		"on the main screen":        {Rect{X: 100, Y: 100, Width: 1280, Height: 860}, true},
		"on the second screen":      {Rect{X: 2000, Y: 50, Width: 1000, Height: 800}, true},
		"straddling both":           {Rect{X: 1500, Y: 0, Width: 1000, Height: 800}, true},
		"a sliver left on screen":   {Rect{X: 1900, Y: 1060, Width: 1000, Height: 800}, false},
		"on an unplugged monitor":   {Rect{X: 4000, Y: 0, Width: 1280, Height: 860}, false},
		"above every screen":        {Rect{X: 100, Y: -2000, Width: 1280, Height: 860}, false},
		"with no screens known yet": {Rect{X: 0, Y: 0, Width: 1280, Height: 860}, false},
	}
	for name, c := range cases {
		list := screens
		if name == "with no screens known yet" {
			list = nil
		}
		if got := OnScreen(c.r, list); got != c.want {
			t.Errorf("%s: OnScreen = %v, want %v", name, got, c.want)
		}
	}
}
