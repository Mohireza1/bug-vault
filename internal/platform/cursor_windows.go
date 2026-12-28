//go:build windows

package platform

import (
	"syscall"
	"unsafe"
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	procGetCursorInfo = user32.NewProc("GetCursorInfo")
	procShowCursor    = user32.NewProc("ShowCursor")
	procLoadCursorW   = user32.NewProc("LoadCursorW")
	procSetCursor     = user32.NewProc("SetCursor")
)

const (
	cursorShowing = 0x00000001
	idcArrow      = 32512
)

type winPoint struct {
	X int32
	Y int32
}

type winCursorInfo struct {
	CbSize      uint32
	Flags       uint32
	HCursor     uintptr
	PtScreenPos winPoint
}

// EnsureCursorVisible checks whether Windows has hidden the mouse pointer
// (a known WebView2 + "Hide pointer while typing" bug where the cursor stays
// invisible after typing even though hover and clicks still work). If the
// cursor is hidden or has no handle, it restores the standard arrow cursor and
// returns true. Must be invoked on the Windows UI thread.
func EnsureCursorVisible() bool {
	var ci winCursorInfo
	ci.CbSize = uint32(unsafe.Sizeof(ci))
	ret, _, _ := procGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci)))
	if ret == 0 {
		return false
	}
	if (ci.Flags&cursorShowing) != 0 && ci.HCursor != 0 {
		return false
	}
	for i := 0; i < 8; i++ {
		count, _, _ := procShowCursor.Call(1)
		if int32(count) >= 0 {
			break
		}
	}
	if hArrow, _, _ := procLoadCursorW.Call(0, idcArrow); hArrow != 0 {
		_, _, _ = procSetCursor.Call(hArrow)
	}
	return true
}
