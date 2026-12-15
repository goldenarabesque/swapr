//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// createJumpList writes the taskbar jump list with the Windows Shell's own
// objects (ICustomDestinationList, the list Explorer reads), no script.
// The list belongs to Swapr.exe: right-click Swapr pinned to the taskbar.

var (
	clsidDestinationList            = comGUID{0x77f10cf0, 0x3db5, 0x4966, [8]byte{0xb5, 0x20, 0xb7, 0xc5, 0x4f, 0xd3, 0x5e, 0xd6}}
	iidCustomDestinationList        = comGUID{0x6332debf, 0x87b5, 0x4670, [8]byte{0x90, 0xc0, 0x5e, 0x57, 0xb4, 0x08, 0xa4, 0x9e}}
	clsidEnumerableObjectCollection = comGUID{0x2d3468c1, 0x36a7, 0x43b6, [8]byte{0xac, 0x24, 0xd3, 0xf0, 0x2f, 0xd9, 0x60, 0x7a}}
	iidObjectCollection             = comGUID{0x5632b1a4, 0xe38a, 0x400a, [8]byte{0x92, 0x8a, 0xd4, 0xcd, 0x63, 0x23, 0x02, 0x95}}
	iidObjectArray                  = comGUID{0x92ca9dcd, 0x5622, 0x4bba, [8]byte{0xa8, 0x05, 0x5e, 0x9f, 0x54, 0x1b, 0xd8, 0xc9}}
	iidPropertyStore                = comGUID{0x886d8eeb, 0x8cf2, 0x4446, [8]byte{0x8d, 0x02, 0xcd, 0xba, 0x1d, 0xbd, 0xcf, 0x99}}
	pkeyTitle                       = propertyKey{comGUID{0xf29f85e0, 0x4ff9, 0x1068, [8]byte{0xab, 0x91, 0x08, 0x00, 0x2b, 0x27, 0xb3, 0xd9}}, 2}
)

type propertyKey struct {
	fmtid comGUID
	pid   uint32
}

// propVariant is a PROPVARIANT holding a string (VT_LPWSTR).
type propVariant struct {
	vt       uint16
	reserved [3]uint16
	val      uintptr
	_        uintptr
}

const (
	vtLPWSTR      = 31
	eAccessDenied = 0x80070005

	slotBeginList      = 4  // ICustomDestinationList
	slotAppendCategory = 5  // ICustomDestinationList
	slotAddUserTasks   = 7  // ICustomDestinationList
	slotCommitList     = 8  // ICustomDestinationList
	slotAbortList      = 11 // ICustomDestinationList
	slotGetCount       = 3  // IObjectArray
	slotGetAt          = 4  // IObjectArray
	slotAddObject      = 5  // IObjectCollection
	slotGetArguments   = 10 // IShellLinkW
	slotSetArguments   = 11 // IShellLinkW
	slotSetValue       = 6  // IPropertyStore
	slotCommit         = 7  // IPropertyStore
)

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func jumpErr(what string, hr uintptr) error {
	return fmt.Errorf(L("liste de raccourcis de la barre des tâches (%s) : erreur 0x%08X", "taskbar jump list (%s): error 0x%08X"), what, uint32(hr))
}

func coCreate(clsid, iid *comGUID) (unsafe.Pointer, uintptr) {
	var obj unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&obj)))
	return obj, hr
}

