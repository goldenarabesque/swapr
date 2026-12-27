//go:build windows

package main

import (
	"time"
	"unsafe"
)

// Swapr's window is an Edge window, and Edge leaves its title bar black in
// this mode. Windows 11 lets a program choose the colour of a window's title
// bar: Swapr gives it the colour of the top of its page, so the bar melts into
// the window. Older Windows ignore it and keep their usual title bar.

var procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

const (
	dwmwaBorderColor  = 34
	dwmwaCaptionColor = 35
	dwmwaTextColor    = 36
)

// colorTitleBar paints the title bar (and border) of a window; the title text
// is white on a dark colour, near black on a light one.
func colorTitleBar(hwnd uintptr, c titleColor) bool {
	set := func(attr uintptr, v uint32) bool {
		r, _, _ := procDwmSetWindowAttribute.Call(hwnd, attr, uintptr(unsafe.Pointer(&v)), 4)
		return r == 0 // S_OK
	}
	ref := uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 // COLORREF is 0x00BBGGRR
	ok := set(dwmwaCaptionColor, ref)
	set(dwmwaBorderColor, ref)
	text := uint32(0xFFFFFF)
	if c.light() {
		text = 0x121212
	}
	set(dwmwaTextColor, text)
	return ok
}

// paintTitleBar colours Swapr's window, waiting a moment for it if it is
// still opening.
func paintTitleBar(c titleColor) {
	for i := 0; i < 20; i++ {
		if h := findAppWindow(); h != 0 {
			colorTitleBar(h, c)
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}
