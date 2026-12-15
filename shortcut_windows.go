//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// createShortcut writes a .lnk with the Windows Shell's own IShellLink
// object (the same one Explorer uses): no PowerShell, no script.

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

type comGUID struct {
	d1     uint32
	d2, d3 uint16
	d4     [8]byte
}

var (
	clsidShellLink = comGUID{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = comGUID{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = comGUID{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

const (
	coinitApartmentThreaded = 0x2
	coinitDisableOLE1DDE    = 0x4
	clsctxInprocServer      = 0x1
	rpcEChangedMode         = 0x80010106

	// Method slots in the vtables (IUnknown takes 0-2).
	slotRelease         = 2
	slotQueryInterface  = 0
	slotSetDescription  = 7  // IShellLinkW
	slotSetWorkingDir   = 9  // IShellLinkW
	slotSetIconLocation = 17 // IShellLinkW
	slotSetPath         = 20 // IShellLinkW
	slotSave            = 6  // IPersistFile
)

// comCall calls method number slot of the COM object obj. Pointers passed as
// uintptr arguments are kept on the heap and alive for the whole call.
//
//go:uintptrescapes
func comCall(obj unsafe.Pointer, slot uintptr, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, slot*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func hrErr(what string, hr uintptr) error {
	if int32(uint32(hr)) < 0 {
		return fmt.Errorf(L("raccourci du menu Démarrer (%s) : erreur 0x%08X", "Start menu shortcut (%s): error 0x%08X"), what, uint32(hr))
	}
	return nil
}

func createShortcut(lnk, target string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE)
	switch uint32(hr) {
	case 0, 1: // S_OK, S_FALSE
		defer procCoUninitialize.Call()
	case rpcEChangedMode: // COM already set up differently on this thread: usable as is
	default:
		return hrErr("CoInitializeEx", hr)
	}

	var link unsafe.Pointer
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if err := hrErr("CoCreateInstance", hr); err != nil {
		return err
	}
	defer comCall(link, slotRelease)

	set := func(what string, slot uintptr, s string, extra ...uintptr) error {
		p := u16(s)
		hr := comCall(link, slot, append([]uintptr{uintptr(unsafe.Pointer(p))}, extra...)...)
		runtime.KeepAlive(p)
		return hrErr(what, hr)
	}
	if err := set("SetPath", slotSetPath, target); err != nil {
		return err
	}
	if err := set("SetWorkingDirectory", slotSetWorkingDir, filepath.Dir(target)); err != nil {
		return err
	}
	if err := set("SetDescription", slotSetDescription, L("Changer de compte Riot en un clic", "Switch Riot accounts in one click")); err != nil {
		return err
	}
	if err := set("SetIconLocation", slotSetIconLocation, target, 0); err != nil {
		return err
	}

	var file unsafe.Pointer
	hr = comCall(link, slotQueryInterface, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&file)))
	if err := hrErr("QueryInterface", hr); err != nil {
		return err
	}
	defer comCall(file, slotRelease)
	p := u16(lnk)
	hr = comCall(file, slotSave, uintptr(unsafe.Pointer(p)), 1)
	runtime.KeepAlive(p)
	return hrErr("Save", hr)
}
