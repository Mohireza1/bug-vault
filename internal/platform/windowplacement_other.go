//go:build !windows

package platform

// CaptureWindowPlacement is Windows-only; other platforms use Wails window APIs.
func CaptureWindowPlacement(uintptr) (WindowState, bool) {
	return WindowState{}, false
}

// ApplyWindowPlacement is Windows-only; other platforms use Wails window APIs.
func ApplyWindowPlacement(uintptr, WindowState) bool {
	return false
}

// MonitorWorkAreas returns nil on non-Windows platforms so callers fall back to
// Wails's Screen.GetAll().
func MonitorWorkAreas() []Rect {
	return nil
}
