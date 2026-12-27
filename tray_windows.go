//go:build windows

package main

import (
	"errors"
	"sync"
	"syscall"
	"unsafe"
)

// The icon next to the clock (see tray.go), with plain Win32: a hidden
// window receives the icon's clicks, and its menu is a standard popup menu.

var (
	gdi32   = syscall.NewLazyDLL("gdi32.dll")
	uxtheme = syscall.NewLazyDLL("uxtheme.dll")
	ntdll   = syscall.NewLazyDLL("ntdll.dll")

	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procInsertMenuItemW          = user32.NewProc("InsertMenuItemW")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procLoadImageW               = user32.NewProc("LoadImageW")
	procGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsIconic                 = user32.NewProc("IsIconic")
	procShowWindow               = user32.NewProc("ShowWindow")
	procShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
	procGetProcAddress           = kernel32.NewProc("GetProcAddress")
	procCreateDIBSection         = gdi32.NewProc("CreateDIBSection")
	procDeleteObject             = gdi32.NewProc("DeleteObject")
	procRtlGetVersion            = ntdll.NewProc("RtlGetVersion")
)

const (
	wmNull        = 0x0000
	wmDestroy     = 0x0002
	wmContextMenu = 0x007B
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmApp         = 0x8000
	wmTray        = wmApp + 1 // a click on the icon
	wmTrayRefresh = wmApp + 2 // the accounts changed: update the tooltip
	wmTrayHint    = wmApp + 3 // show the "still near the clock" notice
	wmTrayQuit    = wmApp + 4

	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nifMessage    = 0x01
	nifIcon       = 0x02
	nifTip        = 0x04
	nifInfo       = 0x10
	niifUser      = 0x04
	niifLargeIcon = 0x20

	imageIcon  = 1
	lrShared   = 0x8000
	smCxIcon   = 11
	smCyIcon   = 12
	smCxSmIcon = 49
	smCySmIcon = 50
	idiApp     = 32512

	miimState   = 0x001
	miimID      = 0x002
	miimString  = 0x040
	miimBitmap  = 0x080
	miimFType   = 0x100
	mftSep      = 0x800
	mfsDisabled = 0x003
	mfsChecked  = 0x008
	mfsDefault  = 0x1000

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmNoNotify    = 0x0080
	tpmReturnCmd   = 0x0100

	swRestore = 9
	asfwAny   = 0xFFFFFFFF
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }

type winMsg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       point
	lPrivate uint32
}

// notifyIconData is NOTIFYICONDATAW (976 bytes on 64-bit Windows).
type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         comGUID
	hBalloonIcon     uintptr
}

type menuItemInfo struct {
	cbSize        uint32
	fMask         uint32
	fType         uint32
	fState        uint32
	wID           uint32
	hSubMenu      uintptr
	hbmpChecked   uintptr
	hbmpUnchecked uintptr
	dwItemData    uintptr
	dwTypeData    *uint16
	cch           uint32
	hbmpItem      uintptr
}

type bitmapInfo struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
	colors          [1]uint32
}

type tray struct {
	hwnd           uintptr
	icon, bigIcon  uintptr
	size           int // menu pictures, px
	taskbarCreated uintptr
	sw             *Switcher
	cards          trayCards
	actions        trayActions

	refreshMu sync.Mutex
	mu        sync.Mutex
	accounts  []trayAccount
}

// One icon per process: the window procedure talks to it.
var (
	theTray     *tray
	trayWndProc = syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
		return theTray.wndProc(hwnd, msg, wParam, lParam)
	})
)

