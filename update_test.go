package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// withRelease replaces the GitHub lookup for the duration of a test.
func withRelease(t *testing.T, tag string, err error) *int {
	t.Helper()
	calls := 0
	prev := fetchLatestRelease
	fetchLatestRelease = func() (UpdateInfo, error) {
		calls++
		if err != nil {
			return UpdateInfo{}, err
		}
		return checkRelease(tag, releasesPage+"tag/"+tag)
	}
	t.Cleanup(func() { fetchLatestRelease = prev })
	return &calls
}

func withVersion(t *testing.T, v string) {
	t.Helper()
	prev := version
	version = v
	t.Cleanup(func() { version = prev })
}

func TestNewerThan(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v1.0.4", "v1.0.3", true},
		{"v1.1.0", "v1.0.9", true},
		{"v2.0.0", "v1.9.9", true},
		{"v1.0.10", "v1.0.9", true},
		{"v1.0.3", "v1.0.3", false},
		{"v1.0.2", "v1.0.3", false},
		{"v1.0.4", "dev", false},
		{"garbage", "v1.0.0", false},
		{"v1.0.4-rc1", "v1.0.3", true},
	}
	for _, c := range cases {
		if got := newerThan(c.a, c.b); got != c.want {
			t.Errorf("newerThan(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestCheckReleaseRejectsForeignAddresses(t *testing.T) {
	for _, bad := range []string{
		"https://evil.example/releases/tag/v1.0.4",
		"http://github.com/goldenarabesque/swapr/releases/tag/v1.0.4",
		"https://github.com/someone-else/swapr/releases/tag/v1.0.4",
		releasesPage + "tag/v1.0.4\"><script>",
	} {
		if _, err := checkRelease("v1.0.4", bad); err == nil {
			t.Errorf("address wrongly accepted: %s", bad)
		}
	}
	if _, err := checkRelease("latest", releasesPage+"tag/latest"); err == nil {
		t.Error("non-version tag wrongly accepted")
	}
}

func TestUpdateCheckIsOffByDefault(t *testing.T) {
	e := newEnv(t)
	calls := withRelease(t, "v9.9.9", nil)
	if e.sw.UpdateCheckEnabled() {
		t.Fatal("update check must be off by default")
	}
	e.sw.StartupUpdateCheck()
	if *calls != 0 {
		t.Fatal("GitHub was contacted although the option is off")
	}
	if st := e.sw.Status(); st.UpdateCheck || st.Update != nil {
		t.Fatalf("unexpected update state: %+v %+v", st.UpdateCheck, st.Update)
	}
}

func TestCheckForUpdateFindsNewerRelease(t *testing.T) {
	e := newEnv(t)
	withVersion(t, "v1.0.3")
	withRelease(t, "v1.0.4", nil)
	info, newer, err := e.sw.CheckForUpdate()
	if err != nil || !newer || info.Version != "v1.0.4" {
		t.Fatalf("got %+v newer=%v err=%v", info, newer, err)
	}
	st := e.sw.Status()
	if st.Update == nil || st.Update.Version != "v1.0.4" {
		t.Fatalf("newer release not shown: %+v", st.Update)
	}
	must(t, e.sw.OpenUpdate())
	if len(e.sys.opened) != 1 || e.sys.opened[0] != releasesPage+"tag/v1.0.4" {
		t.Fatalf("opened: %v", e.sys.opened)
	}
}

func TestCheckForUpdateUpToDate(t *testing.T) {
	e := newEnv(t)
	withVersion(t, "v1.0.4")
	withRelease(t, "v1.0.4", nil)
	if _, newer, err := e.sw.CheckForUpdate(); err != nil || newer {
		t.Fatalf("newer=%v err=%v", newer, err)
	}
	if e.sw.Status().Update != nil {
		t.Fatal("no update should be shown when up to date")
	}
	if err := e.sw.OpenUpdate(); err == nil {
		t.Fatal("expected an error: nothing to open")
	}
	if len(e.sys.opened) != 0 {
		t.Fatalf("nothing should be opened: %v", e.sys.opened)
	}
}

func TestUpdateCheckSettingIsSaved(t *testing.T) {
	e := newEnv(t)
	withVersion(t, "v1.0.3")
	withRelease(t, "v1.0.4", nil)
	must(t, e.sw.SetUpdateCheck(true))
	reloaded, err := newSwitcher(e.riotDir, e.sw.store.dir, fakeCipher{}, e.sys)
	must(t, err)
	if !reloaded.UpdateCheckEnabled() {
		t.Fatal("setting not persisted")
	}
	_, _, _ = e.sw.CheckForUpdate()
	must(t, e.sw.SetUpdateCheck(false))
	if st := e.sw.Status(); st.UpdateCheck || st.Update != nil {
		t.Fatal("turning the option off must hide the update")
	}
}

func TestUpdateEndpoints(t *testing.T) {
	e, _, base, c := startUI(t)
	withVersion(t, "v1.0.3")
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()

	if code, r := postJSON(t, c, base, "/api/settings", `{"updateCheck":true}`, nil); code != http.StatusOK || r.Error != "" {
		t.Fatalf("settings: %d %+v", code, r)
	}
	if !e.sw.UpdateCheckEnabled() {
		t.Fatal("setting not applied")
	}

	withRelease(t, "v1.0.4", nil)
	if code, r := postJSON(t, c, base, "/api/update-check", `{}`, nil); code != http.StatusOK || !r.OK {
		t.Fatalf("update-check: %d %+v", code, r)
	}
	if code, r := postJSON(t, c, base, "/api/open-update", `{}`, nil); code != http.StatusOK || !r.OK {
		t.Fatalf("open-update: %d %+v", code, r)
	}

	withRelease(t, "", errors.New("offline"))
	if code, r := postJSON(t, c, base, "/api/update-check", `{}`, nil); code != http.StatusBadGateway || r.Error == "" {
		t.Fatalf("offline: %d %+v", code, r)
	}

	// Still protected like every other action.
	if code, _ := postJSON(t, c, base, "/api/update-check", `{}`, map[string]string{"X-Swapr": ""}); code == http.StatusOK {
		t.Fatal("update-check accepted without the custom header")
	}
}

func TestNotesDeVersion(t *testing.T) {
	if got := releaseNotes("  ## What's new\r\n\r\n- One\r\n- Two  "); got != "## What's new\n\n- One\n- Two" {
		t.Fatalf("%q", got)
	}
	long := strings.Repeat("é", 9000)
	if got := []rune(releaseNotes(long)); len(got) != 8001 || got[8000] != '…' {
		t.Fatalf("notes trop longues : %d caractères", len(got))
	}
}
