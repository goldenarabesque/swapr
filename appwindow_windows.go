//go:build windows

package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Swapr's own window: a regular Windows window (resizable, snaps to the edges,
// maximizes, rounded corners and shadow on Windows 11) without a title bar,
// the app drawn in it by WebView2. The page drags the window by its header
// and has its own minimize / maximize / close buttons (chrome.webview
// messages "drag", "min", "max", "close"); Swapr tells it "maximized" or
// "restored".
//
// Everything about the window happens on one OS thread of its own (Windows
// ties a window to the thread that made it; WebView2 wants an STA thread with
// a message loop). If WebView2 is missing or fails, open reports it and the
// caller falls back to an Edge app window.

var (
	procGetCurrentThreadId     = kernel32.NewProc("GetCurrentThreadId")
	procPostThreadMessageW     = user32.NewProc("PostThreadMessageW")
	procPeekMessageW           = user32.NewProc("PeekMessageW")
	procSendMessageW           = user32.NewProc("SendMessageW")
	procReleaseCapture         = user32.NewProc("ReleaseCapture")
	procGetClientRect          = user32.NewProc("GetClientRect")
	procLoadCursorW            = user32.NewProc("LoadCursorW")
	procSetTimer               = user32.NewProc("SetTimer")
	procKillTimer              = user32.NewProc("KillTimer")
	procGetDpiForWindow        = user32.NewProc("GetDpiForWindow")
	procGetSystemMetricsForDpi = user32.NewProc("GetSystemMetricsForDpi")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procDwmSetWindowAttribute  = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	appWindowClass = "SwaprWindow"

	wmMove          = 0x0003
	wmSize          = 0x0005
	wmActivate      = 0x0006
	wmClose         = 0x0010
	wmGetMinMaxInfo = 0x0024
	wmNcCalcSize    = 0x0083
	wmNcLButtonDown = 0x00A1
	wmTimer         = 0x0113
	wmEraseBkgnd    = 0x0014
	wmMoving        = 0x0216
	wmDpiChanged    = 0x02E0

	wmAppOpen  = wmApp + 40 // thread message: open (or bring forward) the window
	wmAppClose = wmApp + 41 // thread message: close it
	wmAppDrag  = wmApp + 42 // window message: start dragging it

	wsOverlappedWindow = 0x00CF0000
	wsClipChildren     = 0x02000000 // the window never paints over the view
	cwUseDefault       = 0x80000000
	htCaption          = 2
	sizeMaximized      = 2
	swHide             = 0
	swShow             = 5
	swMinimize         = 6
	swMaximize         = 3
	smCxFrame          = 32
	smCyFrame          = 33
	smCxPaddedBorder   = 92
	idcArrow           = 32512
	pmNoRemove         = 0
	showTimer          = 1
	swpNoActivateZ     = swpNoZOrder | swpNoActivate

	dwmwaUseImmersiveDarkMode = 20
)

// The window's background before the page paints (#050507, as the page).
var appBackground = [3]byte{0x05, 0x05, 0x07}

type appWindow struct {
	url, userData string
	logf          func(format string, args ...any)

	startOnce sync.Once
	startErr  error
	thread    uint32

	mu       sync.Mutex
	hwnd     uintptr // the open window, 0 if none
	place    placement
	onResult func(error) // told once whether the window showed

	// Window thread only.
	env      unsafe.Pointer
	envBusy  bool
	view     *webView
	shown    bool
	runtime  string
	settled  bool // the first window showed: WebView2 works on this PC
	maximize bool
}

var (
	theAppWindow  *appWindow
	appWindowProc = syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
		return theAppWindow.wndProc(hwnd, msg, wParam, lParam)
	})
)

func newAppWindow(url, local string) (*appWindow, error) {
	dll, err := webView2Runtime()
	if err != nil {
		return nil, err
	}
	w := &appWindow{url: url, userData: filepath.Join(local, "Swapr", "WebView2"), runtime: dll}
	w.logf = windowLog(filepath.Join(local, "Swapr", "window.log"))
	w.logf("WebView2: %s", dll)
	theAppWindow = w
	return w, nil
}

