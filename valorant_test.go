package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func presenceBody(t *testing.T, puuid string, private any) []byte {
	t.Helper()
	raw, _ := json.Marshal(private)
	body, _ := json.Marshal(map[string]any{"presences": []any{
		map[string]any{"puuid": "quelquun-d-autre", "product": "valorant", "private": base64.StdEncoding.EncodeToString([]byte(`{"playerCardId":"ffffffff-ffff-ffff-ffff-ffffffffffff","accountLevel":999}`))},
		map[string]any{"puuid": puuid, "product": "league_of_legends", "private": ""},
		map[string]any{"puuid": puuid, "product": "valorant", "private": base64.StdEncoding.EncodeToString(raw)},
	}})
	return body
}

func TestPresenceVALORANT(t *testing.T) {
	card := "9fb348bc-41a0-91ad-8a3e-818035c4e561"
	// Old format: everything flat.
	p, err := valorantProfileFromPresences(presenceBody(t, "moi", map[string]any{
		"isValid": true, "playerCardId": strings.ToUpper(card), "competitiveTier": 18, "accountLevel": 142,
	}), "moi")
	must(t, err)
	if p.CardID != card || p.Rank != 18 || p.Level != 142 {
		t.Fatalf("ancien format : %+v", p)
	}
	// Recent format: player data grouped.
	p, err = valorantProfileFromPresences(presenceBody(t, "moi", map[string]any{
		"isValid": true, "playerPresenceData": map[string]any{"playerCardId": card, "competitiveTier": 24, "accountLevel": 37},
	}), "moi")
	must(t, err)
	if p.CardID != card || p.Rank != 24 || p.Level != 37 {
		t.Fatalf("recent format: %+v", p)
	}
	// Bogus values ignored, other players ignored.
	p, err = valorantProfileFromPresences(presenceBody(t, "moi", map[string]any{"playerCardId": "../../evil", "competitiveTier": 99, "accountLevel": 5}), "moi")
	must(t, err)
	if p.CardID != "" || p.Rank != 0 || p.Level != 5 {
		t.Fatalf("values not filtered: %+v", p)
	}
	if _, err := valorantProfileFromPresences(presenceBody(t, "moi", map[string]any{}), "absent"); err == nil {
		t.Fatal("an error was expected for a missing player")
	}
}

func TestLienTracker(t *testing.T) {
	cases := map[string]string{
		"Kaiju#EUW":         "https://tracker.gg/valorant/profile/riot/Kaiju%23EUW/overview",
		"Nom avec espace#1": "https://tracker.gg/valorant/profile/riot/Nom%20avec%20espace%231/overview",
		"Été#ÀB":            "https://tracker.gg/valorant/profile/riot/%C3%89t%C3%A9%23%C3%80B/overview",
	}
	for in, want := range cases {
		if got, ok := trackerURL(in); !ok || got != want {
			t.Errorf("%q → %q, attendu %q", in, got, want)
		}
	}
	for _, bad := range []string{"", "SansTag", "#EUW", "Nom#", "Nom# "} {
		if _, ok := trackerURL(bad); ok {
			t.Errorf("invalid Riot ID accepted: %q", bad)
		}
	}
}