// newTray adds Swapr's icon next to the clock. Call it on the (locked) OS
// thread that will then call run.
func newTray(sw *Switcher, actions trayActions) (*tray, error) {
	if theTray != nil {
		return nil, errors.New("tray already created")
	}
	allowDarkMenus()
	t := &tray{sw: sw, actions: actions}
	theTray = t
	inst, _, _ := procGetModuleHandleW.Call(0)
	class := u16("SwaprTray")
	wc := wndClassEx{lpfnWndProc: trayWndProc, hInstance: inst, lpszClassName: class}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		theTray = nil
		return nil, err
	}
	// A hidden top-level window (never shown): it gets the icon's clicks and
	// the "taskbar restarted" broadcast.
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(u16("Swapr"))),
		0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		theTray = nil
		return nil, err
	}
	t.hwnd = hwnd
	allowDarkWindow(hwnd)
	t.taskbarCreated, _, _ = procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
	t.icon = loadAppIcon(inst, smCxSmIcon, smCySmIcon)
	t.bigIcon = loadAppIcon(inst, smCxIcon, smCyIcon)
	if n, _, _ := procGetSystemMetrics.Call(smCxSmIcon); n > 0 && n <= 64 {
		t.size = int(n)
	} else {
		t.size = 16
	}
	t.mu.Lock()
	t.accounts = sw.trayAccounts(&t.cards, t.size)
	t.mu.Unlock()
	// At Windows sign-in the taskbar may not exist yet: the icon is then
	// added when it signals "TaskbarCreated".
	t.add()
	return t, nil
}

// run handles the icon's messages until quit is called.
func (t *tray) run() {
	var m winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *tray) quit()     { procPostMessageW.Call(t.hwnd, wmTrayQuit, 0, 0) }
func (t *tray) showHint() { procPostMessageW.Call(t.hwnd, wmTrayHint, 0, 0) }

// refresh rebuilds the menu's account list (any goroutine).
func (t *tray) refresh() error {
	t.refreshMu.Lock()
	defer t.refreshMu.Unlock()
	accounts := t.sw.trayAccounts(&t.cards, t.size)
	t.mu.Lock()
	t.accounts = accounts
	t.mu.Unlock()
	procPostMessageW.Call(t.hwnd, wmTrayRefresh, 0, 0)
	return nil
}

func (t *tray) snapshot() []trayAccount {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.accounts
}

func setText(dst []uint16, s string) {
	w, _ := syscall.UTF16FromString(truncateUTF16(s, len(dst)-1))
	copy(dst[:len(dst)-1], w)
}

func (t *tray) notify(msg uintptr, flags uint32, fill func(*notifyIconData)) bool {
	nid := notifyIconData{hWnd: t.hwnd, uID: 1, uFlags: flags}
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	if fill != nil {
		fill(&nid)
	}
	r, _, _ := procShellNotifyIconW.Call(msg, uintptr(unsafe.Pointer(&nid)))
	return r != 0
}

func (t *tray) add() bool {
	return t.notify(nimAdd, nifMessage|nifIcon|nifTip, func(n *notifyIconData) {
		n.uCallbackMessage = wmTray
		n.hIcon = t.icon
		setText(n.szTip[:], trayTip(t.snapshot()))
	})
}

