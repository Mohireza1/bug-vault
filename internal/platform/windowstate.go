package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Default and minimum window geometry.
const (
	DefaultWidth  = 1280
	DefaultHeight = 800
	MinWidth      = 800
	MinHeight     = 500
)

// Rect is a window or screen rectangle in pixels.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// WindowState is the persisted main-window geometry.
type WindowState struct {
	Rect
	Maximised bool `json:"maximised"`
	// Placed is false when there is no saved position, so the window should be
	// centred by the OS instead of placed at X/Y.
	Placed bool `json:"placed"`
	// NativePlacement is true when Rect was captured via Win32
	// GetWindowPlacement (RcNormalPosition in workspace coordinates) and should
	// be restored atomically via SetWindowPlacement.
	NativePlacement bool `json:"nativePlacement,omitempty"`
}

// DefaultWindowState is used on first launch or when saved state is unusable.
func DefaultWindowState() WindowState {
	return WindowState{Rect: Rect{Width: DefaultWidth, Height: DefaultHeight}}
}

// LoadWindowState reads <dir>/window.json. A missing or corrupt file yields the
// default state; it is never an error worth stopping startup for.
func LoadWindowState(dir string) WindowState {
	b, err := os.ReadFile(filepath.Join(dir, "window.json"))
	if err != nil {
		return DefaultWindowState()
	}
	var s WindowState
	if err := json.Unmarshal(b, &s); err != nil {
		return DefaultWindowState()
	}
	// Guard against previously persisted Windows minimised bounds (-32000, -32000, 160x28).
	if s.X <= -10000 || s.Y <= -10000 || s.Width < 200 || s.Height < 100 {
		return DefaultWindowState()
	}
	return s
}

// SaveWindowState writes <dir>/window.json atomically (unique temp file + rename).
func SaveWindowState(dir string, s WindowState) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(dir, "window.json"), b, 0o644)
}

// Fit makes a saved state safe to apply: it enforces the minimum size, shrinks
// the window to fit the largest screen, and discards the saved position unless
// the window is still reasonably visible on one of the screens (monitor
// unplugged, resolution changed...). With no screens known it only enforces
// sizes.
func (s WindowState) Fit(screens []Rect) WindowState {
	if s.Width < MinWidth {
		s.Width = MinWidth
	}
	if s.Height < MinHeight {
		s.Height = MinHeight
	}
	if len(screens) == 0 {
		return s
	}
	if !s.Placed {
		// Still clamp default/unplaced size to the primary screen work area so
		// the window never opens taller or wider than the display on high-DPI
		// laptops.
		primary := screens[0]
		if primary.Width > 0 && s.Width > primary.Width {
			s.Width = primary.Width
		}
		if primary.Height > 0 && s.Height > primary.Height {
			s.Height = primary.Height
		}
		return s
	}

	for _, sc := range screens {
		if visibleEnough(s.Rect, sc) {
			// Pull the window fully inside the screen if it overhangs.
			if s.Width > sc.Width {
				s.Width = sc.Width
			}
			if s.Height > sc.Height {
				s.Height = sc.Height
			}
			s.X = clamp(s.X, sc.X, sc.X+sc.Width-s.Width)
			s.Y = clamp(s.Y, sc.Y, sc.Y+sc.Height-s.Height)
			return s
		}
	}

	// Not visible anywhere: keep the size (bounded) but let the OS centre it.
	big := screens[0]
	if s.Width > big.Width {
		s.Width = big.Width
	}
	if s.Height > big.Height {
		s.Height = big.Height
	}
	s.Placed = false
	s.X, s.Y = 0, 0
	return s
}

// visibleEnough reports whether at least a 100x50 area of r lies on screen sc.
func visibleEnough(r, sc Rect) bool {
	w := min(r.X+r.Width, sc.X+sc.Width) - max(r.X, sc.X)
	h := min(r.Y+r.Height, sc.Y+sc.Height) - max(r.Y, sc.Y)
	return w >= 100 && h >= 50
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return max(lo, min(v, hi))
}
