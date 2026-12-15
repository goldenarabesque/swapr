package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

type fakeJumpList struct {
	writes   int
	exe      string
	category string
	items    []jumpItem
}

// withJumpList replaces the Windows part of the jump list.
func withJumpList(t *testing.T) *fakeJumpList {
	t.Helper()
	f := &fakeJumpList{}
	prev := writeJumpList
	writeJumpList = func(exe, category string, items []jumpItem) error {
		f.writes++
		f.exe, f.category, f.items = exe, category, append([]jumpItem(nil), items...)
		return nil
	}
	t.Cleanup(func() { writeJumpList = prev })
	return f
}

// twoAccounts saves "Alpha#EUW" and "Bravo" (B is the one signed in).
func twoAccounts(t *testing.T, e *env) (Account, Account) {
	t.Helper()
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	_, err = e.sw.AddNew(false)
	must(t, err)
	e.login("bbbb-2222-bbbb", "B1", "Bravo#EUW", true)
	_, err = e.sw.SaveCurrent("Bravo", false)
	must(t, err)
	return e.accountByName("Alpha#EUW"), e.accountByName("Bravo")
}

func TestSwitchArg(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"--startup"}, ""},
		{[]string{"--switch", "3f2a9c01d4e5b678"}, "3f2a9c01d4e5b678"},
		{[]string{"--switch=3f2a9c01d4e5b678"}, "3f2a9c01d4e5b678"},
		{[]string{"--startup", "--switch", "abc_DEF-1"}, "abc_DEF-1"},
		{[]string{"--switch"}, ""},
		{[]string{"--switch", `..\..\x`}, ""},
		{[]string{"--switch", "a b"}, ""},
	} {
		if got := switchArg(c.args); got != c.want {
			t.Errorf("switchArg(%q) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestJumpListListsTheAccounts(t *testing.T) {
	e := newEnv(t)
	s := withShortcuts(t)
	j := withJumpList(t)
	a, b := twoAccounts(t, e)

	must(t, e.sw.SyncJumpList())
	if j.writes != 1 || j.exe != s.exe || j.category == "" || len(j.items) != 2 {
		t.Fatalf("list: %+v", j)
	}
	if j.items[0].ID != a.ID || j.items[0].Title != "Alpha#EUW" || j.items[1].ID != b.ID || j.items[1].Title != "Bravo" {
		t.Fatalf("entries (sorted by name): %+v", j.items)
	}
	if !strings.Contains(j.items[1].Tip, "Bravo#EUW") || strings.Count(j.items[0].Tip, "Alpha#EUW") != 1 {
		t.Fatalf("tooltips: %q / %q", j.items[0].Tip, j.items[1].Tip)
	}

	// Nothing changed: the list is not rewritten.
	must(t, e.sw.SyncJumpList())
	if j.writes != 1 {
		t.Fatal("an unchanged list must not be rewritten")
	}
	// Renamed: rewritten.
	must(t, e.sw.Rename(b.ID, "Smurf"))
	must(t, e.sw.SyncJumpList())
	if j.writes != 2 || j.items[1].Title != "Smurf" {
		t.Fatalf("after renaming: %d %+v", j.writes, j.items)
	}
	// Deleted: gone from the list.
	must(t, e.sw.Delete(a.ID))
	must(t, e.sw.SyncJumpList())
	if len(j.items) != 1 || j.items[0].ID != b.ID {
		t.Fatalf("after deleting: %+v", j.items)
	}
	// From inside the .zip: left alone.
	s.exe = filepath.Join(tempDir(), "Temp1_Swapr.zip", "Swapr.exe")
	if err := e.sw.SyncJumpList(); err != errFromTemp || j.writes != 3 {
		t.Fatalf("temp folder: %v, %d writes", err, j.writes)
	}
}

func TestJumpListUsesThePlayerCard(t *testing.T) {
	e := newEnv(t)
	withShortcuts(t)
	j := withJumpList(t)
	a, _ := twoAccounts(t, e)

	must(t, e.sw.SyncJumpList())
	if j.items[0].Icon != "" {
		t.Fatal("no card image yet: Swapr's own icon")
	}
	// The card image arrives: the entry gets its own icon.
	const card = "0d0d0d0d-0000-4000-8000-00000000c001"
	e.sw.mu.Lock()
	e.sw.store.data.Accounts[e.sw.store.indexByID(a.ID)].CardID = card
	e.sw.mu.Unlock()
	p, _ := e.sw.store.cardPath(card, "small")
	must(t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(t, os.WriteFile(p, testPNG(t, 128, color.NRGBA{200, 40, 60, 255}), 0o644))
	must(t, e.sw.SyncJumpList())
	if j.writes != 2 || !strings.HasSuffix(j.items[0].Icon, card+"-small.ico") {
		t.Fatalf("icon: %d %q", j.writes, j.items[0].Icon)
	}
	if b, err := os.ReadFile(j.items[0].Icon); err != nil || len(b) < 6 || binary.LittleEndian.Uint16(b[2:]) != 1 {
		t.Fatalf("not an .ico: %v", err)
	}
}

func testPNG(t *testing.T, side int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	must(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func TestIconFile(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(testPNG(t, 128, color.NRGBA{200, 40, 60, 255})))
	must(t, err)
	ico := encodeICO(img, iconSizes)
	le := binary.LittleEndian
	if le.Uint16(ico[0:]) != 0 || le.Uint16(ico[2:]) != 1 || int(le.Uint16(ico[4:])) != len(iconSizes) {
		t.Fatalf("header: % x", ico[:6])
	}
	for i, n := range iconSizes {
		e := ico[6+16*i:]
		size, off := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
		if int(e[0]) != n || int(e[1]) != n || le.Uint16(e[6:]) != 32 || off+size > len(ico) {
			t.Fatalf("entry %d: % x", i, e[:16])
		}
		bmp := ico[off : off+size]
		if le.Uint32(bmp[0:]) != 40 || int(int32(le.Uint32(bmp[4:]))) != n || int(int32(le.Uint32(bmp[8:]))) != 2*n {
			t.Fatalf("bitmap header %d", n)
		}
		pixel := func(x, y int) []byte { // rows are stored bottom first
			i := 40 + ((n-1-y)*n+x)*4
			return bmp[i : i+4]
		}
		if c := pixel(n/2, n/2); c[0] != 60 || c[1] != 40 || c[2] != 200 || c[3] != 255 {
			t.Fatalf("%d px: centre %v", n, c)
		}
		if c := pixel(0, 0); c[3] != 0 {
			t.Fatalf("%d px: corner should be transparent, got %v", n, c)
		}
		if c := pixel(n/2, 0); c[3] != 255 {
			t.Fatalf("%d px: edge middle should be opaque, got %v", n, c)
		}
		mask := bmp[40+n*n*4:]
		row := (n + 31) / 32 * 4
		if len(mask) != row*n || mask[(n-1)*row]&0x80 == 0 {
			t.Fatalf("%d px: AND mask", n)
		}
	}
}

func TestJumpSwitchGoesThroughTheAPI(t *testing.T) {
	e, _, base, _ := startUI(t)
	a, b := twoAccounts(t, e)
	addr := base + "/auth?t=jeton-secret"
	var asked []string
	var told []string
	ask := func(answer bool) func(string) bool {
		return func(q string) bool { asked = append(asked, q); return answer }
	}
	tell := func(text string, isErr bool) { told = append(told, text) }

	// B is signed in and a game is open: asked first; "No" changes nothing.
	e.sys.procs["valorant-win64-shipping.exe"] = true
	jumpSwitch(addr, a.ID, ask(false), tell)
	if len(asked) != 1 || !strings.Contains(asked[0], "VALORANT") || e.sw.CurrentID() != b.ID || len(told) != 0 {
		t.Fatalf("game open, refused: asked %q, told %q, current %q", asked, told, e.sw.CurrentID())
	}
	// "Yes": the game is closed and the switch happens.
	jumpSwitch(addr, a.ID, ask(true), tell)
	if e.sw.CurrentID() != a.ID || e.sys.procs["valorant-win64-shipping.exe"] || len(asked) != 2 || len(told) != 0 {
		t.Fatalf("game open, accepted: current %q, asked %q, told %q", e.sw.CurrentID(), asked, told)
	}
	// No game: switches straight away, nothing shown.
	e.sys.hasIdent = false
	jumpSwitch(addr, b.ID, ask(true), tell)
	if e.sw.CurrentID() != b.ID || len(asked) != 2 || len(told) != 0 {
		t.Fatalf("plain switch: current %q, asked %q, told %q", e.sw.CurrentID(), asked, told)
	}

	// Unknown account, wrong token, nobody listening: an error, nothing else.
	jumpSwitch(addr, "0000000000000000", ask(true), tell)
	jumpSwitch(base+"/auth?t=faux", a.ID, ask(true), tell)
	jumpSwitch("http://127.0.0.1:1/auth?t=x", a.ID, ask(true), tell)
	if len(told) != 3 || e.sw.CurrentID() != b.ID {
		t.Fatalf("errors: %q, current %q", told, e.sw.CurrentID())
	}
}

func TestInstanceURL(t *testing.T) {
	dir := t.TempDir()
	if instanceURL(dir) != "" {
		t.Fatal("no file: no address")
	}
	must(t, os.WriteFile(filepath.Join(dir, "instance.txt"), []byte("http://127.0.0.1:4242/auth?t=abc\n"), 0o600))
	if got := instanceURL(dir); got != "http://127.0.0.1:4242/auth?t=abc" {
		t.Fatalf("got %q", got)
	}
	must(t, os.WriteFile(filepath.Join(dir, "instance.txt"), []byte("http://example.com/auth?t=abc"), 0o600))
	if instanceURL(dir) != "" {
		t.Fatal("only 127.0.0.1 is accepted")
	}
}

func TestChangesRefreshTheJumpList(t *testing.T) {
	e, u, base, c := startUI(t)
	lang := appLang
	t.Cleanup(func() { appLang = lang })
	var calls atomic.Int32
	u.OnChange = func() { calls.Add(1) }
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	if code, r := postJSON(t, c, base, "/api/save", `{"name":""}`, nil); code != http.StatusOK {
		t.Fatalf("save: %d %+v", code, r)
	}
	a := e.accountByName("Alpha#EUW")
	if code, r := postJSON(t, c, base, "/api/rename", `{"id":"`+a.ID+`","name":"Main"}`, nil); code != http.StatusOK {
		t.Fatalf("rename: %d %+v", code, r)
	}
	if code, r := postJSON(t, c, base, "/api/language", `{"lang":"en"}`, nil); code != http.StatusOK {
		t.Fatalf("language: %d %+v", code, r)
	}
	if n := calls.Load(); n != 3 {
		t.Fatalf("OnChange called %d times, want 3", n)
	}
}