func (t *tray) wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch {
	case msg == wmTray:
		switch lParam & 0xFFFF { // the mouse message
		case wmLButtonUp:
			procSetForegroundWindow.Call(hwnd) // lets Swapr bring its window to the front
			go t.actions.Open()
		case wmRButtonUp, wmContextMenu:
			t.showMenu()
		}
		return 0
	case msg == wmTrayRefresh:
		t.notify(nimModify, nifTip, func(n *notifyIconData) { setText(n.szTip[:], trayTip(t.snapshot())) })
		return 0
	case msg == wmTrayHint:
		t.notify(nimModify, nifInfo, func(n *notifyIconData) {
			setText(n.szInfoTitle[:], L("Swapr est toujours là", "Swapr is still running"))
			setText(n.szInfo[:], L("Il reste près de l’horloge. Clic droit sur son icône pour changer de compte ou quitter.",
				"It stays next to the clock. Right-click its icon to switch accounts or quit."))
			n.dwInfoFlags = niifUser
			if t.bigIcon != 0 {
				n.dwInfoFlags |= niifLargeIcon
				n.hBalloonIcon = t.bigIcon
			}
		})
		return 0
	case msg == wmTrayQuit:
		procDestroyWindow.Call(hwnd)
		return 0
	case msg == wmDestroy:
		t.notify(nimDelete, 0, nil)
		procPostQuitMessage.Call(0)
		return 0
	case t.taskbarCreated != 0 && msg == t.taskbarCreated:
		// Explorer restarted (or the display scale changed): put the icon back.
		if !t.add() {
			t.notify(nimModify, nifIcon|nifTip, func(n *notifyIconData) {
				n.hIcon = t.icon
				setText(n.szTip[:], trayTip(t.snapshot()))
			})
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// showMenu: the accounts (the current one marked), Open Swapr, Settings,
// Quit. On Windows 11 22H2 and later, Swapr's own glass menu (traymenu*.go);
// before that, or if it can't show, the standard Windows menu.
func (t *tray) showMenu() {
	accounts := t.snapshot()
	procSetForegroundWindow.Call(t.hwnd) // or the menu would not close when clicking elsewhere
	cmd, ok := t.glassMenu(accounts)
	if !ok {
		cmd = t.standardMenu(accounts)
	}
	switch {
	case cmd == cmdOpen:
		go t.actions.Open()
	case cmd == cmdSettings:
		go t.actions.Settings()
	case cmd == cmdQuit:
		t.quit()
	case cmd >= cmdAccount && int(cmd-cmdAccount) < len(accounts):
		go t.actions.Switch(accounts[cmd-cmdAccount].ID)
	}
}

// standardMenu shows the Windows menu and returns the chosen command.
func (t *tray) standardMenu(accounts []trayAccount) uint32 {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return 0
	}
	defer procDestroyMenu.Call(menu)
	var bitmaps []uintptr
	defer func() {
		for _, b := range bitmaps {
			procDeleteObject.Call(b)
		}
	}()
	pos := uintptr(0)
	insert := func(mii *menuItemInfo) {
		mii.cbSize = uint32(unsafe.Sizeof(*mii))
		procInsertMenuItemW.Call(menu, pos, 1, uintptr(unsafe.Pointer(mii)))
		pos++
	}
	item := func(id uint32, text string, state uint32, bmp uintptr) {
		mii := &menuItemInfo{fMask: miimID | miimString | miimState | miimFType, wID: id, fState: state, dwTypeData: u16(text)}
		if bmp != 0 {
			mii.fMask |= miimBitmap
			mii.hbmpItem = bmp
		}
		insert(mii)
	}

	if len(accounts) == 0 {
		item(0, L("Aucun compte enregistré", "No saved accounts"), mfsDisabled, 0)
	}
	for i, a := range accounts {
		var bmp uintptr
		if b := makeBitmap(a.Pixels, t.size); b != 0 {
			bitmaps = append(bitmaps, b)
			bmp = b
		}
		var state uint32
		if a.Current {
			// In bold (and ticked, which Windows only draws for entries
			// without a picture).
			state = mfsChecked | mfsDefault
		}
		item(cmdAccount+uint32(i), menuLabel(a.Name), state, bmp)
	}
	insert(&menuItemInfo{fMask: miimFType, fType: mftSep})
	item(cmdOpen, L("Ouvrir Swapr", "Open Swapr"), 0, 0)
	item(cmdSettings, L("Paramètres", "Settings"), 0, 0)
	insert(&menuItemInfo{fMask: miimFType, fType: mftSep})
	item(cmdQuit, L("Quitter", "Quit"), 0, 0)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmBottomAlign|tpmReturnCmd|tpmNoNotify,
		uintptr(pt.x), uintptr(pt.y), 0, t.hwnd, 0)
	procPostMessageW.Call(t.hwnd, wmNull, 0, 0)
	return uint32(cmd)
}

