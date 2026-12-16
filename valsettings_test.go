package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	prefsA = `{"floatSettings":[{"settingEnum":"EAresFloatSettingName::MouseSensitivity","value":0.3}]}`
	prefsB = `{"floatSettings":[{"settingEnum":"EAresFloatSettingName::MouseSensitivity","value":0.55}],"stringSettings":[{"settingEnum":"EAresStringSettingName::SavedCrosshairProfileData","value":"x"}]}`
)

// twoAccounts saves Alpha then Bravo; Bravo stays signed in.
func settingsAccounts(t *testing.T) (*env, Account, Account) {
	t.Helper()
	e := newEnv(t)
	e.sw.pollEvery = 2 * time.Millisecond
	e.sw.settleTimeout = 300 * time.Millisecond
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	_, err = e.sw.AddNew(false)
	must(t, err)
	e.login("bbbb-2222-bbbb", "B1", "Bravo#EUW", true)
	_, err = e.sw.SaveCurrent("", false)
	must(t, err)
	e.sys.prefs = map[string][]byte{"aaaa-1111-aaaa": []byte(prefsA), "bbbb-2222-bbbb": []byte(prefsB)}
	e.sys.launched = nil
	return e, e.accountByName("Alpha#EUW"), e.accountByName("Bravo#EUW")
}

// signInOnLaunch: when the Riot Client is opened alone, it signs in as a.
func (e *env) signInOnLaunch(a Account) {
	e.sys.onLaunch = func(args []string) {
		if len(args) == 0 {
			e.sys.ident = riotIdentity{PUUID: a.PUUID, RiotID: a.RiotID}
			e.sys.hasIdent = true
		}
	}
}

func (e *env) job(id string) *SettingsJob {
	e.t.Helper()
	a, ok := e.sw.Account(id)
	if !ok {
		e.t.Fatalf("compte %s introuvable", id)
	}
	return a.SettingsJob
}

func TestCopieDesReglagesAuProchainChangement(t *testing.T) {
	e, a, b := settingsAccounts(t)

	res, err := e.sw.CopySettings(b.ID, []string{a.ID, b.ID})
	must(t, err)
	if !strings.Contains(res.Message, "Alpha#EUW") {
		t.Fatalf("message inattendu : %q", res.Message)
	}
	if j := e.job(a.ID); j == nil || j.Kind != settingsCopy || j.From != b.ID {
		t.Fatalf("copie en attente attendue sur A : %+v", j)
	}
	if e.job(b.ID) != nil {
		t.Fatal("la source ne doit pas se copier sur elle-même")
	}
	if e.sys.puts != 0 {
		t.Fatal("rien ne doit être écrit avant le passage sur A")
	}

	// Switch to A with VALORANT: client alone, settings, then the game.
	e.signInOnLaunch(a)
	res, err = e.sw.SwitchTo(a.ID, launchValorant, false)
	must(t, err)
	if res.Warning != "" {
		t.Fatalf("avertissement inattendu : %s", res.Warning)
	}
	if string(e.sys.prefs[a.PUUID]) != prefsB {
		t.Fatalf("A devrait avoir les réglages de B : %s", e.sys.prefs[a.PUUID])
	}
	saved, err := e.sw.store.readSettings("avant", a.ID)
	must(t, err)
	if string(saved) != prefsA {
		t.Fatalf("les réglages d'avant de A auraient dû être sauvegardés : %s", saved)
	}
	if e.job(a.ID) != nil {
		t.Fatal("la copie ne devrait plus être en attente")
	}
	if len(e.sys.launched) != 2 || len(e.sys.launched[0]) != 1 || !strings.Contains(strings.Join(e.sys.launched[1], " "), "--launch-product=valorant") {
		t.Fatalf("il fallait ouvrir le client seul, puis VALORANT : %v", e.sys.launched)
	}
	if !strings.Contains(res.Message, "copiés") {
		t.Fatalf("le message devrait parler des réglages : %q", res.Message)
	}

	// Put back: A is signed in, VALORANT closed → done right away.
	res, err = e.sw.RestoreSettings(a.ID)
	must(t, err)
	if string(e.sys.prefs[a.PUUID]) != prefsA || !strings.Contains(res.Message, "remis") {
		t.Fatalf("anciens réglages non remis (%q) : %s", res.Message, e.sys.prefs[a.PUUID])
	}
	saved, err = e.sw.store.readSettings("avant", a.ID)
	must(t, err)
	if string(saved) != prefsB {
		t.Fatal("remettre doit pouvoir s'annuler : les réglages copiés deviennent la sauvegarde")
	}
}

