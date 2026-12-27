//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

// The glass menu on screen (see traymenu.go for what it shows). A small popup
// window with the system's "transient" backdrop (the frosted desktop, as
// Windows 11 menus have), dark, with rounded corners. Swapr paints it into a
// 32-bit buffer (traymenu.go). The words are drawn by Windows 4× bigger, then
// shrunk (menuTextLayer): smooth like the window's text, and laid over the
// glass with their transparency. It runs its own message loop, like
// TrackPopupMenu, and returns the chosen command.
//
// The backdrop needs Windows 11 22H2 (build 22621); before that, or if
// anything fails, the standard menu is used. SWAPR_NATIVE_MENU=1 forces it.

var (
	procBeginPaint                   = user32.NewProc("BeginPaint")
	procEndPaint                     = user32.NewProc("EndPaint")
	procInvalidateRect               = user32.NewProc("InvalidateRect")
	procTrackMouseEvent              = user32.NewProc("TrackMouseEvent")
	procSetFocus                     = user32.NewProc("SetFocus")
	procGetDC                        = user32.NewProc("GetDC")
	procReleaseDC                    = user32.NewProc("ReleaseDC")
	procCreateFontW                  = gdi32.NewProc("CreateFontW")
	procSelectObject                 = gdi32.NewProc("SelectObject")
	procGetTextExtentPoint32W        = gdi32.NewProc("GetTextExtentPoint32W")
	procDrawTextW                    = user32.NewProc("DrawTextW")
	procCreateCompatibleDC           = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC                     = gdi32.NewProc("DeleteDC")
	procSetBkMode                    = gdi32.NewProc("SetBkMode")
	procSetTextColor                 = gdi32.NewProc("SetTextColor")
	procGdiFlush                     = gdi32.NewProc("GdiFlush")
	procBufferedPaintInit            = uxtheme.NewProc("BufferedPaintInit")
	procBufferedPaintUnInit          = uxtheme.NewProc("BufferedPaintUnInit")
	procBeginBufferedPaint           = uxtheme.NewProc("BeginBufferedPaint")
	procEndBufferedPaint             = uxtheme.NewProc("EndBufferedPaint")
	procGetBufferedPaintBits         = uxtheme.NewProc("GetBufferedPaintBits")
	procDwmExtendFrameIntoClientArea = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	procAddFontMemResourceEx         = gdi32.NewProc("AddFontMemResourceEx")
)

const (
	glassMenuClass = "SwaprMenu"

	wmKillFocus   = 0x0008
	wmPaint       = 0x000F
	wmNcHitTest   = 0x0084
	wmKeyDown     = 0x0100
	wmMouseMove   = 0x0200
	wmMouseLeave  = 0x02A3
	htClient      = 1
	waInactive    = 0
	tmeLeave      = 0x2
	vkReturn      = 0x0D
	vkEscape      = 0x1B
	vkSpace       = 0x20
	vkEnd         = 0x23
	vkHome        = 0x24
	vkUp          = 0x26
	vkDown        = 0x28
	wsPopup       = 0x80000000
	wsThickFrame  = 0x00040000
	wsExToolWin   = 0x00000080
	wsExTopmost   = 0x00000008
	hwndTopmost   = ^uintptr(0) // (HWND)-1
	swpShowWindow = 0x0040
	swpFrameChgd  = 0x0020
	monitorNear   = 2

	dwmwaWindowCornerPreference = 33
	dwmwaSystemBackdropType     = 38
	dwmwcpRound                 = 2
	dwmsbtTransientWindow       = 3

	bpbfTopDownDIB = 2
	bppfErase      = 0x1
	bkTransparent  = 1
	dtRight        = 0x2
	dtVCenter      = 0x4
	dtSingleLine   = 0x20
	dtNoPrefix     = 0x800
	dtEndEllipsis  = 0x8000
	fwNormal       = 400
	fwSemibold     = 600
	antialiased    = 4
)

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type bpPaintParams struct {
	cbSize     uint32
	dwFlags    uint32
	prcExclude uintptr
	pBlendFunc uintptr
}

