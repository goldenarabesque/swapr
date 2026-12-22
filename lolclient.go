package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// An account's League of Legends profile: level, profile icon and rank.
//
// Read on your PC, from the League of Legends client's local API
// (127.0.0.1, described by the "lockfile" in the game's folder) while the
// client is open, the same way VALORANT info comes from the Riot Client.
// The profile icon image comes from that same local API: nothing is sent to
// any other server.

type lolProfile struct {
	PUUID    string
	Level    int
	Icon     int    // profile icon number
	Tier     string // "GOLD"… ("" = unranked)
	Division string // "I"…"IV" ("" for Master and above)
}

// lolTiers: League of Legends ranks, lowest first.
var lolTiers = []string{"IRON", "BRONZE", "SILVER", "GOLD", "PLATINUM", "EMERALD", "DIAMOND", "MASTER", "GRANDMASTER", "CHALLENGER"}

func validLolTier(t string) bool {
	for _, v := range lolTiers {
		if v == t {
			return true
		}
	}
	return false
}

// apexTier: no division above Diamond.
func apexTier(t string) bool { return t == "MASTER" || t == "GRANDMASTER" || t == "CHALLENGER" }

func lolLockfile(lolDir string) string { return filepath.Join(lolDir, "lockfile") }

func lolRequest(lolDir, endpoint string, limit int64) ([]byte, error) {
	return lockfileCall(lolLockfile(lolDir), http.MethodGet, endpoint, nil, limit, 3*time.Second)
}

// queryLolProfile asks the open League of Legends client who is signed in,
// and their level, icon and rank.
func queryLolProfile(lolDir string) (lolProfile, error) {
	body, err := lolRequest(lolDir, "/lol-summoner/v1/current-summoner", 1<<20)
	if err != nil {
		return lolProfile{}, err
	}
	prof, err := lolSummonerFromJSON(body)
	if err != nil {
		return lolProfile{}, err
	}
	if body, err := lolRequest(lolDir, "/lol-ranked/v1/current-ranked-stats", 1<<20); err == nil {
		prof.Tier, prof.Division = lolRankFromJSON(body)
	}
	return prof, nil
}

func lolSummonerFromJSON(body []byte) (lolProfile, error) {
	var r struct {
		PUUID string `json:"puuid"`
		Level int    `json:"summonerLevel"`
		Icon  int    `json:"profileIconId"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return lolProfile{}, err
	}
	if r.PUUID == "" {
		return lolProfile{}, errors.New("no League of Legends account signed in")
	}
	p := lolProfile{PUUID: r.PUUID, Level: r.Level, Icon: r.Icon}
	if p.Level < 0 || p.Level > 100000 {
		p.Level = 0
	}
	if p.Icon < 0 || p.Icon > 1000000 {
		p.Icon = 0
	}
	return p, nil
}

// lolRankFromJSON: the Solo/Duo rank, or Flex when there is none.
func lolRankFromJSON(body []byte) (tier, division string) {
	var r struct {
		Queues []struct {
			Type     string `json:"queueType"`
			Tier     string `json:"tier"`
			Division string `json:"division"`
		} `json:"queues"`
	}
	if json.Unmarshal(body, &r) != nil {
		return "", ""
	}
	for _, want := range []string{"RANKED_SOLO_5x5", "RANKED_FLEX_SR"} {
		for _, q := range r.Queues {
			t := strings.ToUpper(strings.TrimSpace(q.Tier))
			if q.Type != want || !validLolTier(t) {
				continue
			}
			d := strings.ToUpper(strings.TrimSpace(q.Division))
			if apexTier(t) || (d != "I" && d != "II" && d != "III" && d != "IV") {
				d = ""
			}
			return t, d
		}
	}
	return "", ""
}

// fetchLolIcon reads a profile icon from the open League client (replaceable in tests).
var fetchLolIcon = func(lolDir string, icon int) ([]byte, error) {
	data, err := lolRequest(lolDir, "/lol-game-data/assets/v1/profile-icons/"+strconv.Itoa(icon)+".jpg", 4<<20)
	if err != nil {
		return nil, err
	}
	if !isImage(data) {
		return nil, errors.New("not an image")
	}
	return data, nil
}

// isImage: a JPEG or PNG file.
func isImage(b []byte) bool {
	return bytes.HasPrefix(b, []byte("\xff\xd8\xff")) || bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n"))
}
