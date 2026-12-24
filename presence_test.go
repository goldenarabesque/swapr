package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func privateOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	must(t, err)
	return base64.StdEncoding.EncodeToString(b)
}

func TestPresencesDuRiotClient(t *testing.T) {
	type pr struct {
		PUUID   string `json:"puuid"`
		Product string `json:"product"`
		State   string `json:"state"`
		Private string `json:"private"`
	}
	list := []pr{
		// Recent VALORANT format (nested): in a competitive match.
		{"a", "valorant", "dnd", privateOf(t, map[string]any{"isValid": true,
			"matchPresenceData": map[string]any{"sessionLoopState": "INGAME", "provisioningFlow": "Matchmaking", "queueId": "competitive"},
			"partyPresenceData": map[string]any{"partyState": "DEFAULT"}})},
		{"a", "keystone", "chat", ""}, // also in the Riot Client: the game says more
		// Older flat format: queuing for unrated.
		{"b", "valorant", "chat", privateOf(t, map[string]any{"sessionLoopState": "MENUS", "partyState": "MATCHMAKING", "queueId": "unrated"})},
		// Agent select of a custom game.
		{"c", "valorant", "chat", privateOf(t, map[string]any{"sessionLoopState": "PREGAME", "provisioningFlow": "CustomGame", "queueId": ""})},
		// Shooting range.
		{"d", "valorant", "chat", privateOf(t, map[string]any{"sessionLoopState": "INGAME", "provisioningFlow": "ShootingRange"})},
		// In the menus: no queue shown.
		{"e", "valorant", "away", privateOf(t, map[string]any{"sessionLoopState": "MENUS", "partyState": "DEFAULT", "queueId": "competitive"})},
		// League: champion select.
		{"f", "league_of_legends", "dnd", privateOf(t, map[string]any{"gameStatus": "championSelect"})},
		// League, details unreadable.
		{"g", "league_of_legends", "chat", "%%%"},
		// Riot Client only.
		{"h", "keystone", "chat", ""},
		// Offline, or only on the phone app: left out.
		{"i", "valorant", "offline", ""},
		{"j", "keystone", "mobile", ""},
		// A strange queue name is not shown.
		{"k", "valorant", "chat", privateOf(t, map[string]any{"sessionLoopState": "INGAME", "queueId": "<b>x</b>"})},
	}
	body, err := json.Marshal(map[string]any{"presences": list})
	must(t, err)
	got, err := presencesFromJSON(body)
	must(t, err)
	want := map[string]Activity{
		"a": {Game: "valorant", State: "ingame", Queue: "competitive"},
		"b": {Game: "valorant", State: "queue", Queue: "unrated"},
		"c": {Game: "valorant", State: "pregame", Queue: "custom"},
		"d": {Game: "valorant", State: "range"},
		"e": {Game: "valorant", State: "menu"},
		"f": {Game: "league", State: "pregame"},
		"g": {Game: "league", State: "online"},
		"h": {State: "online"},
		"k": {Game: "valorant", State: "ingame"},
	}
	if len(got) != len(want) {
		t.Fatalf("présences : %+v", got)
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s : %+v, attendu %+v", k, got[k], w)
		}
	}
	if _, err := presencesFromJSON([]byte("pas du json")); err == nil {
		t.Fatal("réponse illisible : erreur attendue")
	}
}

// twoAccounts: "Main" signed in, "Smurf" saved too.
func mainAndSmurf(t *testing.T) (e *env, mainID, smurfID string) {
	t.Helper()
	e = newEnv(t)
	e.loginPSL("bbbb-2222-bbbb", "B1", "Ombre#4417")
	_, err := e.sw.SaveCurrent("Smurf", false)
	must(t, err)
	_, err = e.sw.AddNew(false)
	must(t, err)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Kaiju#EUW")
	_, err = e.sw.SaveCurrent("Main", false)
	must(t, err)
	return e, e.accountByName("Main").ID, e.accountByName("Smurf").ID
}

func TestCompteUtiliseAilleurs(t *testing.T) {
	e, mainID, smurfID := mainAndSmurf(t)
	calls := 0
	e.sw.SetChanged(func() { calls++ })
	e.sys.pres = map[string]Activity{
		"aaaa-1111-aaaa": {Game: "valorant", State: "menu"},
		"bbbb-2222-bbbb": {Game: "valorant", State: "ingame", Queue: "competitive"},
	}
	if !e.sw.refreshProfiles(false) || calls != 1 {
		t.Fatal("la liste de présence doit rafraîchir la fenêtre")
	}
	// Smurf was just signed out here (AddNew): its presence may linger.
	st := e.sw.Status()
	if st.Activity == nil || *st.Activity != (Activity{Game: "valorant", State: "menu"}) {
		t.Fatalf("activité du compte connecté : %+v", st.Activity)
	}
	for _, v := range st.Accounts {
		if v.Elsewhere != nil {
			t.Fatalf("%s : un compte qu'on vient de quitter ne doit pas être « ailleurs »", v.Name)
		}
	}
	if err := e.sw.InUseElsewhere(smurfID); err != nil {
		t.Fatal("pas d'avertissement juste après l'avoir quitté")
	}

	// A few minutes later, someone signs in to Smurf on another PC.
	e.sw.mu.Lock()
	e.sw.leftAt = nil
	e.sw.mu.Unlock()
	st = e.sw.Status()
	for _, v := range st.Accounts {
		switch v.ID {
		case smurfID:
			if v.Elsewhere == nil || !v.Elsewhere.playing() {
				t.Fatalf("Smurf doit être « en partie ailleurs » : %+v", v.Elsewhere)
			}
		case mainID:
			if v.Elsewhere != nil {
				t.Fatal("le compte connecté ici n'est jamais « ailleurs »")
			}
		}
	}
	var away *ElsewhereError
	if err := e.sw.InUseElsewhere(smurfID); !errors.As(err, &away) || away.Name != "Smurf" || !strings.Contains(err.Error(), "Smurf") {
		t.Fatalf("avertissement attendu : %v", err)
	}
	if e.sw.InUseElsewhere(mainID) != nil {
		t.Fatal("pas d'avertissement pour le compte connecté")
	}

	// Smurf goes offline: no more warning.
	delete(e.sys.pres, "bbbb-2222-bbbb")
	if !e.sw.refreshProfiles(false) || e.sw.InUseElsewhere(smurfID) != nil {
		t.Fatal("hors ligne : plus d'avertissement")
	}
	// Riot Client closed: activity unknown.
	e.sys.procs["riotclientservices.exe"] = false
	if !e.sw.refreshProfiles(false) || e.sw.Status().Activity != nil {
		t.Fatal("client fermé : plus d'activité affichée")
	}
}