// makeBitmap turns premultiplied BGRA pixels into a 32-bit bitmap for a menu.
func makeBitmap(px []byte, n int) uintptr {
	if n <= 0 || len(px) != n*n*4 {
		return 0
	}
	bi := bitmapInfo{biSize: 40, biWidth: int32(n), biHeight: -int32(n), biPlanes: 1, biBitCount: 32}
	var bits unsafe.Pointer
	h, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if h == 0 || bits == nil {
		return 0
	}
	copy(unsafe.Slice((*byte)(bits), len(px)), px)
	return h
}

// loadAppIcon loads Swapr's icon (resource 1, see tools/mkwinres) at the
// size of a system metric; Windows' generic app icon if it is missing.
func loadAppIcon(inst, cxMetric, cyMetric uintptr) uintptr {
	cx, _, _ := procGetSystemMetrics.Call(cxMetric)
	cy, _, _ := procGetSystemMetrics.Call(cyMetric)
	if h, _, _ := procLoadImageW.Call(inst, 1, imageIcon, cx, cy, 0); h != 0 {
		return h
	}
	h, _, _ := procLoadImageW.Call(0, idiApp, imageIcon, cx, cy, lrShared)
	return h
}

// ---------- Finding Swapr's window ----------

var (
	findMu     sync.Mutex
	findResult uintptr
	enumWindow = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		var buf [64]uint16
		n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		switch syscall.UTF16ToString(buf[:n]) {
		case appWindowClass: // Swapr's own window
		case "Chrome_WidgetWin_1": // Edge and Chrome windows
		default:
			return 1
		}
		n, _, _ = procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if syscall.UTF16ToString(buf[:n]) == "Swapr" { // the app window shows the page title only
			findResult = hwnd
			return 0
		}
		return 1
	})
)

// findAppWindow returns Swapr's open window, or 0.
func findAppWindow() uintptr {
	findMu.Lock()
	defer findMu.Unlock()
	findResult = 0
	procEnumWindows.Call(enumWindow, 0)
	return findResult
}

// focusWindow restores a minimised window and brings it to the front.
func focusWindow(hwnd uintptr) {
	if r, _, _ := procIsIconic.Call(hwnd); r != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	procSetForegroundWindow.Call(hwnd)
}

// allowForeground lets the running Swapr bring its window to the front
// (called by a second Swapr.exe just before asking it to).
func allowForeground() { procAllowSetForegroundWindow.Call(asfwAny) }

// ---------- Dark menus ----------

// The menu follows the Windows light/dark setting. Windows only offers this
// through uxtheme functions without a name (by number), stable since
// Windows 10 1903; older versions keep the light menu.
func windowsBuild() uint32 {
	var v struct {
		size                      uint32
		major, minor, build, plat uint32
		csd                       [128]uint16
	}
	v.size = uint32(unsafe.Sizeof(v))
	if procRtlGetVersion.Find() != nil {
		return 0
	}
	procRtlGetVersion.Call(uintptr(unsafe.Pointer(&v)))
	return v.build
}

func uxthemeOrdinal(n uintptr) uintptr {
	if windowsBuild() < 18362 || uxtheme.Load() != nil {
		return 0
	}
	p, _, _ := procGetProcAddress.Call(uxtheme.Handle(), n)
	return p
}

func allowDarkMenus() {
	if setPreferredAppMode := uxthemeOrdinal(135); setPreferredAppMode != 0 {
		syscall.SyscallN(setPreferredAppMode, 1) // AllowDark: follow the Windows setting
		if flush := uxthemeOrdinal(136); flush != 0 {
			syscall.SyscallN(flush) // FlushMenuThemes
		}
	}
}

func allowDarkWindow(hwnd uintptr) {
	if allowDarkModeForWindow := uxthemeOrdinal(133); allowDarkModeForWindow != 0 {
		syscall.SyscallN(allowDarkModeForWindow, hwnd, 1)
	}
}