type trackMouseEvent struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   uintptr
	dwHoverTime uint32
}

type sizeT struct{ cx, cy int32 }

type glassMenu struct {
	hwnd     uintptr
	layout   *menuLayout
	tint     []byte
	words    []byte // the words, premultiplied, at the menu's size
	hover    int
	tracking bool
	done     bool
	result   uint32
	fonts    [4]uintptr // normal, semibold, small, title (4× bigger: see menuTextLayer)
}

// menuLog: what happened when the glass menu was asked for, in
// %LocalAppData%\Swapr\menu.log (replaced at each start), to find out on a PC
// why it fell back to the standard menu.
var menuLog func(string, ...any)

func logMenu(format string, args ...any) {
	if menuLog == nil {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			menuLog = windowLog(filepath.Join(local, "Swapr", "menu.log"))
		} else {
			menuLog = func(string, ...any) {}
		}
	}
	menuLog(format, args...)
}

var (
	theGlassMenu   *glassMenu
	glassMenuReady bool
	glassMenuProc  = syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
		if m := theGlassMenu; m != nil && (m.hwnd == 0 || m.hwnd == hwnd) {
			if m.hwnd == 0 {
				m.hwnd = hwnd
			}
			return m.wndProc(hwnd, msg, wParam, lParam)
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return r
	})
)

func glassMenuSupported() error {
	if os.Getenv("SWAPR_NATIVE_MENU") == "1" {
		return fmt.Errorf("SWAPR_NATIVE_MENU=1")
	}
	if b := windowsBuild(); b < 22621 {
		return fmt.Errorf("Windows build %d (the backdrop needs 22621)", b)
	}
	for _, p := range []*syscall.LazyProc{procDrawTextW, procBeginBufferedPaint, procGetBufferedPaintBits, procDwmSetWindowAttribute, procDwmExtendFrameIntoClientArea} {
		if err := p.Find(); err != nil {
			return err
		}
	}
	return nil
}

func makeFont(height int, weight int, face string) uintptr {
	f, _, _ := procCreateFontW.Call(uintptr(int32(-height)), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1 /* DEFAULT_CHARSET */, 0, 0, antialiased, 0, uintptr(unsafe.Pointer(u16(face))))
	return f
}

// The window's fonts (Inter, Inter Display), bundled with Swapr, lent to
// Windows for this process only (nothing is installed). Segoe UI if not.
var (
	menuFontsOnce sync.Once
	menuFontData  [][]byte // kept for as long as Swapr runs
	menuInter     bool
)

func loadMenuFonts() bool {
	menuFontsOnce.Do(func() {
		if procAddFontMemResourceEx.Find() != nil {
			return
		}
		for _, name := range []string{"inter-400", "inter-600", "inter-display-600"} {
			woff, err := uiFiles.ReadFile("ui/fonts/" + name + ".woff")
			if err != nil {
				logMenu("font %s: %v", name, err)
				return
			}
			ttf, err := woffToSfnt(woff)
			if err != nil {
				logMenu("font %s: %v", name, err)
				return
			}
			var count uint32
			if h, _, err := procAddFontMemResourceEx.Call(uintptr(unsafe.Pointer(&ttf[0])), uintptr(len(ttf)), 0, uintptr(unsafe.Pointer(&count))); h == 0 || count == 0 {
				logMenu("font %s: AddFontMemResourceEx: %v", name, err)
				return
			}
			menuFontData = append(menuFontData, ttf)
		}
		menuInter = true
	})
	return menuInter
}

