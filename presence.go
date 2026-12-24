package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// What accounts are doing, from the Riot Client's presence list.
//
// The Riot Client on this PC keeps, for the account signed in, the live state
// of that account and of its friends (online, in the menus, in a match…). It
// is read on this PC only, from the client's local API, the same list the
// rank and level already come from (valorant.go). Swapr uses it to show:
//   - what the signed-in account is doing;
//   - that one of your saved accounts is in use on another device, as long
//     as it is a friend of the account signed in here (Riot only shows the
//     state of friends). Switching to it would sign that person out, so
//     Swapr asks first.

// Activity: what an account is doing.
type Activity struct {
	Game  string `json:"game"`            // "valorant", "league" or "" (Riot Client only)
	State string `json:"state"`           // "menu", "queue", "pregame", "ingame", "range" or "online"
	Queue string `json:"queue,omitempty"` // VALORANT mode: "competitive", "unrated", "custom"…
}

// playing: in a match or picking agents/champions.
func (a Activity) playing() bool { return a.State == "ingame" || a.State == "pregame" }

// busier: how much is going on, to keep the most telling presence of an
// account signed in to several products at once.
func (a Activity) busier() int {
	rank := map[string]int{"online": 0, "menu": 1, "range": 2, "queue": 3, "pregame": 4, "ingame": 5}[a.State]
	if a.Game != "" {
		rank += 10 // a game says more than the Riot Client alone
	}
	return rank
}

var queuePattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func queryPresences(riotDir string) (map[string]Activity, error) {
	body, err := localRequest(riotDir, http.MethodGet, "/chat/v4/presences")
	if err != nil {
		return nil, err
	}
	return presencesFromJSON(body)
}

// presencesFromJSON: each account's activity, by player ID. Accounts that
// are offline, or only on Riot's phone app, are left out.
func presencesFromJSON(body []byte) (map[string]Activity, error) {
	var resp struct {
		Presences []struct {
			PUUID   string `json:"puuid"`
			Product string `json:"product"`
			State   string `json:"state"`
			Private string `json:"private"`
		} `json:"presences"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	out := map[string]Activity{}
	for _, p := range resp.Presences {
		if p.PUUID == "" || p.State == "offline" || p.State == "mobile" {
			continue
		}
		var act Activity
		switch p.Product {
		case "valorant":
			act = valorantActivity(decodePrivate(p.Private))
		case "league_of_legends":
			act = lolActivity(decodePrivate(p.Private))
		default: // the Riot Client itself, or another Riot game
			act = Activity{State: "online"}
		}
		if old, ok := out[p.PUUID]; !ok || act.busier() > old.busier() {
			out[p.PUUID] = act
		}
	}
	return out, nil
}

// decodePrivate: a presence's game details (base64 JSON), or nil.
func decodePrivate(s string) any {
	if s == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
	}
	if err != nil {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return v
}

func valorantActivity(v any) Activity {
	act := Activity{Game: "valorant", State: "online"}
	if v == nil {
		return act
	}
	loop := strings.ToUpper(findString(v, 0, "sessionLoopState"))
	party := strings.ToUpper(findString(v, 0, "partyState"))
	flow := strings.ToLower(findString(v, 0, "provisioningFlow"))
	queue := strings.ToLower(findString(v, 0, "queueId"))
	if !queuePattern.MatchString(queue) {
		queue = ""
	}
	switch loop {
	case "INGAME":
		act.State = "ingame"
		if flow == "shootingrange" {
			act.State, queue = "range", ""
		} else if flow == "customgame" {
			queue = "custom"
		}
	case "PREGAME":
		act.State = "pregame"
		if flow == "customgame" {
			queue = "custom"
		}
	case "MENUS":
		act.State = "menu"
		if strings.Contains(party, "MATCHMAKING") {
			act.State = "queue"
		} else {
			queue = ""
		}
	default:
		queue = ""
	}
	act.Queue = queue
	return act
}

func lolActivity(v any) Activity {
	act := Activity{Game: "league", State: "online"}
	if v == nil {
		return act
	}
	switch status := strings.ToLower(findString(v, 0, "gameStatus")); {
	case status == "ingame":
		act.State = "ingame"
	case status == "championselect":
		act.State = "pregame"
	case status == "inqueue":
		act.State = "queue"
	case status != "":
		act.State = "menu"
	}
	return act
}

// How long an account that was just signed out on this PC is not reported
// as "in use elsewhere": its presence can linger for a moment.
const justLeft = 3 * time.Minute

// elsewhere: what a saved account is doing on another device, if anything.
// curPUUID is the account signed in here. s.mu is held.
func (s *Switcher) elsewhere(a Account, curPUUID string) *Activity {
	if a.PUUID == "" || a.PUUID == curPUUID || s.pres == nil {
		return nil
	}
	if t, ok := s.leftAt[a.PUUID]; ok && time.Since(t) < justLeft {
		return nil
	}
	act, ok := s.pres[a.PUUID]
	if !ok {
		return nil
	}
	return &act
}

// noteLeft remembers that an account was just signed out on this PC (it is
// being switched away from). s.mu is held.
func (s *Switcher) noteLeft(puuid string) {
	if puuid == "" {
		return
	}
	if s.leftAt == nil {
		s.leftAt = map[string]time.Time{}
	}
	s.leftAt[puuid] = time.Now()
}

// ElsewhereError: the account asked is in use on another device; switching
// would sign that person out. The window (or the taskbar menu) asks first.
type ElsewhereError struct {
	Name     string
	Activity Activity
}

func (e *ElsewhereError) Error() string {
	if e.Activity.playing() {
		return fmt.Sprintf(L("« %s » est en partie ailleurs : quelqu'un joue sur ce compte en ce moment, sur un autre appareil. Si tu changes, il sera déconnecté.",
			"“%s” is in a match elsewhere: someone is playing on this account right now, on another device. If you switch, they will be signed out."), e.Name)
	}
	return fmt.Sprintf(L("« %s » est en ligne ailleurs : quelqu'un utilise ce compte en ce moment, sur un autre appareil. Si tu changes, il sera déconnecté.",
		"“%s” is online elsewhere: someone is using this account right now, on another device. If you switch, they will be signed out."), e.Name)
}

// InUseElsewhere returns an ElsewhereError if the account is in use on
// another device (as far as the friends list tells), nil otherwise.
func (s *Switcher) InUseElsewhere(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.store.indexByID(id)
	if i < 0 {
		return nil
	}
	a := s.store.data.Accounts[i]
	if act := s.elsewhere(a, s.presSelf); act != nil {
		return &ElsewhereError{Name: a.Name, Activity: *act}
	}
	return nil
}
