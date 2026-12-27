//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// WebView2 is the Edge engine built into Windows 10 and 11 (the "Evergreen"
// runtime). Swapr's own window (appwindow_windows.go) shows the app with it.
// Go standard library only: the runtime's own entry point is called directly
// (no WebView2Loader.dll to ship), and its COM interfaces are reached through
// their method slots, numbered as in WebView2.h.

var (
	procLoadLibraryExW = kernel32.NewProc("LoadLibraryExW")
	procCoTaskMemFree  = ole32.NewProc("CoTaskMemFree")
)

const (
	loadLibrarySearchDllLoadDir  = 0x100
	loadLibrarySearchDefaultDirs = 0x1000
)

// Method slots (IUnknown takes 0-2).
const (
	// ICoreWebView2Environment
	slotEnvCreateController = 3

	// ICoreWebView2Controller
	slotCtlPutIsVisible       = 4
	slotCtlGetBounds          = 5
	slotCtlPutBounds          = 6
	slotCtlMoveFocus          = 12
	slotCtlNotifyParentMoved  = 23
	slotCtlClose              = 24
	slotCtlGetCoreWebView2    = 25
	slotCtl2PutDefaultBgColor = 27 // ICoreWebView2Controller2

	// ICoreWebView2
	slotWvGetSettings            = 3
	slotWvNavigate               = 5
	slotWvAddNavigationCompleted = 15
	slotWvAddProcessFailed       = 25
	slotWvPostWebMessageAsString = 33
	slotWvAddWebMessageReceived  = 34

	// ICoreWebView2Settings
	slotSetPutIsStatusBarEnabled        = 10
	slotSetPutAreDevToolsEnabled        = 12
	slotSetPutAreDefaultContextMenus    = 14
	slotSetPutAreHostObjectsAllowed     = 16
	slotSetPutIsZoomControlEnabled      = 18
	slotSetPutIsBuiltInErrorPageEnabled = 20

	// ICoreWebView2NavigationCompletedEventArgs
	slotNavArgsGetIsSuccess = 3
	// ICoreWebView2WebMessageReceivedEventArgs
	slotMsgArgsTryGetString = 5
)

var iidCoreWebView2Controller2 = comGUID{0xC979903E, 0xD4CA, 0x4228, [8]byte{0x92, 0xEB, 0x47, 0xEE, 0x3F, 0xA9, 0x6E, 0xAB}}

// webView2Runtime finds EmbeddedBrowserWebView.dll of the installed runtime:
// the newest version under …\Microsoft\EdgeWebView\Application, for the whole
// machine (the usual case) or for the user only.
func webView2Runtime() (string, error) {
	type found struct {
		ver  [4]int
		path string
	}
	var all []found
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		root := filepath.Join(base, "Microsoft", "EdgeWebView", "Application")
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			v, ok := parseVersion4(e.Name())
			if !e.IsDir() || !ok {
				continue
			}
			dll := filepath.Join(root, e.Name(), "EBWebView", "x64", "EmbeddedBrowserWebView.dll")
			if fileExists(dll) {
				all = append(all, found{v, dll})
			}
		}
	}
	if len(all) == 0 {
		return "", errors.New("WebView2 runtime not installed")
	}
	sort.Slice(all, func(i, j int) bool {
		for k := range all[i].ver {
			if all[i].ver[k] != all[j].ver[k] {
				return all[i].ver[k] > all[j].ver[k]
			}
		}
		return false
	})
	return all[0].path, nil
}

