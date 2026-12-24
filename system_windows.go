//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const processQueryLimitedInformation = 0x1000

type winSystem struct{}

type procEntry struct {
	pid  uint32
	name string
}

func listProcesses() ([]procEntry, error) {
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(h)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []procEntry
	for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
		out = append(out, procEntry{pid: e.ProcessID, name: strings.ToLower(syscall.UTF16ToString(e.ExeFile[:]))})
	}
	if err != syscall.ERROR_NO_MORE_FILES {
		return nil, err
	}
	return out, nil
}

func (winSystem) Processes() ([]string, error) {
	ps, err := listProcesses()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.name)
	}
	return out, nil
}

func (winSystem) ProcessPath(name string) string {
	ps, err := listProcesses()
	if err != nil {
		return ""
	}
	for _, p := range ps {
		if p.name != name {
			continue
		}
		h, err := syscall.OpenProcess(processQueryLimitedInformation, false, p.pid)
		if err != nil {
			continue
		}
		buf := make([]uint16, 1024)
		size := uint32(len(buf))
		r, _, _ := procQueryFullProcessImageNameW.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
		syscall.CloseHandle(h)
		if r != 0 {
			return syscall.UTF16ToString(buf[:size])
		}
	}
	return ""
}

func matching(names []string) []procEntry {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	ps, _ := listProcesses()
	var out []procEntry
	for _, p := range ps {
		if want[p.name] {
			out = append(out, p)
		}
	}
	return out
}

// CloseProcesses waits for the processes to close on their own during
// "grace" (after the clean-shutdown request), then force-kills the rest.
func (winSystem) CloseProcesses(names []string, grace time.Duration) error {
	deadline := time.Now().Add(grace)
	for len(matching(names)) > 0 && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
	for _, p := range matching(names) {
		h, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE|syscall.SYNCHRONIZE, false, p.pid)
		if err != nil {
			continue // already closed, or access denied (checked just after)
		}
		_ = syscall.TerminateProcess(h, 1)
		_, _ = syscall.WaitForSingleObject(h, 10000)
		syscall.CloseHandle(h)
	}
	if left := matching(names); len(left) > 0 {
		var ns []string
		for _, p := range left {
			if !contains(ns, p.name) {
				ns = append(ns, p.name)
			}
		}
		sort.Strings(ns)
		return fmt.Errorf(L("Impossible de fermer : %s.\n\nSi le Riot Client tourne en administrateur, lance aussi Swapr en administrateur.", "Could not close: %s.\n\nIf the Riot Client runs as administrator, run Swapr as administrator too."), strings.Join(ns, ", "))
	}
	time.Sleep(700 * time.Millisecond) // let Windows release the files
	return nil
}

func (winSystem) Launch(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func (winSystem) Identity(riotDir string) (riotIdentity, bool) {
	id, err := queryIdentity(riotDir)
	return id, err == nil && id.PUUID != ""
}

func (winSystem) QuitClient(riotDir string) bool { return quitClient(riotDir) }

func (winSystem) ValorantProfile(riotDir, puuid string) (valProfile, bool) {
	p, err := queryValorantProfile(riotDir, puuid)
	return p, err == nil
}

func (winSystem) LolProfile(lolDir string) (lolProfile, bool) {
	p, err := queryLolProfile(lolDir)
	return p, err == nil
}

func (winSystem) Presences(riotDir string) (map[string]Activity, bool) {
	p, err := queryPresences(riotDir)
	return p, err == nil
}

func (winSystem) OpenURL(url string) error { return openURL(url) }

func (winSystem) GetSettings(riotDir, puuid string) ([]byte, error) {
	return getPlayerSettings(riotDir, puuid)
}
func (winSystem) PutSettings(riotDir, puuid string, data []byte) error {
	return putPlayerSettings(riotDir, puuid, data)
}
func (winSystem) PressPlay(riotDir, product string) error { return pressPlay(riotDir, product) }
