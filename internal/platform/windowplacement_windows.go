//go:build windows

package platform

import (
	"syscall"
	"unsafe"
)

var (
	procGetWindowPlacement  = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement  = user32.NewProc("SetWindowPlacement")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
)

const (
	swShowNormal           = 1
	swShowMinimized        = 2
	swShowMaximized        = 3
	wpfRestoreToMaximized  = 0x0002
	monitorInfoFlagPrimary = 0x00000001
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type winWindowPlacement struct {
	Length           uint32
	Flags            uint32
	ShowCmd          uint32
	PtMinPosition    winPoint
	PtMaxPosition    winPoint
	RcNormalPosition winRect
}

type winMonitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

// CaptureWindowPlacement reads the OS-tracked restored rectangle and maximized
// state for hwnd via Win32 GetWindowPlacement. Unlike GetWindowRect,
// RcNormalPosition stays accurate even while the window is maximized, minimized,
// or Aero-snapped.
func CaptureWindowPlacement(hwnd uintptr) (WindowState, bool) {
	if hwnd == 0 {
		return WindowState{}, false
	}
	var wp winWindowPlacement
	wp.Length = uint32(unsafe.Sizeof(wp))
	ret, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
	if ret == 0 {
		return WindowState{}, false
	}
	w := int(wp.RcNormalPosition.Right - wp.RcNormalPosition.Left)
	h := int(wp.RcNormalPosition.Bottom - wp.RcNormalPosition.Top)
	if w < 200 || h < 100 {
		return WindowState{}, false
	}
	maximised := wp.ShowCmd == swShowMaximized ||
		(wp.ShowCmd == swShowMinimized && (wp.Flags&wpfRestoreToMaximized) != 0)
	return WindowState{
		Rect: Rect{
			X:      int(wp.RcNormalPosition.Left),
			Y:      int(wp.RcNormalPosition.Top),
			Width:  w,
			Height: h,
		},
		Maximised:       maximised,
		Placed:          true,
		NativePlacement: true,
	}, true
}

// ApplyWindowPlacement atomically restores both the normal (un-maximized)
// rectangle and the maximized/normal show state via Win32 SetWindowPlacement.
// Windows itself clamps RcNormalPosition onto a connected monitor if a display
// was unplugged.
func ApplyWindowPlacement(hwnd uintptr, s WindowState) bool {
	if hwnd == 0 || !s.NativePlacement || !s.Placed {
		return false
	}
	if s.Width < 200 || s.Height < 100 {
		return false
	}
	var wp winWindowPlacement
	wp.Length = uint32(unsafe.Sizeof(wp))
	wp.ShowCmd = swShowNormal
	if s.Maximised {
		wp.ShowCmd = swShowMaximized
	}
	wp.RcNormalPosition = winRect{
		Left:   int32(s.X),
		Top:    int32(s.Y),
		Right:  int32(s.X + s.Width),
		Bottom: int32(s.Y + s.Height),
	}
	ret, _, _ := procSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
	return ret != 0
}

// MonitorWorkAreas returns the work areas (excluding taskbars) of all connected
// displays in physical screen coordinates, with the primary display first.
func MonitorWorkAreas() []Rect {
	var primary []Rect
	var others []Rect
	cb := syscall.NewCallback(func(hMonitor, _, _, _ uintptr) uintptr {
		var mi winMonitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		ret, _, _ := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&mi)))
		if ret != 0 {
			r := Rect{
				X:      int(mi.RcWork.Left),
				Y:      int(mi.RcWork.Top),
				Width:  int(mi.RcWork.Right - mi.RcWork.Left),
				Height: int(mi.RcWork.Bottom - mi.RcWork.Top),
			}
			if (mi.DwFlags & monitorInfoFlagPrimary) != 0 {
				primary = append(primary, r)
			} else {
				others = append(others, r)
			}
		}
		return 1
	})
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, cb, 0)
	return append(primary, others...)
}
