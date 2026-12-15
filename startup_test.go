package main

import (
	"net/http"
	"path/filepath"
	"testing"
)

// fakeRun stands in for the Run registry value and its Task Manager state.
type fakeRun struct {
	cmd      string
	disabled bool
	writes   int
}

func withRunKey(t *testing.T) *fakeRun {
	t.Helper()
	f := &fakeRun{}
	pr, pw, pd := readRunEntry, writeRunEntry, removeRunEntry
	readRunEntry = func() (string, bool, error) { return f.cmd, f.disabled, nil }
	writeRunEntry = func(cmd string, enable bool) error {
		f.cmd, f.writes = cmd, f.writes+1
		if enable {
			f.disabled = false
		}
		return nil
	}
	removeRunEntry = func() error { f.cmd, f.disabled = "", false; return nil }
	t.Cleanup(func() { readRunEntry, writeRunEntry, removeRunEntry = pr, pw, pd })
	return f
}

func TestStartupIsOffByDefault(t *testing.T) {
	e := newEnv(t)
	withShortcuts(t)
	r := withRunKey(t)
	if e.sw.StartupEnabled() || e.sw.Status().Startup {
		t.Fatal("must be off by default")
	}
	must(t, e.sw.SyncStartup())
	if r.writes != 0 {
		t.Fatal("syncing must not turn it on")
	}
}

func TestStartupOnAndOff(t *testing.T) {
	e := newEnv(t)
	s := withShortcuts(t)
	r := withRunKey(t)

	must(t, e.sw.SetStartup(true))
	if want := `"` + s.exe + `" --startup`; r.cmd != want {
		t.Fatalf("command %q, want %q", r.cmd, want)
	}
	if !e.sw.StartupEnabled() || !e.sw.Status().Startup {
		t.Fatal("should be on")
	}

	// Turned off in Task Manager: shown as off; turning it on again in
	// Swapr turns it back on there too.
	r.disabled = true
	if e.sw.StartupEnabled() {
		t.Fatal("disabled in Task Manager: off")
	}
	must(t, e.sw.SetStartup(true))
	if r.disabled || !e.sw.StartupEnabled() {
		t.Fatal("should be on again")
	}

	must(t, e.sw.SetStartup(false))
	if r.cmd != "" || e.sw.StartupEnabled() {
		t.Fatal("should be off")
	}
}

func TestStartupFollowsTheExe(t *testing.T) {
	e := newEnv(t)
	s := withShortcuts(t)
	r := withRunKey(t)
	must(t, e.sw.SetStartup(true))
	r.disabled = true // turned off in Task Manager meanwhile

	// The .exe moved: the entry follows it, still turned off.
	s.exe = filepath.Join(filepath.Dir(s.exe), "Games", "Swapr.exe")
	must(t, e.sw.SyncStartup())
	if want := `"` + s.exe + `" --startup`; r.cmd != want || !r.disabled || r.writes != 2 {
		t.Fatalf("after moving: %+v", r)
	}
	must(t, e.sw.SyncStartup())
	if r.writes != 2 {
		t.Fatal("already right: not rewritten")
	}

	// A "Swapr" value Swapr didn't write is left alone.
	r.cmd = `C:\Tools\Swapr.exe`
	must(t, e.sw.SyncStartup())
	if r.cmd != `C:\Tools\Swapr.exe` {
		t.Fatal("someone else's value must not be touched")
	}
}

func TestStartupRefusesTempFolder(t *testing.T) {
	e := newEnv(t)
	s := withShortcuts(t)
	r := withRunKey(t)
	s.exe = filepath.Join(tempDir(), "Temp1_Swapr.zip", "Swapr.exe")
	if err := e.sw.SetStartup(true); err != errStartupFromTemp || r.cmd != "" {
		t.Fatalf("from the .zip: %v %+v", err, r)
	}
}

func TestStartupSettingEndpoint(t *testing.T) {
	e, _, base, c := startUI(t)
	withShortcuts(t)
	withRunKey(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()

	if code, r := postJSON(t, c, base, "/api/settings", `{"startup":true}`, nil); code != http.StatusOK || r.Error != "" {
		t.Fatalf("on: %d %+v", code, r)
	}
	if !e.sw.StartupEnabled() {
		t.Fatal("setting not applied")
	}
	if code, r := postJSON(t, c, base, "/api/settings", `{"startup":false}`, nil); code != http.StatusOK || r.Error != "" {
		t.Fatalf("off: %d %+v", code, r)
	}
	if e.sw.StartupEnabled() {
		t.Fatal("setting not applied")
	}
}
