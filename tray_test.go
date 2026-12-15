package main

import (
	"bufio"
	"context"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
)

func TestTrayAccounts(t *testing.T) {
	e := newEnv(t)
	a, b := twoAccounts(t, e)
	const card = "0d0d0d0d-0000-4000-8000-00000000c002"
	e.sw.mu.Lock()
	e.sw.store.data.Accounts[e.sw.store.indexByID(b.ID)].CardID = card
	e.sw.mu.Unlock()
	p, _ := e.sw.store.cardPath(card, "small")
	must(t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(t, os.WriteFile(p, testPNG(t, 128, color.NRGBA{200, 40, 60, 255}), 0o644))

	var cards trayCards
	got := e.sw.trayAccounts(&cards, 16)
	if len(got) != 2 || got[0].ID != a.ID || got[1].ID != b.ID {
		t.Fatalf("accounts: %+v", got)
	}
	if got[0].Current || !got[1].Current {
		t.Fatal("Bravo (signed in last) should be the ticked one")
	}
	if got[0].Pixels != nil || len(got[1].Pixels) != 16*16*4 {
		t.Fatal("only Bravo has a player card")
	}
	// Premultiplied: the centre is opaque (unchanged), a corner is fully transparent.
	px := got[1].Pixels
	if c := px[(8*16+8)*4:][:4]; c[0] != 60 || c[1] != 40 || c[2] != 200 || c[3] != 255 {
		t.Fatalf("centre %v", c)
	}
	if c := px[:4]; c[0] != 0 || c[1] != 0 || c[2] != 0 || c[3] != 0 {
		t.Fatalf("corner %v", c)
	}
	if tip := trayTip(got); tip != "Swapr · Bravo" {
		t.Fatalf("tooltip %q", tip)
	}
}

func TestTrayTipAndLabels(t *testing.T) {
	if trayTip(nil) != "Swapr" {
		t.Fatal("no account: just Swapr")
	}
	long := trayTip([]trayAccount{{Name: strings.Repeat("é", 200), Current: true}})
	if n := len(utf16.Encode([]rune(long))); n > 127 || !strings.HasSuffix(long, "…") {
		t.Fatalf("tooltip too long (%d) or not cut: %q", n, long)
	}
	if got := truncateUTF16("ab😀cd", 4); got != "ab…" {
		t.Fatalf("cut inside an emoji: %q", got)
	}
	if menuLabel("Tom & Jerry") != "Tom && Jerry" {
		t.Fatal("& must be doubled in menus")
	}
}

func TestTrayHintOnce(t *testing.T) {
	e := newEnv(t)
	if !e.sw.TakeTrayHint() {
		t.Fatal("first time: the notice is due")
	}
	if e.sw.TakeTrayHint() {
		t.Fatal("only once")
	}
	st, err := openStore(e.sw.store.dir, fakeCipher{})
	must(t, err)
	if !st.data.TrayHintShown {
		t.Fatal("must be remembered after a restart")
	}
}

func TestShowEndpoint(t *testing.T) {
	_, u, base, c := startUI(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()
	if code, _ := postJSON(t, c, base, "/api/show", `{}`, nil); code != http.StatusNotImplemented {
		t.Fatalf("no window handler: %d", code)
	}
	shown := make(chan bool, 1)
	u.OnShow = func() { shown <- true }
	if err := postShow(base + "/auth?t=jeton-secret"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-shown:
	case <-time.After(2 * time.Second):
		t.Fatal("OnShow not called")
	}
	if postShow(base+"/auth?t=faux") == nil {
		t.Fatal("wrong token must be refused")
	}
}

// openStream simulates a window: it holds the event stream open until cancel.
func openStream(t *testing.T, c *http.Client, base string) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/events", nil)
	resp, err := (&http.Client{Jar: c.Jar}).Do(req)
	must(t, err)
	return func() { cancel(); resp.Body.Close() }
}

func TestWatchClosedEveryTime(t *testing.T) {
	_, u, base, c := startUI(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()

	var closes atomic.Int32
	go u.WatchClosed(300*time.Millisecond, func() { closes.Add(1) })
	if u.WaitOpened(300 * time.Millisecond) {
		t.Fatal("no window yet")
	}
	waitFor := func(n int32) {
		t.Helper()
		for start := time.Now(); closes.Load() != n; time.Sleep(50 * time.Millisecond) {
			if time.Since(start) > 3*time.Second {
				t.Fatalf("%d closes seen, want %d", closes.Load(), n)
			}
		}
	}
	for i := int32(1); i <= 2; i++ { // the window opens and closes twice
		stop := openStream(t, c, base)
		if !u.WaitOpened(2 * time.Second) {
			t.Fatal("window not seen")
		}
		time.Sleep(500 * time.Millisecond)
		if closes.Load() != i-1 {
			t.Fatal("closed while still open")
		}
		stop()
		waitFor(i)
	}
}

func TestShowSettingsReachesTheWindow(t *testing.T) {
	_, u, base, c := startUI(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()

	// Asked while no window is open: the next window gets it.
	u.ShowSettings()
	events := func() (<-chan string, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/events", nil)
		r, err := (&http.Client{Jar: c.Jar}).Do(req)
		must(t, err)
		got := make(chan string, 8)
		go func() {
			sc := bufio.NewScanner(r.Body)
			for sc.Scan() {
				if name, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
					got <- name
				}
			}
		}()
		return got, func() { cancel(); r.Body.Close() }
	}
	expect := func(got <-chan string, want string) {
		t.Helper()
		select {
		case name := <-got:
			if name != want {
				t.Fatalf("event %q, want %q", name, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no %q event", want)
		}
	}
	got, stop := events()
	expect(got, "settings")

	// Asked while it is open: sent right away.
	u.ShowSettings()
	expect(got, "settings")
	stop()

	// Only once: a later window does not get it again.
	for u.Windows() > 0 {
		time.Sleep(50 * time.Millisecond)
	}
	got2, stop2 := events()
	defer stop2()
	u.broadcast("refresh", "")
	expect(got2, "refresh")
}
