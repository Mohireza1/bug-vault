package platform

import "testing"

var screen1080 = Rect{X: 0, Y: 0, Width: 1920, Height: 1080}

func TestWindowStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := WindowState{Rect: Rect{X: 40, Y: 60, Width: 1000, Height: 700}, Maximised: true, Placed: true}

	if err := SaveWindowState(dir, want); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowState(dir); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadMissingOrCorruptGivesDefault(t *testing.T) {
	if got := LoadWindowState(t.TempDir()); got != DefaultWindowState() {
		t.Fatalf("missing file: got %+v", got)
	}

	dir := t.TempDir()
	minState := WindowState{Rect: Rect{X: -32000, Y: -32000, Width: 160, Height: 28}, Placed: true}
	if err := SaveWindowState(dir, minState); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowState(dir); got != DefaultWindowState() {
		t.Fatalf("minimised sentinel bounds must reset to default, got %+v", got)
	}
}

func TestFitKeepsVisibleWindow(t *testing.T) {
	s := WindowState{Rect: Rect{X: 100, Y: 100, Width: 1000, Height: 700}, Placed: true}
	if got := s.Fit([]Rect{screen1080}); got != s {
		t.Fatalf("visible window must be unchanged, got %+v", got)
	}
}

func TestFitDropsOffscreenPosition(t *testing.T) {
	// Saved on a second monitor that is no longer connected.
	s := WindowState{Rect: Rect{X: 3000, Y: 200, Width: 1000, Height: 700}, Placed: true}
	got := s.Fit([]Rect{screen1080})
	if got.Placed {
		t.Fatalf("offscreen position must be dropped, got %+v", got)
	}
	if got.Width != 1000 || got.Height != 700 {
		t.Fatalf("size must be kept, got %+v", got)
	}
}

func TestFitEnforcesMinAndMaxSize(t *testing.T) {
	tiny := WindowState{Rect: Rect{Width: 10, Height: 10}}
	if got := tiny.Fit(nil); got.Width != MinWidth || got.Height != MinHeight {
		t.Fatalf("min size not enforced: %+v", got)
	}

	huge := WindowState{Rect: Rect{X: 0, Y: 0, Width: 5000, Height: 4000}, Placed: true}
	got := huge.Fit([]Rect{screen1080})
	if got.Width > screen1080.Width || got.Height > screen1080.Height {
		t.Fatalf("size must fit the screen: %+v", got)
	}
}

func TestFitPullsOverhangingWindowInside(t *testing.T) {
	s := WindowState{Rect: Rect{X: 1500, Y: 800, Width: 1000, Height: 700}, Placed: true}
	got := s.Fit([]Rect{screen1080})
	if got.X+got.Width > screen1080.Width || got.Y+got.Height > screen1080.Height {
		t.Fatalf("window still overhangs: %+v", got)
	}
}

func TestFitClampsUnplacedDefaultToSmallScreen(t *testing.T) {
	smallScreen := Rect{X: 0, Y: 0, Width: 1093, Height: 576}
	got := DefaultWindowState().Fit([]Rect{smallScreen})
	if got.Placed {
		t.Fatalf("unplaced state must remain unplaced, got %+v", got)
	}
	if got.Width != 1093 || got.Height != 576 {
		t.Fatalf("expected default clamped to 1093x576, got %+v", got)
	}
}