func TestChangerVersUnCompteUtiliseAilleurs(t *testing.T) {
	e, _, base, c := startUI(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()
	e.loginPSL("bbbb-2222-bbbb", "B1", "Ombre#4417")
	postJSON(t, c, base, "/api/save", `{"name":"Smurf"}`, nil)
	postJSON(t, c, base, "/api/add", `{}`, nil)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Kaiju#EUW")
	postJSON(t, c, base, "/api/save", `{"name":"Main"}`, nil)
	smurf := e.accountByName("Smurf").ID
	e.sys.pres = map[string]Activity{"bbbb-2222-bbbb": {Game: "valorant", State: "ingame"}}
	e.sw.refreshProfiles(false)
	e.sw.mu.Lock()
	e.sw.leftAt = nil
	e.sw.mu.Unlock()

	code, r := postJSON(t, c, base, "/api/switch", `{"id":"`+smurf+`"}`, nil)
	if code != http.StatusConflict || r.Code != "elsewhere" || r.Activity == nil || r.Activity.State != "ingame" {
		t.Fatalf("avertissement attendu : %d %+v", code, r)
	}
	if !strings.Contains(e.diskYAML(), "AUTH-A1") {
		t.Fatal("rien ne doit changer avant la confirmation")
	}
	if code, r := postJSON(t, c, base, "/api/switch", `{"id":"`+smurf+`","anyway":true}`, nil); code != 200 {
		t.Fatalf("changement confirmé : %d %+v", code, r)
	}
	if !strings.Contains(e.diskYAML(), "AUTH-B1") {
		t.Fatal("la session de Smurf doit être en place")
	}
}

func TestSessionARecconecter(t *testing.T) {
	e, mainID, smurfID := mainAndSmurf(t)

	// Smurf's saved files say signed out (saved before 1.2.1, say).
	e.sw.mu.Lock()
	i := e.sw.store.indexByID(smurfID)
	e.sw.mu.Unlock()
	must(t, e.sw.store.writeSession(smurfID, encodeEntries([]entry{{Path: "Data/RiotGamesPrivateSettings.yaml", Data: []byte(strings.Replace(pslTemplate, "%s", "null", 1))}})))
	e.sw.checkSavedSessions()
	if !e.sw.store.data.Accounts[i].SignedOut {
		t.Fatal("une session enregistrée déconnectée doit être signalée")
	}
	if e.accountByName("Main").SignedOut {
		t.Fatal("Main fonctionne : pas de badge")
	}
	// Saving it again (after signing in) clears the mark.
	_, err := e.sw.AddNew(false)
	must(t, err)
	e.loginPSL("bbbb-2222-bbbb", "B2", "Ombre#4417")
	_, err = e.sw.SaveCurrent("", false)
	must(t, err)
	if e.accountByName("Smurf").SignedOut {
		t.Fatal("réenregistré : le badge doit partir")
	}

	// Riot cancels Main's session: the client, given it, ends on the sign-in screen.
	_, err = e.sw.SwitchTo(mainID, launchNothing, false)
	must(t, err)
	e.sw.mu.Lock()
	e.sw.signedOutAfter = 1 // the two looks a few seconds apart, made instant
	e.sw.mu.Unlock()
	e.loginPSL("aaaa-1111-aaaa", "", "") // wiped session, nobody signed in
	if e.sw.Status(); e.accountByName("Main").SignedOut {
		t.Fatal("une seule fois ne suffit pas (le client démarre peut-être)")
	}
	e.sw.Status()
	if !e.accountByName("Main").SignedOut {
		t.Fatal("le client a refusé la session : badge attendu")
	}
	// Signed in again with "Stay signed in": the badge goes.
	e.loginPSL("aaaa-1111-aaaa", "A2", "Kaiju#EUW")
	e.sw.Status()
	if e.accountByName("Main").SignedOut {
		t.Fatal("reconnecté : le badge doit partir")
	}
	// A client merely starting (session still in place) is never marked.
	e.sys.hasIdent = false
	e.sw.Status()
	e.sw.Status()
	if e.accountByName("Main").SignedOut {
		t.Fatal("client qui démarre : pas de badge")
	}
}
