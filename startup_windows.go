//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// Registry access for "Open Swapr when Windows starts" (current user only).

var (
	advapi32            = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	procRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
)

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	// Where Task Manager records the Startup apps it turned off.
	approvedKeyPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	runValueName    = "Swapr"
)

func readRunValue() (string, bool, error) {
	raw, typ, err := regRead(runKeyPath, runValueName)
	if err == syscall.ERROR_FILE_NOT_FOUND {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ {
		return "", false, nil
	}
	buf := make([]uint16, len(raw)/2)
	for i := range buf {
		buf[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	cmd := syscall.UTF16ToString(buf)
	// Task Manager: the first byte is odd when the entry is turned off.
	disabled := false
	if b, _, err := regRead(approvedKeyPath, runValueName); err == nil && len(b) > 0 && b[0]&1 == 1 {
		disabled = true
	}
	return cmd, disabled, nil
}

func writeRunValue(cmd string, enable bool) error {
	var k syscall.Handle
	r, _, _ := procRegCreateKeyExW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(u16(runKeyPath))),
		0, 0, 0, syscall.KEY_SET_VALUE, 0, uintptr(unsafe.Pointer(&k)), 0)
	if r != 0 {
		return syscall.Errno(r)
	}
	defer syscall.RegCloseKey(k)
	v, err := syscall.UTF16FromString(cmd)
	if err != nil {
		return err
	}
	r, _, _ = procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(u16(runValueName))), 0, syscall.REG_SZ,
		uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2))
	runtime.KeepAlive(v)
	if r != 0 {
		return syscall.Errno(r)
	}
	if enable {
		return regDelete(approvedKeyPath, runValueName)
	}
	return nil
}

func deleteRunValue() error {
	if err := regDelete(runKeyPath, runValueName); err != nil {
		return err
	}
	return regDelete(approvedKeyPath, runValueName)
}

// regRead reads a value under HKEY_CURRENT_USER.
func regRead(path, name string) ([]byte, uint32, error) {
	var k syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, u16(path), 0, syscall.KEY_QUERY_VALUE, &k); err != nil {
		return nil, 0, err
	}
	defer syscall.RegCloseKey(k)
	var typ, n uint32
	if err := syscall.RegQueryValueEx(k, u16(name), nil, &typ, nil, &n); err != nil {
		return nil, 0, err
	}
	if n == 0 {
		return nil, typ, nil
	}
	buf := make([]byte, n)
	if err := syscall.RegQueryValueEx(k, u16(name), nil, &typ, &buf[0], &n); err != nil {
		return nil, 0, err
	}
	return buf[:n], typ, nil
}

// regDelete deletes a value under HKEY_CURRENT_USER (fine if it isn't there).
func regDelete(path, name string) error {
	var k syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, u16(path), 0, syscall.KEY_SET_VALUE, &k); err != nil {
		if err == syscall.ERROR_FILE_NOT_FOUND {
			return nil
		}
		return err
	}
	defer syscall.RegCloseKey(k)
	r, _, _ := procRegDeleteValueW.Call(uintptr(k), uintptr(unsafe.Pointer(u16(name))))
	if r != 0 && syscall.Errno(r) != syscall.ERROR_FILE_NOT_FOUND {
		return syscall.Errno(r)
	}
	return nil
}
