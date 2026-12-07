//go:build windows && !devui

package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Fonctionnement :
//  1. the .exe starts the engine and a small server on 127.0.0.1 (random port, secret token);
//  2. it opens the UI in a Microsoft Edge app window (no address
//     bar, with a separate profile in %LocalAppData%\Swapr\Window);
//  3. when you close the window, the .exe exits too.

func main() {
	if procSetDefaultDllDirectories.Find() == nil {
		procSetDefaultDllDirectories.Call(loadLibrarySearchSystem32)
	}

	appLang = windowsLanguage()

	cfg, err := os.UserConfigDir() // %AppData%
	if err != nil {
		messageBox(L("Dossier %AppData% introuvable : ", "%AppData% folder not found: ")+err.Error(), mbIconError)
		return
	}
	storeDir := filepath.Join(cfg, "Swapr")
	// Migrate data from the old version ("Riot Switcher").
	if _, err := os.Stat(storeDir); os.IsNotExist(err) {
		if st, err := os.Stat(filepath.Join(cfg, "RiotSwitcher")); err == nil && st.IsDir() {
			_ = os.Rename(filepath.Join(cfg, "RiotSwitcher"), storeDir)
		}
	}
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		messageBox(L("Impossible de créer ", "Could not create ")+storeDir+" : "+err.Error(), mbIconError)
		return
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		home, _ := os.UserHomeDir()
		local = filepath.Join(home, "AppData", "Local")
	}

	// Single instance: if the app is already running, just reopen its window.
	_, _, mutexErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(u16(`Local\Swapr-instance-unique`))))
	if errors.Is(mutexErr, syscall.ERROR_ALREADY_EXISTS) {
		if b, err := os.ReadFile(filepath.Join(storeDir, "instance.txt")); err == nil {
			if url := strings.TrimSpace(string(b)); strings.HasPrefix(url, "http://127.0.0.1:") {
				if _, err := openWindow(url, local); err == nil {
					return
				}
			}
		}
		messageBox(L("Swapr est déjà ouvert.", "Swapr is already open."), mbIconInfo)
		return
	}

	sw, err := newSwitcher(filepath.Join(local, "Riot Games", "Riot Client"), storeDir, dpapiCipher{}, winSystem{})
	if err != nil {
		messageBox(L("Démarrage impossible : ", "Could not start: ")+err.Error(), mbIconError)
		return
	}

	// A language chosen in the app overrides the Windows auto-detection.
	if l := sw.store.data.Lang; l == "fr" || l == "en" {
		appLang = l
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		messageBox(L("Démarrage impossible : ", "Could not start: ")+err.Error(), mbIconError)
		return
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		messageBox(L("Démarrage impossible : ", "Could not start: ")+err.Error(), mbIconError)
		return
	}
	token := hex.EncodeToString(secret)
	host := ln.Addr().String()
	ui := newUI(sw, token, host)
	srv := &http.Server{Handler: ui.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	sw.StartupUpdateCheck() // does nothing unless the user turned it on
	// Keep the "Swapr" shortcut in the Start menu (unless turned off).
	go func() {
		defer func() { _ = recover() }()
		_ = sw.SyncStartMenu()
	}()

	url := "http://" + host + "/auth?t=" + token
	instanceFile := filepath.Join(storeDir, "instance.txt")
	_ = os.WriteFile(instanceFile, []byte(url), 0o600)
	defer os.Remove(instanceFile)

	window, err := openWindow(url, local)
	if err != nil {
		messageBox(L("Impossible d'ouvrir la fenêtre de Swapr : ", "Could not open the Swapr window: ")+err.Error(), mbIconError)
		return
	}

	if !ui.WaitClosed(90*time.Second, 4*time.Second) {
		messageBox(L("La fenêtre de Swapr ne s'est pas ouverte.\n\nVérifie que Microsoft Edge est installé, puis relance l'appli.",
			"The Swapr window did not open.\n\nCheck that Microsoft Edge is installed, then start the app again."), mbIconWarning)
	}

	// Let an ongoing operation (a switch, say) finish before quitting.
	sw.mu.Lock()
	_ = srv.Close()
	if window != nil {
		_ = window.Kill() // only the Edge process we launched, with our separate profile
	}
}

// openWindow opens the UI in "app" mode (Edge, else Chrome),
// and, as a last resort, in the default browser.
func openWindow(url, local string) (*os.Process, error) {
	for _, exe := range browserCandidates() {
		if !fileExists(exe) {
			continue
		}
		profile := filepath.Join(local, "Swapr", "Window")
		if strings.EqualFold(filepath.Base(exe), "chrome.exe") {
			profile = filepath.Join(local, "Swapr", "WindowChrome")
		}
		cmd := exec.Command(exe,
			"--app="+url,
			"--user-data-dir="+profile,
			"--window-size=520,800",
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-extensions",
			"--disable-sync",
			"--hide-crash-restore-bubble",
			"--lang="+appLang,
		)
		if err := cmd.Start(); err == nil {
			return cmd.Process, nil
		}
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(url))), 0, 0, swShowNormal)
	if r <= 32 {
		return nil, errors.New(L("aucun navigateur trouvé (Microsoft Edge est nécessaire)", "no browser found (Microsoft Edge is required)"))
	}
	return nil, nil
}

func browserCandidates() []string {
	pf86, pf, la := os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")
	var out []string
	for _, base := range []string{pf86, pf, la} {
		if base != "" {
			out = append(out, filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"))
		}
	}
	if p := registryAppPath("msedge.exe"); p != "" {
		out = append(out, p)
	}
	for _, base := range []string{pf, pf86, la} {
		if base != "" {
			out = append(out, filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
		}
	}
	if p := registryAppPath("chrome.exe"); p != "" {
		out = append(out, p)
	}
	return out
}

// registryAppPath reads HKLM\…\App Paths\<name> (location declared by the installer).
func registryAppPath(name string) string {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, u16(`SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+name), 0, syscall.KEY_READ, &k) != nil {
		return ""
	}
	defer syscall.RegCloseKey(k)
	buf := make([]uint16, 1024)
	n := uint32(len(buf) * 2)
	var typ uint32
	if syscall.RegQueryValueEx(k, nil, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
		return ""
	}
	p := strings.Trim(syscall.UTF16ToString(buf), `" `)
	if !strings.EqualFold(filepath.Base(p), name) {
		return ""
	}
	return p
}

// windowsLanguage: French if Windows is in French, English otherwise.
func windowsLanguage() string {
	if procGetUserDefaultUILanguage.Find() == nil {
		id, _, _ := procGetUserDefaultUILanguage.Call()
		if id&0x3FF == 0x0C { // LANG_FRENCH
			return "fr"
		}
		return "en"
	}
	return "fr"
}

// openURL opens an https URL in the default browser.
func openURL(url string) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New("address refused")
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(url))), 0, 0, swShowNormal)
	if r <= 32 {
		return errors.New(L("impossible d'ouvrir le navigateur", "could not open the browser"))
	}
	return nil
}