func TestProfilEtImagesDeCarte(t *testing.T) {
	card := "9fb348bc-41a0-91ad-8a3e-818035c4e561"
	old := fetchCardImage
	fetched := make(chan string, 4)
	fetchCardImage = func(id, kind string) ([]byte, error) {
		fetched <- id + "/" + kind
		return []byte("\x89PNG\r\n\x1a\nfaux-" + kind), nil
	}
	defer func() { fetchCardImage = old }()

	e, _, base, c := startUI(t)
	e.sys.profiles = map[string]valProfile{"aaaa-1111-aaaa": {CardID: card, Rank: 18, Level: 142}}
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)

	// VALORANT is running: status fetches the card, rank, level, and downloads the images.
	e.sys.procs["valorant-win64-shipping.exe"] = true
	st := e.sw.Status()
	if a := st.Accounts[0]; a.CardID != card || a.Rank != 18 || a.Level != 142 || !a.Tracker {
		t.Fatalf("profile not applied: %+v", a)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-fetched:
		case <-time.After(3 * time.Second):
			t.Fatal("images not downloaded")
		}
	}
	time.Sleep(100 * time.Millisecond)
	st = e.sw.Status()
	if a := st.Accounts[0]; a.Avatar != "/api/card/"+card+"/small" || a.Banner != "/api/card/"+card+"/wide" {
		t.Fatalf("images not offered: %+v", a)
	}

	// L'interface sert l'image (et rien d'autre).
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()
	resp, err = c.Get(base + "/api/card/" + card + "/wide")
	must(t, err)
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasSuffix(string(data), "faux-wide") || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("image non servie : %d %q", resp.StatusCode, data)
	}
	for _, bad := range []string{"/api/card/../comptes.json/small", "/api/card/" + card + "/autre", "/api/card/x/small"} {
		resp, err = c.Get(base + bad)
		must(t, err)
		resp.Body.Close()
		if resp.StatusCode == 200 {
			t.Fatalf("path wrongly accepted: %s", bad)
		}
	}

	// Bouton tracker.gg.
	if code, _ := postJSON(t, c, base, "/api/open-tracker", `{"id":"`+st.Accounts[0].ID+`"}`, nil); code != http.StatusOK {
		t.Fatalf("ouverture tracker : %d", code)
	}
	if len(e.sys.opened) != 1 || e.sys.opened[0] != "https://tracker.gg/valorant/profile/riot/Alpha%23EUW/overview" {
		t.Fatalf("opened address: %v", e.sys.opened)
	}

	// Another signed-in account's profile is never applied to the wrong account.
	e.sys.ident = riotIdentity{PUUID: "zzzz-9999-zzzz"}
	e.sys.profiles["zzzz-9999-zzzz"] = valProfile{CardID: "11111111-1111-1111-1111-111111111111", Rank: 3}
	st = e.sw.Status()
	if st.Accounts[0].Rank != 18 || st.Session.State != "unsaved" {
		t.Fatalf("profile applied to the wrong account: %+v / %+v", st.Accounts[0], st.Session)
	}
}

func TestRepriseAncienneVersion(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")

	// Simulates a session saved by the old version (ID file "RiotSwitcher-ID.txt").
	plain, err := e.sw.store.readSession(a.ID)
	must(t, err)
	entries, err := decodeEntries(plain)
	must(t, err)
	var legacy []entry
	for _, en := range entries {
		if en.Path == idFileName {
			en.Path = legacyIDFileName
		}
		legacy = append(legacy, en)
	}
	must(t, e.sw.store.writeSession(a.ID, encodeEntries(legacy)))
	must(t, os.Remove(filepath.Join(e.riotDir, idFileName)))
	must(t, os.WriteFile(filepath.Join(e.riotDir, legacyIDFileName), []byte(a.ID), 0o644))
	if e.sw.CurrentID() != a.ID {
		t.Fatal("l'ancien fichier d'ID n'est pas reconnu")
	}

	_, err = e.sw.AddNew(false)
	must(t, err)
	if fileExists(filepath.Join(e.riotDir, legacyIDFileName)) {
		t.Fatal("the old ID file should have been set aside with the session")
	}
	e.login("bbbb-2222-bbbb", "B1", "Bravo#EUW", true)
	_, err = e.sw.SwitchTo(a.ID, launchNothing, false)
	must(t, err)
	if e.sw.CurrentID() != a.ID || fileExists(filepath.Join(e.riotDir, legacyIDFileName)) {
		t.Fatal("after restore, only the new ID file must exist")
	}
}

func TestLienOpGG(t *testing.T) {
	for _, c := range [][3]string{
		{"Bonk#king", "", "https://op.gg/summoners/euw/Bonk-king"},
		{"Ice In My Veins#eXe", "tr", "https://op.gg/summoners/tr/Ice%20In%20My%20Veins-eXe"},
		{"aimscientist#9×9", "eune", "https://op.gg/summoners/eune/aimscientist-9%C3%979"},
		{"Bonk#king", "zz", "https://op.gg/summoners/euw/Bonk-king"},
	} {
		if got, ok := opggURL(c[0], c[1]); !ok || got != c[2] {
			t.Errorf("opggURL(%q, %q) = %q, attendu %q", c[0], c[1], got, c[2])
		}
	}
	if _, ok := opggURL("sans-tag", "euw"); ok {
		t.Error("un Riot ID sans # doit être refusé")
	}
}
