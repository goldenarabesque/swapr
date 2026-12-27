package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCartesAJourPendantLaPartie(t *testing.T) {
	e := newEnv(t)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Bonk#king")
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	calls := 0
	e.sw.SetChanged(func() { calls++ })

	// No game open: nothing is read.
	if e.sw.refreshProfiles(false) {
		t.Fatal("rien ne doit changer sans jeu ouvert")
	}
	e.sys.procs["valorant-win64-shipping.exe"] = true
	e.sys.profiles = map[string]valProfile{"aaaa-1111-aaaa": {Rank: 12, Level: 40}}
	if !e.sw.refreshProfiles(false) {
		t.Fatal("le rang et le niveau doivent être pris en compte")
	}
	a := e.accountByName("Bonk#king")
	if a.Rank != 12 || a.Level != 40 || calls != 1 {
		t.Fatalf("compte %+v, rafraîchissements %d", a, calls)
	}
	// Nothing new: no save, no refresh of the window.
	if e.sw.refreshProfiles(false) || calls != 1 {
		t.Fatal("aucun changement : la fenêtre ne doit pas être rafraîchie")
	}
	// A match ends: the rank goes up.
	e.sys.profiles["aaaa-1111-aaaa"] = valProfile{Rank: 13, Level: 41}
	if !e.sw.refreshProfiles(false) || e.accountByName("Bonk#king").Rank != 13 || calls != 2 {
		t.Fatal("le nouveau rang doit apparaître")
	}
	// The window asks again right after: ignored (at most one read every few seconds).
	before := e.sys.idCalls
	if e.sw.refreshProfiles(true) || e.sys.idCalls != before {
		t.Fatal("une demande juste après une lecture doit être ignorée")
	}
	// An account not saved in Swapr is never touched.
	e.sys.ident = riotIdentity{PUUID: "bbbb-2222-bbbb", RiotID: "Autre#1"}
	e.sys.profiles["bbbb-2222-bbbb"] = valProfile{Rank: 20, Level: 99}
	if e.sw.refreshProfiles(false) {
		t.Fatal("un compte non enregistré ne doit rien changer")
	}
}

func TestInfosLoLSurLesCartes(t *testing.T) {
	e := newEnv(t)
	e.install("league_of_legends")
	e.loginPSL("aaaa-1111-aaaa", "A1", "Bonk#king")
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	old := fetchLolIcon
	var asked []int
	fetchLolIcon = func(dir string, icon int) ([]byte, error) {
		asked = append(asked, icon)
		return []byte("\xff\xd8\xff\xe0 fake jpeg"), nil
	}
	t.Cleanup(func() { fetchLolIcon = old })

	e.sys.procs["leagueclientux.exe"] = true
	e.sys.lol = &lolProfile{PUUID: "aaaa-1111-aaaa", Level: 210, Icon: 4567, Tier: "EMERALD", Division: "II"}
	if !e.sw.refreshProfiles(false) {
		t.Fatal("les infos LoL doivent être prises en compte")
	}
	if len(e.sys.lolDirs) != 1 || filepath.Base(e.sys.lolDirs[0]) != "league_of_legends" {
		t.Fatalf("dossier du client LoL : %v", e.sys.lolDirs)
	}
	a := e.accountByName("Bonk#king")
	if a.LolLevel != 210 || a.LolIcon != 4567 || a.LolTier != "EMERALD" || a.LolDivision != "II" {
		t.Fatalf("compte : %+v", a)
	}
	st := e.sw.Status()
	if len(st.Accounts) != 1 || st.Accounts[0].LolAvatar != "/api/lol-icon/4567" {
		t.Fatalf("icône dans la vue : %+v", st.Accounts)
	}
	if p, ok := e.sw.LolIconImage("4567"); !ok || !fileExists(p) {
		t.Fatal("l'icône doit être gardée pour quand le client est fermé")
	}
	for _, bad := range []string{"../x", "0", "-3", "45a", "04567"} {
		if _, ok := e.sw.LolIconImage(bad); ok {
			t.Fatalf("icône %q acceptée", bad)
		}
	}
	// Same info again: nothing to do, the icon isn't read twice.
	if e.sw.refreshProfiles(false) || len(asked) != 1 {
		t.Fatalf("rien de nouveau : changé, icônes demandées %v", asked)
	}
	// Kept when the client closes.
	e.sys.procs["leagueclientux.exe"] = false
	e.sys.lol = nil
	if e.sw.refreshProfiles(false) || e.accountByName("Bonk#king").LolLevel != 210 {
		t.Fatal("les infos doivent rester quand le client LoL est fermé")
	}
	// Another account signed in to League, not saved: ignored.
	e.sys.procs["leagueclientux.exe"] = true
	e.sys.lol = &lolProfile{PUUID: "cccc", Level: 3}
	if e.sw.refreshProfiles(false) {
		t.Fatal("un compte LoL non enregistré ne doit rien changer")
	}
}