func TestCopieDepuisUnCompteNonConnecteRefusee(t *testing.T) {
	e, a, b := settingsAccounts(t)
	if _, err := e.sw.CopySettings(a.ID, []string{b.ID}); err == nil || !strings.Contains(err.Error(), "Alpha#EUW") {
		t.Fatalf("A n'est pas connecté : la copie doit être refusée (%v)", err)
	}
	if _, err := e.sw.CopySettings(b.ID, nil); err == nil {
		t.Fatal("sans compte cible, la copie doit être refusée")
	}
	e.sys.prefs[b.PUUID] = []byte(`[]`)
	if _, err := e.sw.CopySettings(b.ID, []string{a.ID}); err == nil || e.job(a.ID) != nil {
		t.Fatal("des réglages illisibles ne doivent pas être copiés")
	}
}

func TestReglagesRestentEnAttenteSansLancement(t *testing.T) {
	e, a, b := settingsAccounts(t)
	_, err := e.sw.CopySettings(b.ID, []string{a.ID})
	must(t, err)
	e.signInOnLaunch(a)
	_, err = e.sw.SwitchTo(a.ID, launchNothing, false)
	must(t, err)
	if e.sys.puts != 0 || e.job(a.ID) == nil || len(e.sys.launched) != 0 {
		t.Fatalf("« Rien » ne doit rien ouvrir ni écrire (puts=%d, lancements=%v)", e.sys.puts, e.sys.launched)
	}
}

func TestCompteQuiNeSeConnectePasLeJeuSOuvreQuandMeme(t *testing.T) {
	e, a, b := settingsAccounts(t)
	_, err := e.sw.CopySettings(b.ID, []string{a.ID})
	must(t, err)
	e.sys.hasIdent = false // the client never signs in
	res, err := e.sw.SwitchTo(a.ID, launchValorant, false)
	must(t, err)
	if res.Warning == "" || e.job(a.ID) == nil || e.sys.puts != 0 {
		t.Fatalf("avertissement et copie toujours en attente attendus (%q)", res.Warning)
	}
	if last := e.sys.launched[len(e.sys.launched)-1]; !strings.Contains(strings.Join(last, " "), "valorant") {
		t.Fatalf("VALORANT aurait dû s'ouvrir quand même : %v", e.sys.launched)
	}
}

func TestCompteSansReglagesEncore(t *testing.T) {
	e, a, b := settingsAccounts(t)
	delete(e.sys.prefs, a.PUUID) // never played VALORANT: 404
	_, err := e.sw.CopySettings(b.ID, []string{a.ID})
	must(t, err)
	e.signInOnLaunch(a)
	res, err := e.sw.SwitchTo(a.ID, launchClient, false)
	must(t, err)
	if res.Warning != "" || string(e.sys.prefs[a.PUUID]) != prefsB {
		t.Fatalf("les réglages auraient dû être copiés (%q)", res.Warning)
	}
	if e.sw.store.hasSettings("avant", a.ID) {
		t.Fatal("pas de sauvegarde quand le compte n'avait pas de réglages")
	}
}

func TestDejaConnecteAvecReglagesEnAttente(t *testing.T) {
	e, a, b := settingsAccounts(t)
	_, err := e.sw.CopySettings(b.ID, []string{a.ID})
	must(t, err)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true) // A signed in by hand
	_, err = e.sw.SwitchTo(a.ID, launchValorant, false)
	must(t, err)
	if string(e.sys.prefs[a.PUUID]) != prefsB || len(e.sys.launched) != 1 {
		t.Fatalf("réglages copiés puis VALORANT attendus (lancements %v)", e.sys.launched)
	}
}

func TestReglagesIdentiquesRienAEcrire(t *testing.T) {
	e, a, b := settingsAccounts(t)
	e.sys.prefs[a.PUUID] = []byte(prefsB)
	_, err := e.sw.CopySettings(b.ID, []string{a.ID})
	must(t, err)
	e.signInOnLaunch(a)
	_, err = e.sw.SwitchTo(a.ID, launchClient, false)
	must(t, err)
	if e.sys.puts != 0 || e.job(a.ID) != nil || e.sw.store.hasSettings("avant", a.ID) {
		t.Fatal("rien à écrire ni à sauvegarder quand les réglages sont déjà les mêmes")
	}
}