// windowLog writes the window's steps and errors to a small file (replaced at
// each start), to find out what went wrong on a PC without a debugger.
func windowLog(path string) func(string, ...any) {
	var mu sync.Mutex
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	f, err := os.Create(path)
	return func(format string, args ...any) {
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(f, "%s  %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
	}
}

// open opens the window on the given screen, or brings it forward; done is
// told whether it showed (nil) or not (then use the Edge window instead).
func (w *appWindow) open(place placement, done func(error)) {
	w.startOnce.Do(w.start)
	if w.startErr != nil {
		done(w.startErr)
		return
	}
	w.mu.Lock()
	w.place, w.onResult = place, done
	w.mu.Unlock()
	if r, _, err := procPostThreadMessageW.Call(uintptr(w.thread), wmAppOpen, 0, 0); r == 0 {
		w.result(fmt.Errorf("PostThreadMessage: %v", err))
	}
}

// window returns the open window, or 0.
func (w *appWindow) window() uintptr {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hwnd
}

// close closes the window (when Swapr quits).
func (w *appWindow) close() {
	if w.thread != 0 {
		procPostThreadMessageW.Call(uintptr(w.thread), wmAppClose, 0, 0)
	}
}

// result tells the waiting open what happened, once.
func (w *appWindow) result(err error) {
	w.mu.Lock()
	f := w.onResult
	w.onResult = nil
	w.mu.Unlock()
	if err != nil {
		w.logf("not shown: %v", err)
	}
	if f != nil {
		go f(err)
	}
}

// start runs the window thread.
func (w *appWindow) start() {
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // for good: this thread owns the window
		hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
		if failed(hr) && uint32(hr) != rpcEChangedMode {
			ready <- hrError("CoInitializeEx", hr)
			return
		}
		inst, _, _ := procGetModuleHandleW.Call(0)
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		brush, _, _ := procCreateSolidBrush.Call(uintptr(appBackground[0]) | uintptr(appBackground[1])<<8 | uintptr(appBackground[2])<<16)
		class := u16(appWindowClass)
		wc := wndClassEx{
			lpfnWndProc:   appWindowProc,
			hInstance:     inst,
			hIcon:         loadAppIcon(inst, smCxIcon, smCyIcon),
			hIconSm:       loadAppIcon(inst, smCxSmIcon, smCySmIcon),
			hCursor:       cursor,
			hbrBackground: brush,
			lpszClassName: class,
		}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			ready <- fmt.Errorf("RegisterClassEx: %v", err)
			return
		}
		tid, _, _ := procGetCurrentThreadId.Call()
		w.thread = uint32(tid)
		var m winMsg
		procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmNoRemove) // creates the thread's queue
		ready <- nil
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			if m.hwnd == 0 { // thread messages
				w.threadMessage(m.message)
				continue
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	w.startErr = <-ready
	if w.startErr != nil {
		w.logf("window thread: %v", w.startErr)
	}
}

func (w *appWindow) threadMessage(msg uint32) {
	defer w.recoverPanic()
	switch msg {
	case wmAppOpen:
		if h := w.window(); h != 0 {
			focusWindow(h)
			w.result(nil)
			return
		}
		w.create()
	case wmAppClose:
		if h := w.window(); h != 0 {
			procDestroyWindow.Call(h)
		}
	}
}

// recoverPanic: a bug in the window must not take Swapr down; the window is
// dropped and the Edge window takes over.
func (w *appWindow) recoverPanic() {
	if r := recover(); r != nil {
		w.logf("panic: %v", r)
		if h := w.window(); h != 0 {
			procDestroyWindow.Call(h)
		}
		w.result(fmt.Errorf("panic: %v", r))
	}
}