// glassMenu shows the menu at the mouse and returns the chosen command (0:
// none). ok is false when it can't be shown: then the standard menu is used.
func (t *tray) glassMenu(accounts []trayAccount) (cmd uint32, ok bool) {
	defer func() { // a bug here must not take Swapr down: the standard menu then shows
		if p := recover(); p != nil {
			logMenu("panic: %v", p)
			cmd, ok = 0, false
		}
	}()
	fail := func(step string, detail any) (uint32, bool) {
		logMenu("standard menu instead: %s: %v", step, detail)
		return 0, false
	}
	if theGlassMenu != nil {
		return fail("already open", "")
	}
	if err := glassMenuSupported(); err != nil {
		return fail("not supported", err)
	}
	logMenu("glass menu, Windows build %d, %d accounts, Inter %v", windowsBuild(), len(accounts), loadMenuFonts())
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	mon, _, _ := procMonitorFromPoint.Call(uintptr(uint32(pt.x))|uintptr(uint32(pt.y))<<32, monitorNear)
	mi := monitorInfo{}
	mi.size = uint32(unsafe.Sizeof(mi))
	if mon == 0 {
		return fail("MonitorFromPoint", fmt.Sprint(pt))
	}
	if r, _, err := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return fail("GetMonitorInfo", err)
	}
	dpi := uint32(96)
	if procGetDpiForMonitor.Find() == nil {
		var dx, dy uint32
		if hr, _, _ := procGetDpiForMonitor.Call(mon, mdtEffectiveDPI, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); hr == 0 && dx >= 96 {
			dpi = dx
		}
	}
	scale := float64(dpi) / 96

	m := &glassMenu{hover: -1}
	big := func(px float64) int { return dip(px*menuTextScale, scale) }
	if loadMenuFonts() { // Inter looks bigger than Segoe UI at the same size: a point less
		m.fonts = [4]uintptr{makeFont(big(13), fwNormal, "Inter"), makeFont(big(13), fwSemibold, "Inter SemiBold"),
			makeFont(big(11), fwNormal, "Inter"), makeFont(big(14), fwSemibold, "Inter Display SemiBold")}
	} else {
		face := "Segoe UI Variable Text"
		m.fonts = [4]uintptr{makeFont(big(14), fwNormal, face), makeFont(big(14), fwSemibold, face),
			makeFont(big(12), fwNormal, face), makeFont(big(15), fwSemibold, face)}
	}
	defer func() {
		for _, f := range m.fonts {
			if f != 0 {
				procDeleteObject.Call(f)
			}
		}
	}()
	for _, f := range m.fonts {
		if f == 0 {
			return fail("CreateFont", "")
		}
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return fail("GetDC", "")
	}
	measure := func(text string, bold, small bool) int {
		old, _, _ := procSelectObject.Call(screen, m.font(bold, small))
		defer procSelectObject.Call(screen, old)
		w, _ := syscall.UTF16FromString(text)
		var sz sizeT
		if len(w) > 1 {
			procGetTextExtentPoint32W.Call(screen, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), uintptr(unsafe.Pointer(&sz)))
		}
		return (int(sz.cx) + menuTextScale - 1) / menuTextScale
	}
	rows := buildMenuRows(accounts)
	m.layout = layoutMenu(rows, scale, measure)
	procReleaseDC.Call(0, screen)
	l := m.layout
	var card []byte
	cardN := 0
	for i := range l.rows {
		r := &l.rows[i]
		if r.kind != rowAccount {
			continue
		}
		a := accounts[r.cmd-cmdAccount]
		if px := t.cards.get(t.sw, a.CardID, l.av); px != nil {
			r.avatar, r.avatarN = px, l.av
			if a.Current {
				card, cardN = px, l.av
			}
		}
	}
	m.tint = menuTint(card, cardN, l.w, l.h)
	if m.words = m.drawWords(); m.words == nil {
		return fail("words", "GDI")
	}

	// Above the mouse (the taskbar is usually below), inside the screen.
	work := mi.work
	x, bottom := pt.x, min(pt.y, work.bottom)
	y := bottom - int32(l.h)
	if x+int32(l.w) > work.right {
		x = pt.x - int32(l.w)
	}
	x = max(work.left, min(x, work.right-int32(l.w)))
	if y < work.top {
		y = min(max(pt.y, work.top), work.bottom-int32(l.h))
	}

	inst, _, _ := procGetModuleHandleW.Call(0)
	if !glassMenuReady {
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		wc := wndClassEx{lpfnWndProc: glassMenuProc, hInstance: inst, hCursor: cursor, lpszClassName: u16(glassMenuClass)}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			return fail("RegisterClassEx", err)
		}
		glassMenuReady = true
	}
	procBufferedPaintInit.Call()
	defer procBufferedPaintUnInit.Call()

	theGlassMenu = m
	defer func() { theGlassMenu = nil }()
	hwnd, _, err := procCreateWindowExW.Call(wsExToolWin|wsExTopmost, uintptr(unsafe.Pointer(u16(glassMenuClass))), uintptr(unsafe.Pointer(u16("Swapr"))),
		wsPopup|wsThickFrame, uintptr(x), uintptr(y), uintptr(l.w), uintptr(l.h), t.hwnd, 0, inst, 0)
	if hwnd == 0 {
		return fail("CreateWindowEx", err)
	}
	m.hwnd = hwnd
	defer procDestroyWindow.Call(hwnd)

	dark, corner, backdrop := int32(1), int32(dwmwcpRound), int32(dwmsbtTransientWindow)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&corner)), 4)
	if hr, _, _ := procDwmSetWindowAttribute.Call(hwnd, dwmwaSystemBackdropType, uintptr(unsafe.Pointer(&backdrop)), 4); hr != 0 {
		return fail("backdrop", fmt.Sprintf("0x%08X", uint32(hr)))
	}
	margins := [4]int32{-1, -1, -1, -1}
	if hr, _, _ := procDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&margins))); hr != 0 {
		return fail("DwmExtendFrameIntoClientArea", fmt.Sprintf("0x%08X", uint32(hr)))
	}
	logMenu("shown %dx%d at %d,%d (scale %.2f)", l.w, l.h, x, y, scale)
	procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(l.w), uintptr(l.h), swpFrameChgd|swpShowWindow)
	procSetForegroundWindow.Call(hwnd)
	procSetFocus.Call(hwnd)

	var msg winMsg
	for !m.done {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			procPostQuitMessage.Call(msg.wParam) // Swapr is quitting: let the main loop see it
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	logMenu("closed, command %d", m.result)
	return m.result, true
}

