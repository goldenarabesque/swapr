package main

import "strings"

// Open Swapr when Windows starts (off by default).
//
// Turning it on adds a "Swapr" value to
// HKCU\Software\Microsoft\Windows\CurrentVersion\Run, the per-user list of
// programs Windows opens when you sign in (no admin rights). Task Manager's
// Startup apps tab lists it and can turn it off as well; Swapr shows the
// option as off then. Turning it off in Swapr deletes the value.

// Swapped out by the tests and the dev harness (startup_windows.go: registry).
var (
	readRunEntry   = readRunValue   // command, disabled in Task Manager, error
	writeRunEntry  = writeRunValue  // command, enable (clears a Task Manager "disabled")
	removeRunEntry = deleteRunValue // also forgets the Task Manager state
)

// errStartupFromTemp: Swapr was opened straight from inside the .zip.
var errStartupFromTemp = startupTempError{}

type startupTempError struct{}

func (startupTempError) Error() string {
	return L("Swapr tourne depuis un dossier temporaire (ouvert directement dans le .zip ?). Extrais-le dans un dossier, puis relance-le pour l'ouvrir au démarrage de Windows.",
		"Swapr is running from a temporary folder (opened straight from the .zip?). Extract it to a folder and start it again to open it when Windows starts.")
}

func startupCommand(exe string) string { return `"` + exe + `" ` + startupFlag }

// isOurs: the Run value was written by Swapr (it ends with --startup).
func isOurs(cmd string) bool { return strings.HasSuffix(strings.TrimSpace(cmd), `" `+startupFlag) }

// StartupEnabled: Swapr opens when Windows starts.
func (s *Switcher) StartupEnabled() bool {
	cmd, disabled, err := readRunEntry()
	return err == nil && cmd != "" && !disabled
}

// SetStartup adds or removes Swapr from the programs Windows opens at sign-in.
func (s *Switcher) SetStartup(on bool) error {
	if !on {
		return removeRunEntry()
	}
	exe, err := currentExe()
	if err != nil {
		return err
	}
	if inTempDir(exe) {
		return errStartupFromTemp
	}
	return writeRunEntry(startupCommand(exe), true)
}

// SyncStartup runs at startup: if Swapr is set to open with Windows but the
// .exe moved, it points the entry at this .exe (without turning back on an
// entry disabled in Task Manager).
func (s *Switcher) SyncStartup() error {
	cmd, _, err := readRunEntry()
	if err != nil || cmd == "" || !isOurs(cmd) {
		return err
	}
	exe, err := currentExe()
	if err != nil || inTempDir(exe) {
		return err
	}
	if want := startupCommand(exe); !strings.EqualFold(cmd, want) {
		return writeRunEntry(want, false)
	}
	return nil
}