// create makes the (hidden) window in the middle of the screen, then the view.
func (w *appWindow) create() {
	w.mu.Lock()
	place := w.place
	w.mu.Unlock()
	x, y, cw, ch := w.initialRect(place)
	inst, _, _ := procGetModuleHandleW.Call(0)
	title := u16("Swapr")
	class := u16(appWindowClass)
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow|wsClipChildren, uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), 0, 0, inst, 0)
	runtime.KeepAlive(title)
	runtime.KeepAlive(class)
	if hwnd == 0 {
		w.result(fmt.Errorf("CreateWindowEx: %v", err))
		return
	}
	w.mu.Lock()
	w.hwnd = hwnd
	w.mu.Unlock()
	w.shown = false
	dark := uint32(1) // dark system menu and borders
	procDwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
	// Frame change: apply the title-bar-less client area right away.
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivateZ|swpFrameChanged)
	// Shown right away, dark until the page paints: WebView2 is made in a
	// visible window. If the page has not loaded within 15 s, give up (the
	// Edge window takes over).
	procShowWindow.Call(hwnd, swShow)
	procSetForegroundWindow.Call(hwnd)
	procSetTimer.Call(hwnd, showTimer, 15000, 0)
	w.logf("window created")
	if w.env != nil {
		w.createView(hwnd)
		return
	}
	if w.envBusy {
		return // the view is made when the environment is ready
	}
	w.envBusy = true
	err = createWebView2Environment(w.runtime, w.userData, func(env unsafe.Pointer, err error) {
		defer w.recoverPanic()
		w.envBusy = false
		if err != nil {
			w.fail(err)
			return
		}
		w.logf("environment ready")
		w.env = env
		if h := w.window(); h != 0 {
			w.createView(h)
		}
	})
	if err != nil {
		w.envBusy = false
		w.fail(err)
	}
}

func (w *appWindow) createView(hwnd uintptr) {
	err := createWebView(w.env, hwnd, func(view *webView, err error) {
		defer w.recoverPanic()
		if err != nil {
			w.fail(err)
			return
		}
		if w.window() != hwnd { // closed meanwhile
			view.close()
			return
		}
		w.logf("view ready")
		w.view = view
		view.setVisible(true)
		view.setup(appBackground)
		view.onMessage(w.message)
		view.onNavigated(func(ok bool) {
			defer w.recoverPanic()
			w.logf("page loaded (ok=%v)", ok)
			w.show()
		})
		view.onProcessFailed(func() { w.logf("WebView2 process failed") })
		w.fitView()
		if err := view.navigate(w.url); err != nil {
			w.fail(err)
		}
	})
	if err != nil {
		w.fail(err)
	}
}

// show: the page has loaded, the window is settled (in front, focused).
func (w *appWindow) show() {
	h := w.window()
	if h == 0 || w.shown {
		return
	}
	w.shown = true
	w.settled = true
	procKillTimer.Call(h, showTimer)
	procSetForegroundWindow.Call(h)
	if w.view != nil {
		w.fitView()
		w.view.setVisible(true)
		w.view.focus()
	}
	w.logf("window shown")
	w.result(nil)
}

// fail drops a window that could not show and reports it.
func (w *appWindow) fail(err error) {
	if h := w.window(); h != 0 && !w.shown {
		procDestroyWindow.Call(h)
	}
	w.result(err)
}

// message handles what the page sends.
func (w *appWindow) message(msg string) {
	h := w.window()
	if h == 0 {
		return
	}
	switch msg {
	case "drag":
		procPostMessageW.Call(h, wmAppDrag, 0, 0)
	case "min":
		procShowWindow.Call(h, swMinimize)
	case "max":
		if z, _, _ := procIsZoomed.Call(h); z != 0 {
			procShowWindow.Call(h, swRestore)
		} else {
			procShowWindow.Call(h, swMaximize)
		}
	case "close":
		procPostMessageW.Call(h, wmClose, 0, 0)
	default:
		if len(msg) > 4 && msg[:4] == "log:" && len(msg) < 300 {
			w.logf("page: %s", msg[4:])
		}
	}
}

func (w *appWindow) fitView() {
	h := w.window()
	if h == 0 || w.view == nil {
		return
	}
	var r rect
	procGetClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	w.view.setBounds(r)
	if !w.shown {
		b := w.view.bounds()
		w.logf("view bounds %d,%d %dx%d (client %dx%d)", b.left, b.top, b.right-b.left, b.bottom-b.top, r.right-r.left, r.bottom-r.top)
	}
}

