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

// An account's League of Legends profile: level, profile icon, rank and
// profile background (the skin splash art picked in the client's profile).
//
// Read on your PC, from the League of Legends client's local API
// (127.0.0.1, described by the "lockfile" in the game's folder) while the
// client is open, the same way VALORANT info comes from the Riot Client.
// The profile icon and background images come from that same local API:
// nothing is sent to any other server.

type lolProfile struct {
	PUUID    string
	Level    int
	Icon     int    // profile icon number
	Tier     string // "GOLD"… ("" = unranked)
	Division string // "I"…"IV" ("" for Master and above)
	// Background: the skin shown behind the profile in the client
	// (championId×1000 + skin number; 0 = none picked).
	Background int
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
	if body, err := lolRequest(lolDir, "/lol-summoner/v1/current-summoner/summoner-profile", 1<<20); err == nil {
		prof.Background = lolBackgroundFromJSON(body)
	}
	return prof, nil
}

// lolBackgroundFromJSON: the profile background skin, 0 when none is set.
func lolBackgroundFromJSON(body []byte) int {
	var r struct {
		Skin int `json:"backgroundSkinId"`
	}
	if json.Unmarshal(body, &r) != nil || !validSkinID(r.Skin) {
		return 0
	}
	return r.Skin
}

// validSkinID: championId×1000 + skin number, champion IDs being small.
func validSkinID(id int) bool { return id >= 1000 && id < 10000000 }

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

// fetchLolBackground reads a profile background (the skin's splash art) from
// the open League client (replaceable in tests). The skin's picture path comes
// from the client's own champion data; the usual path is the fallback.
var fetchLolBackground = func(lolDir string, skin int) ([]byte, error) {
	if !validSkinID(skin) {
		return nil, errors.New("no background")
	}
	champion := skin / 1000
	path := ""
	if body, err := lolRequest(lolDir, "/lol-game-data/assets/v1/champions/"+strconv.Itoa(champion)+".json", 8<<20); err == nil {
		path = lolSplashPath(body, skin)
	}
	if path == "" {
		path = "/lol-game-data/assets/v1/champion-splashes/" + strconv.Itoa(champion) + "/" + strconv.Itoa(skin) + ".jpg"
	}
	data, err := lolRequest(lolDir, path, 8<<20)
	if err != nil {
		return nil, err
	}
	if !isImage(data) {
		return nil, errors.New("not an image")
	}
	return data, nil
}

// lolSplashPath finds a skin's splash art in a champion's data (skins, and the
// tiers of skins that have several), only if it is one of the client's own
// assets.
func lolSplashPath(body []byte, skin int) string {
	type entry struct {
		ID     int    `json:"id"`
		Splash string `json:"splashPath"`
	}
	var r struct {
		Skins []struct {
			entry
			Quest struct {
				Tiers []entry `json:"tiers"`
			} `json:"questSkinInfo"`
		} `json:"skins"`
	}
	if json.Unmarshal(body, &r) != nil {
		return ""
	}
	ok := func(p string) bool {
		return strings.HasPrefix(p, "/lol-game-data/assets/") && !strings.Contains(p, "..") && !strings.ContainsAny(p, "?#\\")
	}
	for _, s := range r.Skins {
		if s.ID == skin && ok(s.Splash) {
			return s.Splash
		}
		for _, t := range s.Quest.Tiers {
			if t.ID == skin && ok(t.Splash) {
				return t.Splash
			}
		}
	}
	return ""
}

// isImage: a JPEG or PNG file.
func isImage(b []byte) bool {
	return bytes.HasPrefix(b, []byte("\xff\xd8\xff")) || bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n"))
}
