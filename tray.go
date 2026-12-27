package main

import (
	"image/png"
	"os"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
)

// Notification area icon (next to the clock).
//
// While Swapr runs, its icon sits next to the clock. Right-click it for your
// accounts (each with its player card, the current one in bold): one click
// switches, like the taskbar jump list. Then Open Swapr, Settings and Quit.
// Closing the window keeps Swapr there; "Quit" really closes it. tray_windows.go draws it; this file
// prepares what it shows, so it can be tested anywhere.

// trayActions: what the icon's menu does.
type trayActions struct {
	Open     func()          // open the window, or bring it to the front
	Settings func()          // the same, on the settings
	Switch   func(id string) // switch to an account
}

// The menu's commands.
const (
	cmdOpen     = 1
	cmdQuit     = 2
	cmdSettings = 3
	cmdAccount  = 100 // + index of the account
)

type trayAccount struct {
	ID      string
	Name    string
	CardID  string
	Current bool
	Pixels  []byte // n×n premultiplied BGRA, top row first (menu bitmap); nil = none
}

// trayCards caches the menu pictures, by card ID and size (the standard
// menu's size, and the glass menu's at the screen's scale).
type trayCards struct {
	mu sync.Mutex
	px map[string][]byte
}

func (c *trayCards) get(s *Switcher, cardID string, n int) []byte {
	if cardID == "" || n <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.px == nil || len(c.px) > 256 {
		c.px = map[string][]byte{}
	}
	key := cardID + "/" + strconv.Itoa(n)
	if px, ok := c.px[key]; ok {
		return px
	}
	p, ok := s.CardImage(cardID, "small")
	if !ok {
		return nil // not downloaded yet: try again next time
	}
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		c.px[key] = nil
		return nil
	}
	px := premultiply(roundedThumb(img, n))
	c.px[key] = px
	return px
}

func premultiply(bgra []byte) []byte {
	for i := 0; i+3 < len(bgra); i += 4 {
		a := uint32(bgra[i+3])
		for k := 0; k < 3; k++ {
			bgra[i+k] = uint8((uint32(bgra[i+k])*a + 127) / 255)
		}
	}
	return bgra
}

// trayAccounts lists the accounts for the menu, pictures n px wide.
func (s *Switcher) trayAccounts(cards *trayCards, n int) []trayAccount {
	accounts := s.Accounts()
	current := s.CurrentID()
	out := make([]trayAccount, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, trayAccount{ID: a.ID, Name: a.Name, CardID: a.CardID, Current: a.ID == current, Pixels: cards.get(s, a.CardID, n)})
	}
	return out
}

// trayTip is the icon's tooltip: "Swapr", then the account in use.
func trayTip(accounts []trayAccount) string {
	tip := "Swapr"
	for _, a := range accounts {
		if a.Current {
			tip += " · " + a.Name
		}
	}
	return truncateUTF16(tip, 127)
}

// menuLabel escapes "&" (Windows menus would underline the next letter).
func menuLabel(name string) string { return strings.ReplaceAll(name, "&", "&&") }

// truncateUTF16 cuts s to at most n UTF-16 units, on a character boundary.
func truncateUTF16(s string, n int) string {
	if len(utf16.Encode([]rune(s))) <= n {
		return s
	}
	units := 0
	for i, r := range s {
		w := 1
		if r >= 0x10000 {
			w = 2
		}
		if units+w > n-1 {
			return s[:i] + "…"
		}
		units += w
	}
	return s
}

// CloseQuits: closing the window quits Swapr ("When I close the window" in
// Settings) instead of leaving it next to the clock.
func (s *Switcher) CloseQuits() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.data.CloseQuits
}

// SetCloseQuits saves that choice.
func (s *Switcher) SetCloseQuits(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store.data.CloseQuits = on
	return s.store.save()
}

// TakeTrayHint reports whether the "Swapr is still near the clock" notice
// is due, and records it: it is shown once, the first time the window closes
// (never when closing the window quits Swapr).
func (s *Switcher) TakeTrayHint() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store.data.TrayHintShown || s.store.data.CloseQuits {
		return false
	}
	s.store.data.TrayHintShown = true
	_ = s.store.save()
	return true
}
