//go:build windows

package main

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// dpapiCipher encrypts sessions with DPAPI: only your Windows session (on
// this PC) can decrypt them. A .bin file copied elsewhere is useless.
type dpapiCipher struct{}

// Never change this value: already-saved sessions would become unreadable.
var dpapiEntropy = []byte("RiotSwitcher/sessions/v1")

func (dpapiCipher) Encrypt(plain []byte) ([]byte, error) { return dpapi(procCryptProtectData, plain) }
func (dpapiCipher) Decrypt(enc []byte) ([]byte, error)   { return dpapi(procCryptUnprotectData, enc) }

func dpapi(proc *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, errors.New(L("données vides", "empty data"))
	}
	inBlob := dataBlob{cbData: uint32(len(in)), pbData: &in[0]}
	entropy := dataBlob{cbData: uint32(len(dpapiEntropy)), pbData: &dpapiEntropy[0]}
	var out dataBlob
	r, _, err := proc.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0, // description : inutile
		uintptr(unsafe.Pointer(&entropy)),
		0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return nil, fmt.Errorf(L("chiffrement Windows (DPAPI) : %w", "Windows encryption (DPAPI): %w"), err)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	res := make([]byte, out.cbData)
	copy(res, unsafe.Slice(out.pbData, out.cbData))
	return res, nil
}
