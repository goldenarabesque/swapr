//go:build windows

package main

import (
	"strings"
	"syscall"
	"unsafe"
)

// Windows calls used by the app (Go standard library only).

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	// crypt32 is loaded only after SetDefaultDllDirectories (search
	// limited to System32): a planted DLL next to the exe is ignored.
	crypt32 = syscall.NewLazyDLL("crypt32.dll")

	procSetDefaultDllDirectories   = kernel32.NewProc("SetDefaultDllDirectories")
	procCreateMutexW               = kernel32.NewProc("CreateMutexW")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procLocalFree                  = kernel32.NewProc("LocalFree")
	procGetUserDefaultUILanguage   = kernel32.NewProc("GetUserDefaultUILanguage")
	procMessageBoxW                = user32.NewProc("MessageBoxW")
	procShellExecuteW              = shell32.NewProc("ShellExecuteW")
	procCryptProtectData           = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData         = crypt32.NewProc("CryptUnprotectData")
)

const (
	mbIconError     = 0x10
	mbIconWarning   = 0x30
	mbIconInfo      = 0x40
	mbYesNo         = 0x4
	mbSetForeground = 0x10000
	mbTopmost       = 0x40000
	idYes           = 6
	swShowNormal    = 1

	loadLibrarySearchSystem32 = 0x00000800
	cryptProtectUIForbidden   = 0x1
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

// u16 converts a Go string to a Windows string (zero-terminated UTF-16).
func u16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func messageBox(text string, flags uint32) {
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16("Swapr"))), uintptr(flags))
}