func TestLoLNonInstalle(t *testing.T) {
	e := newEnv(t)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Bonk#king")
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	e.sys.procs["leagueclientux.exe"] = true
	e.sys.lol = &lolProfile{PUUID: "aaaa-1111-aaaa", Level: 5}
	if e.sw.refreshProfiles(false) || len(e.sys.lolDirs) != 0 {
		t.Fatal("sans dossier de LoL connu, le client ne doit pas être interrogé")
	}
}

func TestProfilLoLDepuisLeClient(t *testing.T) {
	p, err := lolSummonerFromJSON([]byte(`{"puuid":"aaaa","summonerLevel":312,"profileIconId":5370,"gameName":"Bonk","tagLine":"king"}`))
	if err != nil || p.PUUID != "aaaa" || p.Level != 312 || p.Icon != 5370 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := lolSummonerFromJSON([]byte(`{"summonerLevel":3}`)); err == nil {
		t.Fatal("sans compte connecté : erreur attendue")
	}
	for _, c := range []struct{ body, tier, div string }{
		{`{"queues":[{"queueType":"RANKED_FLEX_SR","tier":"SILVER","division":"I"},{"queueType":"RANKED_SOLO_5x5","tier":"GOLD","division":"II"}]}`, "GOLD", "II"},
		{`{"queues":[{"queueType":"RANKED_SOLO_5x5","tier":"NONE","division":"NA"},{"queueType":"RANKED_FLEX_SR","tier":"SILVER","division":"III"}]}`, "SILVER", "III"},
		{`{"queues":[{"queueType":"RANKED_SOLO_5x5","tier":"MASTER","division":"I"}]}`, "MASTER", ""},
		{`{"queues":[{"queueType":"RANKED_SOLO_5x5","tier":"emerald","division":"iv"}]}`, "EMERALD", "IV"},
		{`{"queues":[{"queueType":"RANKED_SOLO_5x5","tier":"","division":"NA"}]}`, "", ""},
		{`{"queues":[{"queueType":"RANKED_TFT","tier":"DIAMOND","division":"I"}]}`, "", ""},
		{`not json`, "", ""},
	} {
		tier, div := lolRankFromJSON([]byte(c.body))
		if tier != c.tier || div != c.div {
			t.Errorf("%s → %q %q, attendu %q %q", c.body, tier, div, c.tier, c.div)
		}
	}
}

func TestClientLoLParSonLockfile(t *testing.T) {
	dir := t.TempDir()
	if _, err := queryLolProfile(dir); err == nil {
		t.Fatal("sans lockfile, le client LoL est considéré fermé")
	}
	must(t, os.WriteFile(filepath.Join(dir, "lockfile"), []byte("LeagueClient:1234:1:pw:https"), 0o644))
	if _, err := queryLolProfile(dir); err == nil {
		t.Fatal("rien n'écoute : erreur attendue")
	}
}

