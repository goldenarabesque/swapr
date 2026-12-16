//go:build windows

package main

import (
	"fmt"
	"math"
	"syscall"
	"time"
	"unsafe"
)

// Where Swapr's window opens: in the middle of the screen the mouse is on
// (the one where the tray icon or the shortcut was just clicked), above the
// taskbar.
//
// Edge is given that spot up front (--window-position, in DIP, exact on the
// main screen), so the window appears there straight away. Once it shows,
// centerWindow lines it up on its visible edges, which also covers the other
// screens and display scaling.

var (
	dwmapi = syscall.NewLazyDLL("dwmapi.dll")
	shcore = syscall.NewLazyDLL("shcore.dll")

	procMonitorFromPoint      = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW       = user32.NewProc("GetMonitorInfoW")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procSetWindowPos          = user32.NewProc("SetWindowPos")
	procIsZoomed              = user32.NewProc("IsZoomed")
	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	procGetDpiForMonitor      = shcore.NewProc("GetDpiForMonitor")
)

const (
	monitorDefaultToPrimary  = 1
	monitorInfoPrimary       = 1
	mdtEffectiveDPI          = 0
	dwmwaExtendedFrameBounds = 9
	swpNoSize                = 0x1
	swpNoZOrder              = 0x4
	swpNoActivate            = 0x10

	// The window's size in DIP (CSS pixels), as the UI is designed for.
	windowWidth, windowHeight = 520, 800
	// Off-center by this many pixels or less: left alone (no visible jump).
	centerTolerance = 10
)

type rect struct{ left, top, right, bottom int32 }

type monitorInfo struct {
	size  uint32
	area  rect
	work  rect // the screen minus the taskbar
	flags uint32
}

// placement: the screen the window opens on.
type placement struct {
	work    rect    // work area, in physical pixels
	scale   float64 // display scaling, 1 = 100 %
	primary bool    // the main screen (DIP and pixels share the same origin)
	ok      bool
}

// screenUnderMouse finds the screen the mouse is on (the main one if unsure).
func screenUnderMouse() placement {
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	mon, _, _ := procMonitorFromPoint.Call(uintptr(uint32(pt.x))|uintptr(uint32(pt.y))<<32, monitorDefaultToPrimary)
	if mon == 0 {
		return placement{scale: 1}
	}
	mi := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 || mi.work.right <= mi.work.left || mi.work.bottom <= mi.work.top {
		return placement{scale: 1}
	}
	p := placement{work: mi.work, scale: 1, primary: mi.flags&monitorInfoPrimary != 0, ok: true}
	if procGetDpiForMonitor.Find() == nil {
		var dx, dy uint32
		if hr, _, _ := procGetDpiForMonitor.Call(mon, mdtEffectiveDPI, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); hr == 0 && dx >= 96 {
			p.scale = float64(dx) / 96
		}
	}
	return p
}

// windowArgs are Edge's size and position flags for that screen. The window
// is made shorter if the screen can't fit it (high scaling on a small screen).
func (p placement) windowArgs() []string {
	w, h := windowWidth, windowHeight
	if !p.ok {
		return []string{fmt.Sprintf("--window-size=%d,%d", w, h)}
	}
	workW := float64(p.work.right - p.work.left)
	workH := float64(p.work.bottom - p.work.top)
	if fit := int(workH/p.scale) - 16; h > fit {
		h = max(fit, 520)
	}
	args := []string{fmt.Sprintf("--window-size=%d,%d", w, h)}
	if p.primary {
		x := float64(p.work.left) + (workW-float64(w)*p.scale)/2
		y := float64(p.work.top) + math.Max(0, (workH-float64(h)*p.scale)/2)
		args = append(args, fmt.Sprintf("--window-position=%d,%d", int(math.Round(x/p.scale)), int(math.Round(y/p.scale))))
	}
	return args
}

// centerWhenShown waits for the new window (8 s at most), then centers it
// on the screen it was opened from.
func (p placement) centerWhenShown() {
	if !p.ok {
		return
	}
	go func() {
		defer func() { _ = recover() }()
		for end := time.Now().Add(8 * time.Second); time.Now().Before(end); {
			time.Sleep(60 * time.Millisecond)
			if h := findAppWindow(); h != 0 {
				// Moving to a screen with another scaling makes Edge resize
				// the window: check again after each move.
				for i := 0; i < 3 && !centerWindow(h, p.work); i++ {
					time.Sleep(150 * time.Millisecond)
				}
				return
			}
		}
	}()
}

// centerWindow moves the window to the middle of the work area, going by its
// visible edges (not Windows' invisible resize borders). It reports whether
// the window was already there.
func centerWindow(hwnd uintptr, work rect) bool {
	if r, _, _ := procIsIconic.Call(hwnd); r != 0 {
		return true
	}
	if r, _, _ := procIsZoomed.Call(hwnd); r != 0 {
		return true
	}
	var win rect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&win))); r == 0 {
		return true
	}
	vis := win
	if procDwmGetWindowAttribute.Find() == nil {
		var r rect
		if hr, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); hr == 0 && r.right > r.left {
			vis = r
		}
	}
	vw, vh := vis.right-vis.left, vis.bottom-vis.top
	x := work.left + (work.right-work.left-vw)/2
	y := work.top + max(0, (work.bottom-work.top-vh)/2)
	dx, dy := x-vis.left, y-vis.top
	if abs32(dx) <= centerTolerance && abs32(dy) <= centerTolerance {
		return true
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(int(win.left+dx)), uintptr(int(win.top+dy)), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
	return false
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