func (m *glassMenu) font(bold, small bool) uintptr {
	switch {
	case small:
		return m.fonts[2]
	case bold:
		return m.fonts[1]
	}
	return m.fonts[0]
}

// finish closes the menu with a command (0: none) and wakes its loop.
func (m *glassMenu) finish(cmd uint32) {
	if m.done {
		return
	}
	m.done, m.result = true, cmd
	procPostMessageW.Call(m.hwnd, wmNull, 0, 0)
}

func (m *glassMenu) choose(row int) {
	if row >= 0 && row < len(m.layout.rows) && m.layout.rows[row].clickable() {
		m.finish(m.layout.rows[row].cmd)
	}
}

func (m *glassMenu) setHover(row int) {
	if row != m.hover {
		m.hover = row
		procInvalidateRect.Call(m.hwnd, 0, 0)
	}
}

func lparamXY(l uintptr) (int, int) { return int(int16(l & 0xFFFF)), int(int16((l >> 16) & 0xFFFF)) }

func (m *glassMenu) wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmNcCalcSize:
		if wParam != 0 {
			return 0 // the whole window is the menu (DWM still draws the shadow and corners)
		}
	case wmNcHitTest:
		return htClient
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		m.paint()
		return 0
	case wmMouseMove:
		if !m.tracking {
			tme := trackMouseEvent{dwFlags: tmeLeave, hwndTrack: hwnd}
			tme.cbSize = uint32(unsafe.Sizeof(tme))
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			m.tracking = true
		}
		m.setHover(m.layout.rowAt(lparamXY(lParam)))
		return 0
	case wmMouseLeave:
		m.tracking = false
		m.setHover(-1)
		return 0
	case wmLButtonUp, wmRButtonUp:
		m.choose(m.layout.rowAt(lparamXY(lParam)))
		return 0
	case wmKeyDown:
		switch {
		case wParam == vkEscape:
			m.finish(0)
		case wParam == vkDown:
			m.setHover(m.layout.step(m.hover, 1))
		case wParam == vkUp:
			m.setHover(m.layout.step(m.hover, -1))
		case wParam == vkHome:
			m.setHover(m.layout.step(-1, 1))
		case wParam == vkEnd:
			m.setHover(m.layout.step(-1, -1))
		case wParam == vkReturn || wParam == vkSpace:
			m.choose(m.hover)
		case wParam >= '1' && wParam <= '9': // like Ctrl+1…9 in the window
			m.choose(m.layout.accountRow(int(wParam - '1')))
		}
		return 0
	case wmActivate:
		if wParam&0xFFFF == waInactive {
			m.finish(0) // a click elsewhere
		}
		return 0
	case wmKillFocus:
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// paint draws the menu: Swapr's pixels, then the words on top.
func (m *glassMenu) paint() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(m.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(m.hwnd, uintptr(unsafe.Pointer(&ps)))
	l := m.layout
	rc := rect{0, 0, int32(l.w), int32(l.h)}
	params := bpPaintParams{dwFlags: bppfErase}
	params.cbSize = uint32(unsafe.Sizeof(params))
	var mem uintptr
	pb, _, _ := procBeginBufferedPaint.Call(hdc, uintptr(unsafe.Pointer(&rc)), bpbfTopDownDIB, uintptr(unsafe.Pointer(&params)), uintptr(unsafe.Pointer(&mem)))
	if pb == 0 || mem == 0 {
		return
	}
	var bits unsafe.Pointer
	var row int32
	if hr, _, _ := procGetBufferedPaintBits.Call(pb, uintptr(unsafe.Pointer(&bits)), uintptr(unsafe.Pointer(&row))); hr == 0 && bits != nil && int(row) >= l.w {
		px := l.paint(m.tint, m.hover)
		overPremul(px, m.words)
		dst := unsafe.Slice((*byte)(bits), int(row)*l.h*4)
		for y := 0; y < l.h; y++ {
			copy(dst[y*int(row)*4:y*int(row)*4+l.w*4], px[y*l.w*4:(y+1)*l.w*4])
		}
	}
	procEndBufferedPaint.Call(pb, 1)
}

