package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

type fakeShortcuts struct {
	dir    string // Start menu "Programs" folder
	exe    string // where the running .exe is
	writes []string
}

func (f *fakeShortcuts) lnk() string { return filepath.Join(f.dir, shortcutFile) }

// withShortcuts replaces the Windows parts of the Start menu shortcut.
func withShortcuts(t *testing.T) *fakeShortcuts {
	t.Helper()
	root := t.TempDir()
	f := &fakeShortcuts{dir: filepath.Join(root, "Programs"), exe: filepath.Join(root, "Apps", "Swapr.exe")}
	pw, pe, pt, pd := writeShortcut, executablePath, tempDir, startMenuDir
	writeShortcut = func(lnk, target string) error {
		f.writes = append(f.writes, target)
		return os.WriteFile(lnk, []byte(target), 0o644)
	}
	executablePath = func() (string, error) { return f.exe, nil }
	tempDir = func() string { return filepath.Join(root, "Temp") }
	startMenuDir = func() (string, error) { return f.dir, nil }
	t.Cleanup(func() { writeShortcut, executablePath, tempDir, startMenuDir = pw, pe, pt, pd })
	return f
}

func TestStartMenuShortcutIsOnByDefault(t *testing.T) {
	e := newEnv(t)
	f := withShortcuts(t)
	if !e.sw.StartMenuEnabled() || !e.sw.Status().StartMenu {
		t.Fatal("the Start menu shortcut must be on by default")
	}
	must(t, e.sw.SyncStartMenu())
	b, err := os.ReadFile(f.lnk())
	must(t, err)
	if string(b) != f.exe {
		t.Fatalf("shortcut points at %q, want %q", b, f.exe)
	}
	// Already right: not rewritten at the next start.
	must(t, e.sw.SyncStartMenu())
	if len(f.writes) != 1 {
		t.Fatalf("shortcut rewritten needlessly: %v", f.writes)
	}
}

func TestStartMenuShortcutFollowsTheExe(t *testing.T) {
	e := newEnv(t)
	f := withShortcuts(t)
	must(t, e.sw.SyncStartMenu())
	f.exe = filepath.Join(filepath.Dir(f.exe), "elsewhere", "Swapr.exe")
	reloaded, err := newSwitcher(e.riotDir, e.sw.store.dir, fakeCipher{}, e.sys)
	must(t, err)
	must(t, reloaded.SyncStartMenu())
	if b, _ := os.ReadFile(f.lnk()); string(b) != f.exe {
		t.Fatalf("shortcut not moved: %q", b)
	}
	// Deleted by hand while the option is on: put back at the next start.
	must(t, os.Remove(f.lnk()))
	must(t, reloaded.SyncStartMenu())
	if _, err := os.Stat(f.lnk()); err != nil {
		t.Fatal("shortcut not recreated")
	}
}

func TestStartMenuShortcutCanBeTurnedOff(t *testing.T) {
	e := newEnv(t)
	f := withShortcuts(t)
	must(t, e.sw.SyncStartMenu())
	must(t, e.sw.SetStartMenu(false))
	if _, err := os.Stat(f.lnk()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("turning the option off must delete the shortcut")
	}
	reloaded, err := newSwitcher(e.riotDir, e.sw.store.dir, fakeCipher{}, e.sys)
	must(t, err)
	if reloaded.StartMenuEnabled() {
		t.Fatal("choice not saved")
	}
	n := len(f.writes)
	must(t, reloaded.SyncStartMenu())
	if len(f.writes) != n {
		t.Fatal("shortcut written although the option is off")
	}
	// Off twice: no error when there is nothing to delete.
	must(t, reloaded.SetStartMenu(false))
	must(t, reloaded.SetStartMenu(true))
	if b, _ := os.ReadFile(f.lnk()); string(b) != f.exe {
		t.Fatal("turning the option back on must recreate the shortcut")
	}
}

func TestStartMenuShortcutSkipsTempFolder(t *testing.T) {
	e := newEnv(t)
	f := withShortcuts(t)
	f.exe = filepath.Join(tempDir(), "Temp1_Swapr.zip", "Swapr.exe") // opened from inside the .zip
	if err := e.sw.SyncStartMenu(); !errors.Is(err, errFromTemp) {
		t.Fatalf("expected errFromTemp, got %v", err)
	}
	if len(f.writes) != 0 {
		t.Fatal("no shortcut must point into the temp folder")
	}
}

func TestInTempDir(t *testing.T) {
	withShortcuts(t)
	tmp := tempDir()
	for _, c := range []struct {
		exe  string
		want bool
	}{
		{filepath.Join(tmp, "x", "Swapr.exe"), true},
		{filepath.Join(tmp, "Swapr.exe"), true},
		{tmp, false},
		{filepath.Join(filepath.Dir(tmp), "Temporary", "Swapr.exe"), false},
		{filepath.Join(filepath.Dir(tmp), "Apps", "Swapr.exe"), false},
	} {
		if got := inTempDir(c.exe); got != c.want {
			t.Errorf("inTempDir(%q) = %v, want %v", c.exe, got, c.want)
		}
	}
}

func TestStartMenuSettingEndpoint(t *testing.T) {
	e, _, base, c := startUI(t)
	f := withShortcuts(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()

	if code, r := postJSON(t, c, base, "/api/settings", `{"startMenu":true}`, nil); code != http.StatusOK || r.Error != "" || r.Warning != "" {
		t.Fatalf("on: %d %+v", code, r)
	}
	if _, err := os.Stat(f.lnk()); err != nil {
		t.Fatal("shortcut not created")
	}
	if code, r := postJSON(t, c, base, "/api/settings", `{"startMenu":false}`, nil); code != http.StatusOK || r.Error != "" {
		t.Fatalf("off: %d %+v", code, r)
	}
	if e.sw.StartMenuEnabled() {
		t.Fatal("setting not applied")
	}

	// From inside the .zip: saved, with a warning instead of an error.
	f.exe = filepath.Join(tempDir(), "Temp1_Swapr.zip", "Swapr.exe")
	if code, r := postJSON(t, c, base, "/api/settings", `{"startMenu":true}`, nil); code != http.StatusOK || r.Warning == "" {
		t.Fatalf("temp: %d %+v", code, r)
	}
	if !e.sw.StartMenuEnabled() {
		t.Fatal("choice must be kept for the next start")
	}
}