func (w *appWindow) wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmNcCalcSize:
		if wParam != 0 {
			// No title bar: keep Windows' side and bottom borders (invisible
			// resize handles) but start the client area at the very top. A
			// maximized window sticks out of the screen by its frame: push
			// the top back in by as much.
			rc := (*rect)(lparamPtr(lParam)) // NCCALCSIZE_PARAMS.rgrc[0]
			top := rc.top
			procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
			rc.top = top
			if z, _, _ := procIsZoomed.Call(hwnd); z != 0 {
				rc.top += int32(frameSize(hwnd, smCyFrame))
			}
			return 0
		}
	case wmSize:
		w.fitView()
		if w.view != nil && w.shown {
			if wParam == sizeMaximized {
				w.maximize = true
				w.view.post("maximized")
			} else if w.maximize && wParam == 0 {
				w.maximize = false
				w.view.post("restored")
			}
		}
		return 0
	case wmMove, wmMoving:
		if w.view != nil {
			w.view.parentMoved()
		}
	case wmActivate:
		if wParam&0xFFFF != 0 && w.view != nil {
			w.view.focus()
		}
	case wmGetMinMaxInfo:
		mmi := (*minMaxInfo)(lparamPtr(lParam))
		dpi := windowDPI(hwnd)
		b := frameSize(hwnd, smCxFrame)
		mmi.minTrack = point{int32(dipToPx(400, dpi)) + 2*int32(b), int32(dipToPx(520, dpi)) + int32(b)}
		return 0
	case wmDpiChanged:
		r := (*rect)(lparamPtr(lParam)) // the size Windows suggests at the new scaling
		procSetWindowPos.Call(hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), swpNoActivateZ)
		return 0
	case wmAppDrag:
		// The page asked while its mouse button is down: hand the drag to
		// Windows as if the title bar had been grabbed (snap, shake, etc.).
		var pt point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		procReleaseCapture.Call()
		procSendMessageW.Call(hwnd, wmNcLButtonDown, htCaption, uintptr(uint16(pt.x))|uintptr(uint16(pt.y))<<16)
		return 0
	case wmTimer:
		if wParam == showTimer {
			procKillTimer.Call(hwnd, showTimer)
			if !w.shown {
				w.fail(errors.New("the page did not show within 15 s"))
			}
			return 0
		}
	case wmEraseBkgnd:
		if w.view != nil {
			return 1 // the view covers it all
		}
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		if w.view != nil {
			w.view.close()
			w.view = nil
		}
		w.mu.Lock()
		if w.hwnd == hwnd {
			w.hwnd = 0
		}
		w.mu.Unlock()
		w.shown = false
		w.maximize = false
		w.logf("window closed")
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// initialRect: the window's position and size so that its visible part (the
// page, 520 × 800 at 100 %) sits in the middle of the screen's work area.
// Windows adds invisible resize borders left, right and below.
func (w *appWindow) initialRect(p placement) (x, y, width, height int) {
	if !p.ok {
		return cwUseDefault, cwUseDefault, dipToPx(windowWidth, 96) + 16, dipToPx(windowHeight, 96) + 8
	}
	dpi := uint32(math.Round(96 * p.scale))
	b := frameSizeForDPI(smCxFrame, dpi)
	workW, workH := int(p.work.right-p.work.left), int(p.work.bottom-p.work.top)
	vw := min(dipToPx(windowWidth, dpi), workW)
	vh := min(dipToPx(windowHeight, dpi), workH-dipToPx(24, dpi))
	x = int(p.work.left) + (workW-vw)/2 - b
	y = int(p.work.top) + max(0, (workH-vh)/2)
	return x, y, vw + 2*b, vh + b
}

type minMaxInfo struct {
	reserved, maxSize, maxPosition, minTrack, maxTrack point
}

const (
	swpNoMove       = 0x2
	swpFrameChanged = 0x20
)

// lparamPtr turns a message's lParam into the pointer it carries.
func lparamPtr(l uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&l)) }

func windowDPI(hwnd uintptr) uint32 {
	if procGetDpiForWindow.Find() == nil {
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d != 0 {
			return uint32(d)
		}
	}
	return 96
}

func dipToPx(v int, dpi uint32) int { return int(math.Round(float64(v) * float64(dpi) / 96)) }

// frameSize: the invisible resize border of a window, at its scaling.
func frameSize(hwnd uintptr, metric uintptr) int { return frameSizeForDPI(metric, windowDPI(hwnd)) }

func frameSizeForDPI(metric uintptr, dpi uint32) int {
	if procGetSystemMetricsForDpi.Find() == nil {
		f, _, _ := procGetSystemMetricsForDpi.Call(metric, uintptr(dpi))
		p, _, _ := procGetSystemMetricsForDpi.Call(smCxPaddedBorder, uintptr(dpi))
		return int(f) + int(p)
	}
	f, _, _ := procGetSystemMetrics.Call(metric)
	p, _, _ := procGetSystemMetrics.Call(smCxPaddedBorder)
	return int(f) + int(p)
}