// drawWords has Windows draw the menu's words 4× bigger on black (red: white
// words, green: grey ones), then shrinks them to the menu's size.
func (m *glassMenu) drawWords() []byte {
	const ss = menuTextScale
	l := m.layout
	bw, bh := l.w*ss, l.h*ss
	bi := bitmapInfo{biSize: 40, biWidth: int32(bw), biHeight: -int32(bh), biPlanes: 1, biBitCount: 32}
	var bits unsafe.Pointer
	dib, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 || bits == nil {
		return nil
	}
	defer procDeleteObject.Call(dib)
	dc, _, _ := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer procDeleteDC.Call(dc)
	oldBmp, _, _ := procSelectObject.Call(dc, dib)
	defer procSelectObject.Call(dc, oldBmp)
	procSetBkMode.Call(dc, bkTransparent)
	for _, t := range l.texts() {
		f := m.font(t.bold, t.small)
		if t.title {
			f = m.fonts[3]
		}
		old, _, _ := procSelectObject.Call(dc, f)
		color := uintptr(0x0000FF) // red (COLORREF is 0x00BBGGRR)
		if t.dim {
			color = 0x00FF00 // green
		}
		procSetTextColor.Call(dc, color)
		flags := uintptr(dtSingleLine | dtVCenter | dtNoPrefix | dtEndEllipsis)
		if t.right {
			flags |= dtRight
		}
		r := rect{int32(t.r.l * ss), int32(t.r.t * ss), int32(t.r.r * ss), int32(t.r.b * ss)}
		procDrawTextW.Call(dc, uintptr(unsafe.Pointer(u16(t.text))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
		procSelectObject.Call(dc, old)
	}
	procGdiFlush.Call()
	return menuTextLayer(unsafe.Slice((*byte)(bits), bw*bh*4), l.w, l.h)
}