// parseVersion4 reads "131.0.2903.70".
func parseVersion4(s string) ([4]int, bool) {
	var v [4]int
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// ---------- Handlers (COM objects implemented here) ----------

// A WebView2 callback: IUnknown plus Invoke. Completion handlers get
// (HRESULT, object), event handlers get (sender, args).
type comHandler struct {
	vtbl       *comHandlerVtbl
	refs       int32
	onComplete func(hr uintptr, obj unsafe.Pointer)
	onEvent    func(sender, args unsafe.Pointer)
}

type comHandlerVtbl struct{ queryInterface, addRef, release, invoke uintptr }

var (
	handlerQI = syscall.NewCallback(func(this *comHandler, _ unsafe.Pointer, out *unsafe.Pointer) uintptr {
		*out = unsafe.Pointer(this)
		atomic.AddInt32(&this.refs, 1)
		return 0
	})
	handlerAddRef  = syscall.NewCallback(func(this *comHandler) uintptr { return uintptr(atomic.AddInt32(&this.refs, 1)) })
	handlerRelease = syscall.NewCallback(func(this *comHandler) uintptr { return uintptr(atomic.AddInt32(&this.refs, -1)) })

	completeVtbl = &comHandlerVtbl{handlerQI, handlerAddRef, handlerRelease, syscall.NewCallback(
		func(this *comHandler, hr uintptr, obj unsafe.Pointer) uintptr {
			this.onComplete(hr, obj)
			return 0
		})}
	eventVtbl = &comHandlerVtbl{handlerQI, handlerAddRef, handlerRelease, syscall.NewCallback(
		func(this *comHandler, sender, args unsafe.Pointer) uintptr {
			this.onEvent(sender, args)
			return 0
		})}

	// WebView2 keeps pointers to the handlers: they stay reachable for good
	// (a handful per window).
	handlersMu sync.Mutex
	handlers   []*comHandler
)

func keepHandler(h *comHandler) *comHandler {
	handlersMu.Lock()
	handlers = append(handlers, h)
	handlersMu.Unlock()
	return h
}

func completionHandler(f func(hr uintptr, obj unsafe.Pointer)) *comHandler {
	return keepHandler(&comHandler{vtbl: completeVtbl, refs: 1, onComplete: f})
}

func eventHandler(f func(sender, args unsafe.Pointer)) *comHandler {
	return keepHandler(&comHandler{vtbl: eventVtbl, refs: 1, onEvent: f})
}

func hrError(what string, hr uintptr) error {
	if !failed(hr) {
		return nil
	}
	return fmt.Errorf("%s: 0x%08X", what, uint32(hr))
}

// ---------- Environment, controller, view ----------

// createWebView2Environment starts the runtime for a user data folder; done
// runs on the calling thread's message loop (an STA thread) with the
// environment, or an error.
func createWebView2Environment(dll, userData string, done func(env unsafe.Pointer, err error)) error {
	path := u16(dll)
	mod, _, err := procLoadLibraryExW.Call(uintptr(unsafe.Pointer(path)), 0, loadLibrarySearchDllLoadDir|loadLibrarySearchDefaultDirs)
	runtime.KeepAlive(path)
	if mod == 0 {
		return fmt.Errorf("LoadLibraryEx: %v", err)
	}
	name := append([]byte("CreateWebViewEnvironmentWithOptionsInternal"), 0)
	fn, _, _ := procGetProcAddress.Call(mod, uintptr(unsafe.Pointer(&name[0])))
	runtime.KeepAlive(name)
	if fn == 0 {
		return errors.New("CreateWebViewEnvironmentWithOptionsInternal not found")
	}
	h := completionHandler(func(hr uintptr, env unsafe.Pointer) {
		if err := hrError("environment", hr); err != nil || env == nil {
			if err == nil {
				err = errors.New("environment: none")
			}
			done(nil, err)
			return
		}
		comCall(env, 1) // AddRef: kept
		done(env, nil)
	})
	folder := u16(userData)
	// (check for a running browser with this folder, runtime type: 0 the
	// installed runtime, 1 a copy; user data folder, no options, handler).
	var hr uintptr
	for _, kind := range []uintptr{0, 1} {
		hr, _, _ = syscall.SyscallN(fn, 1, kind, uintptr(unsafe.Pointer(folder)), 0, uintptr(unsafe.Pointer(h)))
		if !failed(hr) {
			break
		}
	}
	runtime.KeepAlive(folder)
	return hrError("CreateWebViewEnvironmentWithOptionsInternal", hr)
}

// webView: a controller (the view inside a window) and its CoreWebView2.
type webView struct {
	controller unsafe.Pointer
	core       unsafe.Pointer
}

// createWebView puts a view in the window; done runs with it, or an error.
func createWebView(env unsafe.Pointer, hwnd uintptr, done func(wv *webView, err error)) error {
	h := completionHandler(func(hr uintptr, ctl unsafe.Pointer) {
		if err := hrError("controller", hr); err != nil || ctl == nil {
			if err == nil {
				err = errors.New("controller: none")
			}
			done(nil, err)
			return
		}
		comCall(ctl, 1) // AddRef: kept
		var core unsafe.Pointer
		if err := hrError("CoreWebView2", comCall(ctl, slotCtlGetCoreWebView2, uintptr(unsafe.Pointer(&core)))); err != nil || core == nil {
			comCall(ctl, slotCtlClose)
			comCall(ctl, slotRelease)
			if err == nil {
				err = errors.New("CoreWebView2: none")
			}
			done(nil, err)
			return
		}
		done(&webView{controller: ctl, core: core}, nil)
	})
	return hrError("CreateCoreWebView2Controller", comCall(env, slotEnvCreateController, hwnd, uintptr(unsafe.Pointer(h))))
}

// setup: no status bubble, dev tools, zoom, browser context menu or error
// page, and a dark background until the page paints.
func (wv *webView) setup(bg [3]byte) {
	var settings unsafe.Pointer
	if hr := comCall(wv.core, slotWvGetSettings, uintptr(unsafe.Pointer(&settings))); !failed(hr) && settings != nil {
		comCall(settings, slotSetPutIsStatusBarEnabled, 0)
		comCall(settings, slotSetPutAreDevToolsEnabled, 0)
		comCall(settings, slotSetPutAreDefaultContextMenus, 0)
		comCall(settings, slotSetPutAreHostObjectsAllowed, 0)
		comCall(settings, slotSetPutIsZoomControlEnabled, 0)
		comCall(settings, slotSetPutIsBuiltInErrorPageEnabled, 0)
		comCall(settings, slotRelease)
	}
	var ctl2 unsafe.Pointer
	if hr := comCall(wv.controller, slotQueryInterface, uintptr(unsafe.Pointer(&iidCoreWebView2Controller2)), uintptr(unsafe.Pointer(&ctl2))); !failed(hr) && ctl2 != nil {
		// COREWEBVIEW2_COLOR {A, R, G, B}, passed by value
		comCall(ctl2, slotCtl2PutDefaultBgColor, uintptr(0xFF)|uintptr(bg[0])<<8|uintptr(bg[1])<<16|uintptr(bg[2])<<24)
		comCall(ctl2, slotRelease)
	}
}

// onNavigated calls f(success) after each navigation.
func (wv *webView) onNavigated(f func(ok bool)) {
	h := eventHandler(func(_, args unsafe.Pointer) {
		var ok int32
		if args != nil {
			comCall(args, slotNavArgsGetIsSuccess, uintptr(unsafe.Pointer(&ok)))
		}
		f(ok != 0)
	})
	var token int64
	comCall(wv.core, slotWvAddNavigationCompleted, uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&token)))
}