func TestFondDeProfilLoL(t *testing.T) {
	e := newEnv(t)
	e.install("league_of_legends")
	e.loginPSL("aaaa-1111-aaaa", "A1", "Bonk#king")
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	oldIcon, oldBg := fetchLolIcon, fetchLolBackground
	var asked []int
	fetchLolIcon = func(string, int) ([]byte, error) { return []byte("\xff\xd8\xff\xe0 icon"), nil }
	fetchLolBackground = func(dir string, skin int) ([]byte, error) {
		asked = append(asked, skin)
		return []byte("\xff\xd8\xff\xe0 splash"), nil
	}
	t.Cleanup(func() { fetchLolIcon, fetchLolBackground = oldIcon, oldBg })

	e.sys.procs["leagueclientux.exe"] = true
	e.sys.lol = &lolProfile{PUUID: "aaaa-1111-aaaa", Level: 210, Icon: 4567, Background: 103015}
	if !e.sw.refreshProfiles(false) {
		t.Fatal("le fond de profil doit être pris en compte")
	}
	if a := e.accountByName("Bonk#king"); a.LolBg != 103015 {
		t.Fatalf("compte : %+v", a)
	}
	if st := e.sw.Status(); st.Accounts[0].LolBanner != "/api/lol-bg/103015" {
		t.Fatalf("fond dans la vue : %+v", st.Accounts[0])
	}
	if p, ok := e.sw.LolBackgroundImage("103015"); !ok || !fileExists(p) {
		t.Fatal("le fond doit être gardé pour quand le client est fermé")
	}
	for _, bad := range []string{"../x", "0", "999", "-103015", "103015a", "0103015"} {
		if _, ok := e.sw.LolBackgroundImage(bad); ok {
			t.Fatalf("fond %q accepté", bad)
		}
	}
	if e.sw.refreshProfiles(false) || len(asked) != 1 {
		t.Fatalf("rien de nouveau : fonds demandés %v", asked)
	}
	// Another background picked in the client.
	e.sys.lol = &lolProfile{PUUID: "aaaa-1111-aaaa", Level: 210, Icon: 4567, Background: 222037}
	if !e.sw.refreshProfiles(false) || e.accountByName("Bonk#king").LolBg != 222037 || len(asked) != 2 {
		t.Fatalf("nouveau fond : %+v, demandés %v", e.accountByName("Bonk#king"), asked)
	}
	// None picked: no picture, the VALORANT card stays.
	e.sys.lol = &lolProfile{PUUID: "aaaa-1111-aaaa", Level: 210, Icon: 4567}
	if !e.sw.refreshProfiles(false) || e.sw.Status().Accounts[0].LolBanner != "" {
		t.Fatal("sans fond choisi, pas d'image LoL")
	}
}

func TestFondDeProfilLoLDepuisLeClient(t *testing.T) {
	for _, c := range []struct {
		body string
		want int
	}{
		{`{"backgroundSkinId":103015,"regalia":"{}"}`, 103015},
		{`{"backgroundSkinId":1052}`, 1052},
		{`{"backgroundSkinId":0}`, 0},
		{`{"backgroundSkinId":12}`, 0},
		{`{}`, 0},
		{`nope`, 0},
	} {
		if got := lolBackgroundFromJSON([]byte(c.body)); got != c.want {
			t.Errorf("%s → %d, attendu %d", c.body, got, c.want)
		}
	}
	champ := []byte(`{"id":103,"skins":[
		{"id":103000,"splashPath":"/lol-game-data/assets/v1/champion-splashes/103/103000.jpg"},
		{"id":103015,"splashPath":"/lol-game-data/assets/v1/champion-splashes/103/103015.jpg"},
		{"id":103099,"splashPath":"https://evil.example/x.jpg"},
		{"id":103098,"splashPath":"/lol-game-data/assets/../../etc"},
		{"id":103085,"splashPath":"/lol-game-data/assets/v1/champion-splashes/103/103085.jpg",
		 "questSkinInfo":{"tiers":[{"id":103086,"splashPath":"/lol-game-data/assets/ASSETS/Characters/Ahri/Skins/Skin86/AhriLoadScreen_86.jpg"}]}}]}`)
	for skin, want := range map[int]string{
		103015: "/lol-game-data/assets/v1/champion-splashes/103/103015.jpg",
		103086: "/lol-game-data/assets/ASSETS/Characters/Ahri/Skins/Skin86/AhriLoadScreen_86.jpg",
		103099: "", 103098: "", 103001: "",
	} {
		if got := lolSplashPath(champ, skin); got != want {
			t.Errorf("skin %d → %q, attendu %q", skin, got, want)
		}
	}
}
