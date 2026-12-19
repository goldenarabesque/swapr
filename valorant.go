package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// An account's VALORANT profile: player card, rank and level.
//
// This info is read on your PC, from the "presence" VALORANT publishes
// to the Riot Client while it runs (local API, 127.0.0.1). No
// sign-in token is used. Only the card image is
// downloaded, from media.valorant-api.com (community image service).

type valProfile struct {
	CardID string
	Rank   int // 0 = unranked, 3 = Iron 1 … 27 = Radiant
	Level  int
}

var cardIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func queryValorantProfile(riotDir, puuid string) (valProfile, error) {
	body, err := localRequest(riotDir, http.MethodGet, "/chat/v4/presences")
	if err != nil {
		return valProfile{}, err
	}
	return valorantProfileFromPresences(body, puuid)
}

func valorantProfileFromPresences(body []byte, puuid string) (valProfile, error) {
	var resp struct {
		Presences []struct {
			PUUID   string `json:"puuid"`
			Product string `json:"product"`
			Private string `json:"private"`
		} `json:"presences"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return valProfile{}, err
	}
	for _, p := range resp.Presences {
		if p.PUUID != puuid || p.Product != "valorant" || p.Private == "" {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(p.Private)
		if err != nil {
			raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(p.Private, "="))
		}
		if err != nil {
			continue
		}
		var v any
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		prof := valProfile{
			CardID: strings.ToLower(findString(v, 0, "playerCardId")),
			Rank:   findInt(v, 0, "competitiveTier"),
			Level:  findInt(v, 0, "accountLevel"),
		}
		if !cardIDPattern.MatchString(prof.CardID) {
			prof.CardID = ""
		}
		if prof.Rank < 0 || prof.Rank > 27 {
			prof.Rank = 0
		}
		if prof.Level < 0 || prof.Level > 100000 {
			prof.Level = 0
		}
		if prof.CardID != "" || prof.Level > 0 {
			return prof, nil
		}
	}
	return valProfile{}, errors.New("VALORANT presence not found")
}

// findInt looks for the first numeric value of one of the keys, at any depth.
func findInt(v any, depth int, keys ...string) int {
	if depth > 6 {
		return -1
	}
	switch t := v.(type) {
	case map[string]any:
		for _, k := range keys {
			if f, ok := t[k].(float64); ok {
				return int(f)
			}
		}
		names := make([]string, 0, len(t))
		for k := range t {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			if n := findInt(t[k], depth+1, keys...); n >= 0 {
				return n
			}
		}
	case []any:
		for _, x := range t {
			if n := findInt(x, depth+1, keys...); n >= 0 {
				return n
			}
		}
	}
	return -1
}

// cardVariants: small square image (avatar) and wide banner.
var cardVariants = map[string]string{"small": "smallart", "wide": "wideart"}

// fetchCardImage downloads a player-card image (replaceable in tests).
var fetchCardImage = func(cardID, kind string) ([]byte, error) {
	variant, ok := cardVariants[kind]
	if !ok || !cardIDPattern.MatchString(cardID) {
		return nil, errors.New("unknown image")
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get("https://media.valorant-api.com/playercards/" + cardID + "/" + variant + ".png")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return nil, errors.New("not a PNG image")
	}
	return data, nil
}

// trackerURL builds the tracker.gg profile URL for a Riot ID "Name#TAG".
func trackerURL(riotID string) (string, bool) {
	i := strings.LastIndex(riotID, "#")
	if i <= 0 || i == len(riotID)-1 {
		return "", false
	}
	name, tag := strings.TrimSpace(riotID[:i]), strings.TrimSpace(riotID[i+1:])
	if name == "" || tag == "" {
		return "", false
	}
	return "https://tracker.gg/valorant/profile/riot/" + url.PathEscape(name) + "%23" + url.PathEscape(tag) + "/overview", true
}

// lolRegions: League of Legends servers, as op.gg names them.
var lolRegions = []string{"euw", "eune", "tr", "na", "kr", "br", "lan", "las", "oce", "jp", "ru", "me", "sea", "tw", "vn"}

func validLolRegion(r string) bool {
	for _, v := range lolRegions {
		if v == r {
			return true
		}
	}
	return false
}

// opggURL: the account's League of Legends profile on op.gg.
func opggURL(riotID, region string) (string, bool) {
	i := strings.LastIndex(riotID, "#")
	if i <= 0 || i == len(riotID)-1 {
		return "", false
	}
	name, tag := strings.TrimSpace(riotID[:i]), strings.TrimSpace(riotID[i+1:])
	if name == "" || tag == "" {
		return "", false
	}
	if !validLolRegion(region) {
		region = "euw"
	}
	return "https://op.gg/summoners/" + region + "/" + url.PathEscape(name) + "-" + url.PathEscape(tag), true
}
