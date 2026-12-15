package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// Taskbar jump list.
//
// Pin Swapr to the taskbar, then right-click its icon: your accounts are
// listed there, each with its player card, and clicking one switches to it
// without opening the window. Each entry starts Swapr.exe with
// "--switch <account id>" (see jumpswitch.go). Swapr rewrites the list at
// startup and whenever your accounts change.

const (
	switchFlag  = "--switch"
	startupFlag = "--startup"
)

// jumpItem is one account in the jump list.
type jumpItem struct {
	ID    string
	Title string // account name
	Tip   string // tooltip
	Icon  string // .ico made from the player card; "" = Swapr's own icon
}

// writeJumpList replaces Swapr's jump list (jumplist_windows.go:
// ICustomDestinationList). Swapped out by the tests and the dev harness.
var writeJumpList = createJumpList

type jumpState struct {
	mu   sync.Mutex
	last string // what was written last, so an unchanged list is not rewritten
}

var accountIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// switchArg returns the account ID passed with --switch, or "".
func switchArg(args []string) string {
	for i, a := range args {
		v, ok := strings.CutPrefix(a, switchFlag+"=")
		if !ok && a == switchFlag && i+1 < len(args) {
			v, ok = args[i+1], true
		}
		if ok {
			if accountIDPattern.MatchString(v) {
				return v
			}
			return ""
		}
	}
	return ""
}

// currentExe: this .exe, symlinks resolved (WinGet starts it through one).
func currentExe() (string, error) {
	exe, err := executablePath()
	if err != nil {
		return "", err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return exe, nil
}

func (s *Switcher) jumpItems() []jumpItem {
	s.mu.Lock()
	accounts := s.sortedAccounts()
	s.mu.Unlock()
	items := make([]jumpItem, 0, len(accounts))
	for _, a := range accounts {
		tip := fmt.Sprintf(L("Basculer sur « %s »", "Switch to “%s”"), a.Name)
		if r := riotIDOf(a); r != "" && r != a.Name {
			tip += " · " + r
		}
		items = append(items, jumpItem{ID: a.ID, Title: a.Name, Tip: tip, Icon: s.accountIcon(a.CardID)})
	}
	return items
}

// accountIcon returns the .ico made from the account's player card, creating
// it the first time. "" when the card image isn't downloaded (yet).
func (s *Switcher) accountIcon(cardID string) string {
	if cardID == "" {
		return ""
	}
	src, ok := s.CardImage(cardID, "small")
	if !ok {
		return ""
	}
	ico := strings.TrimSuffix(src, ".png") + ".ico"
	if fileExists(ico) {
		return ico
	}
	if err := writeAccountIcon(src, ico); err != nil {
		return ""
	}
	return ico
}

// SyncJumpList writes the jump list if the accounts (or the .exe's place,
// or the language) changed since the last time.
func (s *Switcher) SyncJumpList() error {
	exe, err := currentExe()
	if err != nil {
		return err
	}
	if inTempDir(exe) {
		return errFromTemp // the entries would point to a folder about to disappear
	}
	category := L("Comptes", "Accounts")
	items := s.jumpItems()
	var sig strings.Builder
	fmt.Fprintf(&sig, "%s\x00%s", exe, category)
	for _, it := range items {
		fmt.Fprintf(&sig, "\x00%s\x01%s\x01%s\x01%s", it.ID, it.Title, it.Tip, it.Icon)
	}

	s.jump.mu.Lock()
	defer s.jump.mu.Unlock()
	if sig.String() == s.jump.last {
		return nil
	}
	if err := writeJumpList(exe, category, items); err != nil {
		return err
	}
	s.jump.last = sig.String()
	return nil
}
