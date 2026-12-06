//go:build windows

package main

import (
	"strings"
	"syscall"
	"unsafe"
)

// Appels Windows utilisés par l'appli (bibliothèque standard de Go uniquement).

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	// crypt32 n'est chargée qu'après SetDefaultDllDirectories (recherche
	// limitée à System32) : une DLL piégée posée à côté de l'exe est ignorée.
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
	mbIconError   = 0x10
	mbIconWarning = 0x30
	mbIconInfo    = 0x40
	swShowNormal  = 1

	loadLibrarySearchSystem32 = 0x00000800
	cryptProtectUIForbidden   = 0x1
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

// u16 convertit une chaîne Go en chaîne Windows (UTF-16 terminée par zéro).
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
