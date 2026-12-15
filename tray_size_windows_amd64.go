package main

import "unsafe"

// Win32 structures must match their C sizes on 64-bit Windows exactly:
// these lines stop the build if one doesn't.
var (
	_ [976 - unsafe.Sizeof(notifyIconData{})]byte // NOTIFYICONDATAW
	_ [unsafe.Sizeof(notifyIconData{}) - 976]byte
	_ [80 - unsafe.Sizeof(wndClassEx{})]byte // WNDCLASSEXW
	_ [unsafe.Sizeof(wndClassEx{}) - 80]byte
	_ [48 - unsafe.Sizeof(winMsg{})]byte // MSG
	_ [unsafe.Sizeof(winMsg{}) - 48]byte
	_ [80 - unsafe.Sizeof(menuItemInfo{})]byte // MENUITEMINFOW
	_ [unsafe.Sizeof(menuItemInfo{}) - 80]byte
	_ [44 - unsafe.Sizeof(bitmapInfo{})]byte // BITMAPINFO (one color entry)
	_ [unsafe.Sizeof(bitmapInfo{}) - 44]byte
)
