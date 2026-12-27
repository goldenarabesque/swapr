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
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Fonctionnement :
//  1. the .exe starts the engine and a small server on 127.0.0.1 (random port, secret token);
//  2. it puts its icon next to the clock (tray.go) and opens the UI in a
//     window of its own drawn by WebView2, the Edge engine built into Windows
//     (appwindow_windows.go); if WebView2 is missing or fails, in a Microsoft
//     Edge app window instead (separate profile in %LocalAppData%\Swapr\Window);
//  3. closing the window keeps Swapr next to the clock; "Quit" in the icon's
//     menu closes it for good.
//
// Command line (written by Swapr itself):
//   --switch <id>  switch to that account without opening the window (taskbar jump list)
//   --startup      opened by Windows at sign-in ("Open Swapr when Windows starts")
//   --updated <pid> started by the previous version after a one-click update:
//                  wait for it to quit first

// The icon next to the clock lives on the main OS thread (Windows ties a
// window and its messages to the thread that created it).
func init() { runtime.LockOSThread() }

func main() {
	if procSetDefaultDllDirectories.Find() == nil {
		procSetDefaultDllDirectories.Call(loadLibrarySearchSystem32)
	}

	appLang = windowsLanguage()
	jumpID := switchArg(os.Args[1:]) // a jump list entry was clicked
	if pid := updatedArg(os.Args[1:]); pid > 0 {
		waitForExit(pid, 15*time.Second) // the old version is closing
	}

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

	// Single instance: if the app is already running, bring its window to
	// the front (or, from the jump list, hand it the switch).
	_, _, mutexErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(u16(`Local\Swapr-instance-unique`))))
	if errors.Is(mutexErr, syscall.ERROR_ALREADY_EXISTS) {
		if jumpID != "" {
			url := instanceURL(storeDir)
			for i := 0; url == "" && i < 40; i++ { // the other Swapr may still be starting
				time.Sleep(150 * time.Millisecond)
				url = instanceURL(storeDir)
			}
			if url == "" {
				messageBox(L("Swapr est en train de démarrer. Réessaie dans un instant.", "Swapr is starting. Try again in a moment."), mbIconInfo)
				return
			}
			jumpSwitch(url, jumpID, askYesNo, tellBox)
			return
		}
		if url := instanceURL(storeDir); url != "" {
			allowForeground()
			if postShow(url) == nil {
				return
			}
			if _, err := openWindow(url, local, screenUnderMouse()); err == nil {
				return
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

	// What a previous one-click update left (Swapr.exe.old).
	if exe, err := sw.executable(); err == nil {
		cleanupOldExecutables(exe)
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
	url := "http://" + host + "/auth?t=" + token
	ui := newUI(sw, token, host)
	windows := &appWindows{url: url, local: local, ui: ui}
	if os.Getenv("SWAPR_EDGE_WINDOW") == "" {
		if aw, err := newAppWindow(url, local); err == nil {
			windows.native = aw
		}
	}

	// The icon next to the clock. Without it (it should not happen), Swapr
	// closes with its window, as it used to.
	tr, trayErr := newTray(sw, trayActions{
		Open:     windows.show,
		Settings: func() { ui.ShowSettings(); windows.show() },
		Switch:   func(id string) { jumpSwitch(url, id, askYesNo, tellBox) },
	})
	ui.OnShow = windows.show
	ui.OnRestart = func() { // after a one-click update: start the new .exe, quit this one
		exe, err := sw.executable()
		if err == nil {
			err = exec.Command(exe, updatedFlag, strconv.Itoa(os.Getpid())).Start()
		}
		if err != nil {
			messageBox(L("Swapr a été mis à jour. Relance-le pour utiliser la nouvelle version.", "Swapr was updated. Start it again to use the new version."), mbIconInfo)
		}
		if tr != nil {
			tr.quit()
		} else {
			windows.close()
		}
	}
	ui.OnChange = func() { // accounts changed: rewrite the jump list and the icon's menu
		background(sw.SyncJumpList)
		if tr != nil {
			background(tr.refresh)
		}
	}

	srv := &http.Server{Handler: ui.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	go func() {
		sw.checkSavedSessions() // saved sessions that no longer sign in
		sw.WatchProfiles()      // cards and activity kept up to date
	}()
	if jumpID == "" {
		sw.StartupUpdateCheck() // does nothing unless the user turned it on
	}
	// Keep the Start menu shortcut, the jump list and the "open with
	// Windows" entry pointing at this .exe (each one unless turned off).
	background(sw.SyncStartMenu)
	background(sw.SyncJumpList)
	background(sw.SyncStartup)

	instanceFile := filepath.Join(storeDir, "instance.txt")
	_ = os.WriteFile(instanceFile, []byte(url), 0o600)
	defer os.Remove(instanceFile)

	switch {
	case trayErr != nil && jumpID != "":
		// Started from the jump list: switch without a window, then quit,
		// unless the window was opened in the meantime.
		jumpSwitch(url, jumpID, askYesNo, tellBox)
		ui.WaitClosed(1500*time.Millisecond, 4*time.Second)

	case trayErr != nil:
		if err := windows.open(); err != nil {
			messageBox(L("Impossible d’ouvrir la fenêtre de Swapr : ", "Could not open the Swapr window: ")+err.Error(), mbIconError)
			return
		}
		if !ui.WaitClosed(90*time.Second, 4*time.Second) {
			messageBox(windowMissing(), mbIconWarning)
		}

	default:
		if jumpID != "" {
			// From the jump list: switch without a window, Swapr stays next to the clock.
			go jumpSwitch(url, jumpID, askYesNo, tellBox)
		} else {
			if err := windows.open(); err != nil {
				messageBox(L("Impossible d’ouvrir la fenêtre de Swapr : ", "Could not open the Swapr window: ")+err.Error(), mbIconError)
			}
			go func() {
				if !ui.WaitOpened(90 * time.Second) {
					messageBox(windowMissing(), mbIconWarning)
				}
			}()
		}
		// When the window closes: quit, if that's the choice in Settings;
		// otherwise, the first time, say that Swapr is still there.
		go ui.WatchClosed(4*time.Second, func() {
			if sw.CloseQuits() {
				go func() {
					ui.WaitIdle()          // a switch in progress finishes first
					if ui.Windows() == 0 { // not opened again meanwhile
						tr.quit()
					}
				}()
				return
			}
			if sw.TakeTrayHint() {
				tr.showHint()
			}
		})
		tr.run() // until "Quit" in the icon's menu
	}

	// Let an ongoing operation (a switch, say) finish before quitting.
	waitBackground(5 * time.Second)
	sw.mu.Lock()
	_ = srv.Close()
	windows.close()
}

func windowMissing() string {
	return L("La fenêtre de Swapr ne s’est pas ouverte.\n\nVérifie que Microsoft Edge est installé, puis relance l’appli.",
		"The Swapr window did not open.\n\nCheck that Microsoft Edge is installed, then start the app again.")
}

// appWindows opens Swapr's window, or brings it to the front if it is open:
// its own window (WebView2) if it can, else an Edge app window.
type appWindows struct {
	url, local string
	ui         *UI
	native     *appWindow // nil: no WebView2 on this PC

	mu         sync.Mutex
	opened     time.Time     // last time a window was asked for
	procs      []*os.Process // Edge processes started by Swapr (separate profile)
	nativeDown bool          // its own window failed: Edge for the rest of the session
}

func (w *appWindows) show() {
	if h := findAppWindow(); h != 0 {
		focusWindow(h)
		return
	}
	w.mu.Lock()
	recent := time.Since(w.opened) < 4*time.Second && w.ui.Windows() == 0
	w.mu.Unlock()
	if !recent { // else one is already on its way (double click)
		_ = w.open()
	}
}

func (w *appWindows) open() error {
	place := screenUnderMouse()
	w.mu.Lock()
	native := w.native != nil && !w.nativeDown
	w.opened = time.Now()
	w.mu.Unlock()
	if native {
		w.native.open(place, func(err error) {
			if err == nil {
				return
			}
			w.mu.Lock()
			w.nativeDown = true
			w.mu.Unlock()
			w.native.logf("Edge window instead")
			_ = w.openEdge(place)
		})
		return nil
	}
	return w.openEdge(place)
}

// openEdge opens the UI in an Edge app window.
func (w *appWindows) openEdge(place placement) error {
	p, err := openWindow(w.url, w.local, place)
	if err != nil {
		return err
	}
	place.centerWhenShown()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.opened = time.Now()
	if p != nil {
		w.procs = append(w.procs, p)
	}
	return nil
}

// close closes Swapr's window, and ends the Edge processes Swapr started
// (only its separate profile).
func (w *appWindows) close() {
	if w.native != nil {
		w.native.close()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.procs {
		_ = p.Kill()
	}
}

var backgroundTasks sync.WaitGroup

// background runs f in its own goroutine; a failure there never stops Swapr.
func background(f func() error) {
	backgroundTasks.Add(1)
	go func() {
		defer backgroundTasks.Done()
		defer func() { _ = recover() }()
		_ = f()
	}()
}

// waitBackground waits for the background tasks, at most d.
func waitBackground(d time.Duration) {
	done := make(chan struct{})
	go func() { backgroundTasks.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
	}
}

// askYesNo and tellBox show the jump list's questions and errors.
func askYesNo(text string) bool {
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16("Swapr"))),
		mbYesNo|mbIconWarning|mbSetForeground|mbTopmost)
	return r == idYes
}

func tellBox(text string, isErr bool) {
	icon := uint32(mbIconInfo)
	if isErr {
		icon = mbIconError
	}
	messageBox(text, icon|mbSetForeground|mbTopmost)
}

// openWindow opens the UI in "app" mode (Edge, else Chrome), in the middle
// of the given screen, and, as a last resort, in the default browser.
func openWindow(url, local string, place placement) (*os.Process, error) {
	for _, exe := range browserCandidates() {
		if !fileExists(exe) {
			continue
		}
		profile := filepath.Join(local, "Swapr", "Window")
		if strings.EqualFold(filepath.Base(exe), "chrome.exe") {
			profile = filepath.Join(local, "Swapr", "WindowChrome")
		}
		args := append([]string{
			"--app=" + url,
			"--user-data-dir=" + profile,
		}, place.windowArgs()...)
		cmd := exec.Command(exe, append(args,
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-extensions",
			"--disable-sync",
			"--hide-crash-restore-bubble",
			"--lang="+appLang,
		)...)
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
		return errors.New(L("impossible d’ouvrir le navigateur", "could not open the browser"))
	}
	return nil
}

// waitForExit waits until a process has quit (at most d).
func waitForExit(pid int, d time.Duration) {
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return // already gone
	}
	defer syscall.CloseHandle(h)
	_, _ = syscall.WaitForSingleObject(h, uint32(d.Milliseconds()))
}