func TestSuppressionDeLaSource(t *testing.T) {
	e, a, b := settingsAccounts(t)
	_, err := e.sw.CopySettings(b.ID, []string{a.ID})
	must(t, err)
	must(t, e.sw.Delete(b.ID))
	if e.job(a.ID) != nil || e.sw.store.hasSettings("copie", b.ID) {
		t.Fatal("supprimer la source doit annuler ses copies et effacer ses fichiers")
	}
}

func TestAnnulerLaCopie(t *testing.T) {
	e, a, b := settingsAccounts(t)
	_, err := e.sw.CopySettings(b.ID, []string{a.ID})
	must(t, err)
	must(t, e.sw.CancelSettings(a.ID))
	if e.job(a.ID) != nil {
		t.Fatal("la copie aurait dû être annulée")
	}
	if _, err := e.sw.RestoreSettings(a.ID); err == nil {
		t.Fatal("rien à remettre sans sauvegarde")
	}
}

func TestEtatMontreLesReglagesEnAttente(t *testing.T) {
	e, a, b := settingsAccounts(t)
	_, err := e.sw.CopySettings(b.ID, []string{a.ID})
	must(t, err)
	for _, v := range e.sw.Status().Accounts {
		if v.ID == a.ID && (v.SettingsPending != settingsCopy || v.SettingsFrom != "Bravo#EUW") {
			t.Fatalf("l'état devrait montrer la copie en attente : %+v", v)
		}
	}
}

func TestApplicationEnArrierePlanQuandLeClientEstOuvertAlaMain(t *testing.T) {
	e, a, b := settingsAccounts(t)
	_, err := e.sw.CopySettings(b.ID, []string{a.ID})
	must(t, err)
	// The user opens the Riot Client on A by hand (not through Swapr).
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	e.sw.Status()
	deadline := time.Now().Add(2 * time.Second)
	for e.job(a.ID) != nil && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if string(e.sys.prefs[a.PUUID]) != prefsB {
		t.Fatal("les réglages auraient dû être appliqués en arrière-plan")
	}
	// Not while VALORANT runs.
	_, err = e.sw.CopySettings(b.ID, []string{a.ID})
	if err == nil {
		t.Fatal("B n'est plus connecté : la copie doit être refusée")
	}
}

func TestReglagesParLAPILocale(t *testing.T) {
	var putBody []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pass, ok := r.BasicAuth(); !ok || pass != "pw123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != settingsEndpoint {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			w.Write([]byte(`{"data": ` + prefsA + `, "modified": 1, "type": "Ares.PlayerSettings"}`))
		case http.MethodPut:
			if r.Header.Get("Content-Type") != "application/json" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			putBody, _ = io.ReadAll(r.Body)
			w.Write([]byte(`{"data":` + string(putBody) + `,"type":"Ares.PlayerSettings"}`))
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "Config"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "Config", "lockfile"), []byte("Riot Client:4242:"+u.Port()+":pw123:https"), 0o644))

	got, err := getPlayerSettings(dir)
	must(t, err)
	if string(got) != prefsA {
		t.Fatalf("réglages lus : %s", got)
	}
	must(t, putPlayerSettings(dir, []byte(prefsB)))
	var v map[string]any
	if json.Unmarshal(putBody, &v) != nil || v["stringSettings"] == nil {
		t.Fatalf("le corps envoyé doit être l'objet des réglages : %s", putBody)
	}
}

func TestFormatDesReglages(t *testing.T) {
	for _, bad := range []string{``, `[]`, `{}`, `"x"`, `{"a":`} {
		if _, err := cleanSettings([]byte(bad)); err == nil {
			t.Fatalf("%q aurait dû être refusé", bad)
		}
	}
	got, err := cleanSettings([]byte("{\n  \"a\": 1\n}"))
	if err != nil || string(got) != `{"a":1}` {
		t.Fatalf("compactage : %s, %v", got, err)
	}
	if !isNotFound(&httpStatusError{Code: 404}) || isNotFound(&httpStatusError{Code: 500}) {
		t.Fatal("isNotFound")
	}
}