func createJumpList(exe, category string, items []jumpItem) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE)
	switch uint32(hr) {
	case 0, 1: // S_OK, S_FALSE
		defer procCoUninitialize.Call()
	case rpcEChangedMode: // COM already set up differently on this thread: usable as is
	default:
		return jumpErr("CoInitializeEx", hr)
	}

	list, hr := coCreate(&clsidDestinationList, &iidCustomDestinationList)
	if failed(hr) {
		return jumpErr("DestinationList", hr)
	}
	defer comCall(list, slotRelease)

	var slots uint32
	var removed unsafe.Pointer
	if hr := comCall(list, slotBeginList, uintptr(unsafe.Pointer(&slots)), uintptr(unsafe.Pointer(&iidObjectArray)), uintptr(unsafe.Pointer(&removed))); failed(hr) {
		return jumpErr("BeginList", hr)
	}
	done := false
	defer func() {
		if !done {
			comCall(list, slotAbortList)
		}
	}()
	// Entries the user removed from the list ("Remove from this list") must
	// not come back in this new list, or Windows refuses the whole category.
	skip := map[string]bool{}
	if removed != nil {
		for _, a := range linkArguments(removed) {
			skip[a] = true
		}
		comCall(removed, slotRelease)
	}

	coll, hr := coCreate(&clsidEnumerableObjectCollection, &iidObjectCollection)
	if failed(hr) {
		return jumpErr("EnumerableObjectCollection", hr)
	}
	defer comCall(coll, slotRelease)
	added := 0
	for _, it := range items {
		args := switchFlag + " " + it.ID
		if skip[args] {
			continue
		}
		link, err := newJumpLink(exe, args, it)
		if err != nil {
			return err
		}
		hr := comCall(coll, slotAddObject, uintptr(link))
		comCall(link, slotRelease)
		if failed(hr) {
			return jumpErr("AddObject", hr)
		}
		added++
	}
	if added > 0 {
		hr := comCall(list, slotAppendCategory, uintptr(unsafe.Pointer(u16(category))), uintptr(coll))
		if uint32(hr) == eAccessDenied {
			// Windows refuses custom categories when "Show recently opened
			// items in Start, Jump Lists and File Explorer" is off in its
			// settings: list the accounts under Tasks instead.
			hr = comCall(list, slotAddUserTasks, uintptr(coll))
		}
		if failed(hr) {
			return jumpErr("AppendCategory", hr)
		}
	}
	if hr := comCall(list, slotCommitList); failed(hr) {
		return jumpErr("CommitList", hr)
	}
	done = true
	return nil
}

// newJumpLink makes the shell link of one entry: Swapr.exe --switch <id>,
// titled with the account name.
func newJumpLink(exe, args string, it jumpItem) (unsafe.Pointer, error) {
	link, hr := coCreate(&clsidShellLink, &iidShellLinkW)
	if failed(hr) {
		return nil, jumpErr("ShellLink", hr)
	}
	ok := false
	defer func() {
		if !ok {
			comCall(link, slotRelease)
		}
	}()
	icon := it.Icon
	if icon == "" {
		icon = exe
	}
	for _, f := range []struct {
		what  string
		slot  uintptr
		value string
	}{
		{"SetPath", slotSetPath, exe},
		{"SetArguments", slotSetArguments, args},
		{"SetWorkingDirectory", slotSetWorkingDir, filepath.Dir(exe)},
		{"SetDescription", slotSetDescription, it.Tip},
	} {
		if hr := comCall(link, f.slot, uintptr(unsafe.Pointer(u16(f.value)))); failed(hr) {
			return nil, jumpErr(f.what, hr)
		}
	}
	if hr := comCall(link, slotSetIconLocation, uintptr(unsafe.Pointer(u16(icon))), 0); failed(hr) {
		return nil, jumpErr("SetIconLocation", hr)
	}

	var store unsafe.Pointer
	if hr := comCall(link, slotQueryInterface, uintptr(unsafe.Pointer(&iidPropertyStore)), uintptr(unsafe.Pointer(&store))); failed(hr) {
		return nil, jumpErr("IPropertyStore", hr)
	}
	defer comCall(store, slotRelease)
	title := u16(it.Title)
	pv := &propVariant{vt: vtLPWSTR, val: uintptr(unsafe.Pointer(title))}
	hr = comCall(store, slotSetValue, uintptr(unsafe.Pointer(&pkeyTitle)), uintptr(unsafe.Pointer(pv))) // copies the string
	runtime.KeepAlive(title)
	runtime.KeepAlive(pv)
	if failed(hr) {
		return nil, jumpErr("SetValue", hr)
	}
	if hr := comCall(store, slotCommit); failed(hr) {
		return nil, jumpErr("Commit", hr)
	}
	ok = true
	return link, nil
}

// linkArguments lists the command-line arguments of the shell links in arr.
func linkArguments(arr unsafe.Pointer) []string {
	var n uint32
	if failed(comCall(arr, slotGetCount, uintptr(unsafe.Pointer(&n)))) {
		return nil
	}
	var out []string
	buf := make([]uint16, 1024)
	for i := uint32(0); i < n; i++ {
		var link unsafe.Pointer
		if failed(comCall(arr, slotGetAt, uintptr(i), uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&link)))) || link == nil {
			continue
		}
		clear(buf)
		if !failed(comCall(link, slotGetArguments, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))) {
			out = append(out, syscall.UTF16ToString(buf))
		}
		comCall(link, slotRelease)
	}
	return out
}