// onProcessFailed calls f when the page's processes crash.
func (wv *webView) onProcessFailed(f func()) {
	h := eventHandler(func(_, _ unsafe.Pointer) { f() })
	var token int64
	comCall(wv.core, slotWvAddProcessFailed, uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&token)))
}

// onMessage calls f with each string the page sends (chrome.webview.postMessage).
func (wv *webView) onMessage(f func(msg string)) {
	h := eventHandler(func(_, args unsafe.Pointer) {
		if args == nil {
			return
		}
		var p *uint16
		if failed(comCall(args, slotMsgArgsTryGetString, uintptr(unsafe.Pointer(&p)))) || p == nil {
			return
		}
		s := utf16PtrToString(p)
		procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
		f(s)
	})
	var token int64
	comCall(wv.core, slotWvAddWebMessageReceived, uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&token)))
}

func (wv *webView) navigate(url string) error {
	p := u16(url)
	hr := comCall(wv.core, slotWvNavigate, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	return hrError("Navigate", hr)
}

func (wv *webView) post(msg string) {
	p := u16(msg)
	comCall(wv.core, slotWvPostWebMessageAsString, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

// setBounds fits the view to the window's client area.
func (wv *webView) setBounds(r rect) {
	comCall(wv.controller, slotCtlPutBounds, uintptr(unsafe.Pointer(&r))) // RECT by value = pointer on x64
	runtime.KeepAlive(&r)
}

func (wv *webView) bounds() rect {
	var r rect
	comCall(wv.controller, slotCtlGetBounds, uintptr(unsafe.Pointer(&r)))
	return r
}

func (wv *webView) setVisible(v bool) {
	b := uintptr(0)
	if v {
		b = 1
	}
	comCall(wv.controller, slotCtlPutIsVisible, b)
}

func (wv *webView) focus()       { comCall(wv.controller, slotCtlMoveFocus, 0) } // PROGRAMMATIC
func (wv *webView) parentMoved() { comCall(wv.controller, slotCtlNotifyParentMoved) }

// close ends the view and lets go of it.
func (wv *webView) close() {
	if wv.core != nil {
		comCall(wv.core, slotRelease)
		wv.core = nil
	}
	if wv.controller != nil {
		comCall(wv.controller, slotCtlClose)
		comCall(wv.controller, slotRelease)
		wv.controller = nil
	}
}

// utf16PtrToString reads a NUL-terminated UTF-16 string.
func utf16PtrToString(p *uint16) string {
	var s []uint16
	for ptr := unsafe.Pointer(p); ; ptr = unsafe.Add(ptr, 2) {
		c := *(*uint16)(ptr)
		if c == 0 {
			break
		}
		s = append(s, c)
		if len(s) > 1<<16 {
			break
		}
	}
	return syscall.UTF16ToString(s)
}
