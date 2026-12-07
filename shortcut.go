package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Start menu shortcut.
//
// Windows search lists a loose Swapr.exe as a file, extension included
// ("Swapr.exe"). Apps in the Start menu are listed by their name, so Swapr
// adds a "Swapr" shortcut to your own Start menu (no admin rights needed) and
// keeps it pointing at the .exe, even after you move it. It is on by default
// and can be turned off in the app, which deletes the shortcut.

const shortcutFile = "Swapr.lnk"

// Swapped out by the tests and the dev harness.
var (
	writeShortcut  = createShortcut // shortcut_windows.go (COM IShellLink)
	executablePath = os.Executable
	tempDir        = os.TempDir
	startMenuDir   = func() (string, error) {
		cfg, err := os.UserConfigDir() // %AppData%
		if err != nil {
			return "", err
		}
		return filepath.Join(cfg, "Microsoft", "Windows", "Start Menu", "Programs"), nil
	}
)

// errFromTemp: Swapr was opened straight from inside the .zip, so Windows
// runs it from a temporary folder that will disappear.
var errFromTemp = fromTempError{}

type fromTempError struct{}

func (fromTempError) Error() string {
	return L("Swapr tourne depuis un dossier temporaire (ouvert directement dans le .zip ?). Extrais-le dans un dossier, puis relance-le pour l'ajouter au menu Démarrer.",
		"Swapr is running from a temporary folder (opened straight from the .zip?). Extract it to a folder and start it again to add it to the Start menu.")
}

// inTempDir reports whether exe lives under the temporary folder.
func inTempDir(exe string) bool {
	tmp := tempDir()
	if tmp == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(tmp), exe)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// StartMenuEnabled: on unless the user turned it off.
func (s *Switcher) StartMenuEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.store.data.NoStartMenu
}

// SyncStartMenu runs at startup: it creates the shortcut, or points it at
// this .exe again if it moved. It does nothing when the option is off, and
// does not rewrite a shortcut that is already right.
func (s *Switcher) SyncStartMenu() error {
	s.mu.Lock()
	on, last := !s.store.data.NoStartMenu, s.store.data.StartMenuTarget
	s.mu.Unlock()
	if !on {
		return nil
	}
	return s.ensureShortcut(last)
}

// SetStartMenu adds or removes the shortcut, and remembers the choice.
func (s *Switcher) SetStartMenu(on bool) error {
	s.mu.Lock()
	s.store.data.NoStartMenu = !on
	if !on {
		s.store.data.StartMenuTarget = ""
	}
	err := s.store.save()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if on {
		return s.ensureShortcut("")
	}
	dir, err := startMenuDir()
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, shortcutFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Switcher) ensureShortcut(last string) error {
	exe, err := executablePath()
	if err != nil {
		return err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	if inTempDir(exe) {
		return errFromTemp
	}
	dir, err := startMenuDir()
	if err != nil {
		return err
	}
	lnk := filepath.Join(dir, shortcutFile)
	if last != "" && strings.EqualFold(last, exe) && fileExists(lnk) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeShortcut(lnk, exe); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store.data.NoStartMenu { // turned off in the meantime
		_ = os.Remove(lnk)
		return nil
	}
	s.store.data.StartMenuTarget = exe
	return s.store.save()
}
