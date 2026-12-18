package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// ---------- Fake Windows to test the logic on Linux ----------

type fakeSystem struct {
	procs    map[string]bool
	ident    riotIdentity
	hasIdent bool
	launched [][]string
	closed   int
	quits    int
	profiles map[string]valProfile
	opened   []string
	prefs    map[string][]byte // PUUID → VALORANT settings
	prefsErr error             // returned by GetSettings
	puts     int
	onLaunch func(args []string)
}

func (f *fakeSystem) Processes() ([]string, error) {
	var out []string
	for p, on := range f.procs {
		if on {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}
func (f *fakeSystem) ProcessPath(string) string { return "" }
func (f *fakeSystem) CloseProcesses(names []string, _ time.Duration) error {
	for _, n := range names {
		delete(f.procs, n)
	}
	f.closed++
	return nil
}
func (f *fakeSystem) Launch(exe string, args []string) error {
	f.launched = append(f.launched, append([]string{filepath.Base(exe)}, args...))
	f.procs["riotclientservices.exe"] = true
	if f.onLaunch != nil {
		f.onLaunch(args)
	}
	return nil
}
func (f *fakeSystem) GetSettings(_, puuid string) ([]byte, error) {
	if f.prefsErr != nil {
		return nil, f.prefsErr
	}
	if !f.hasIdent {
		return nil, errors.New("not signed in")
	}
	if f.ident.PUUID != puuid {
		return nil, errWrongAccount
	}
	b, ok := f.prefs[f.ident.PUUID]
	if !ok {
		return nil, &httpStatusError{Code: 404}
	}
	return b, nil
}
func (f *fakeSystem) PutSettings(_, puuid string, data []byte) error {
	if !f.hasIdent {
		return errors.New("not signed in")
	}
	if f.ident.PUUID != puuid {
		return errWrongAccount
	}
	if f.prefs == nil {
		f.prefs = map[string][]byte{}
	}
	f.prefs[f.ident.PUUID] = append([]byte(nil), data...)
	f.puts++
	return nil
}
func (f *fakeSystem) Identity(string) (riotIdentity, bool) { return f.ident, f.hasIdent }
func (f *fakeSystem) QuitClient(string) bool               { f.quits++; return true }
func (f *fakeSystem) ValorantProfile(_, puuid string) (valProfile, bool) {
	p, ok := f.profiles[puuid]
	return p, ok
}
func (f *fakeSystem) OpenURL(u string) error { f.opened = append(f.opened, u); return nil }

type fakeCipher struct{}

func (fakeCipher) Encrypt(b []byte) ([]byte, error) { return append([]byte("ENC:"), b...), nil }
func (fakeCipher) Decrypt(b []byte) ([]byte, error) {
	if !bytes.HasPrefix(b, []byte("ENC:")) {
		return nil, errors.New("decryption failed")
	}
	return b[4:], nil
}

const yamlTemplate = `riot-login:
    persist:
        region: "EU"
        session:
            cookies:
                -   domain: "auth.riotgames.com"
                    hostOnly: true
                    httpOnly: true
                    name: "ssid"
                    path: "/"
                    persistent: true
                    secureOnly: true
                    value: "SSID-%s"
                -   domain: "auth.riotgames.com"
                    hostOnly: true
                    httpOnly: false
                    name: "sub"
                    path: "/"
                    persistent: true
                    secureOnly: true
                    value: "%s"
`

type env struct {
	t       *testing.T
	riotDir string
	sys     *fakeSystem
	sw      *Switcher
}

func newEnv(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	riotDir := filepath.Join(root, "Riot Client")
	sys := &fakeSystem{procs: map[string]bool{}}
	sw, err := newSwitcher(riotDir, filepath.Join(root, "RiotSwitcher"), fakeCipher{}, sys)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "bin", clientExeName)
	must(t, os.MkdirAll(filepath.Dir(exe), 0o755))
	must(t, os.WriteFile(exe, []byte("exe"), 0o755))
	sw.store.data.ClientPath = exe
	return &env{t: t, riotDir: riotDir, sys: sys, sw: sw}
}

// login simulates a "Stay signed in" sign-in in the Riot Client.
func (e *env) login(puuid, ssid, riotID string, apiAvailable bool) {
	e.t.Helper()
	must(e.t, os.MkdirAll(filepath.Join(e.riotDir, "Data", "Cookies"), 0o755))
	must(e.t, os.MkdirAll(filepath.Join(e.riotDir, "Config"), 0o755))
	must(e.t, os.WriteFile(filepath.Join(e.riotDir, "Data", "RiotGamesPrivateSettings.yaml"), []byte(fmt.Sprintf(yamlTemplate, ssid, puuid)), 0o644))
	must(e.t, os.WriteFile(filepath.Join(e.riotDir, "Data", "Cookies", "Cookies"), []byte("cookies-"+ssid), 0o644))
	must(e.t, os.WriteFile(filepath.Join(e.riotDir, "Config", "RiotClientSettings.yaml"), []byte("region: EU"), 0o644))
	e.sys.procs["riotclientservices.exe"] = true
	e.sys.ident = riotIdentity{PUUID: puuid, RiotID: riotID}
	e.sys.hasIdent = apiAvailable
}

func (e *env) diskYAML() string {
	b, _ := os.ReadFile(filepath.Join(e.riotDir, "Data", "RiotGamesPrivateSettings.yaml"))
	return string(b)
}

func (e *env) storedYAML(id string) string {
	e.t.Helper()
	plain, err := e.sw.store.readSession(id)
	must(e.t, err)
	entries, err := decodeEntries(plain)
	must(e.t, err)
	for _, en := range entries {
		if en.Path == "Data/RiotGamesPrivateSettings.yaml" {
			return string(en.Data)
		}
	}
	return ""
}

func (e *env) accountByName(name string) Account {
	e.t.Helper()
	for _, a := range e.sw.Accounts() {
		if a.Name == name {
			return a
		}
	}
	e.t.Fatalf("compte %q introuvable", name)
	return Account{}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// ---------- Tests ----------

func TestParcoursComplet(t *testing.T) {
	e := newEnv(t)

	// 1. Account A signed in, client open: name detected automatically.
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	res, err := e.sw.SaveCurrent("", false)
	must(t, err)
	if res.Warning != "" {
		t.Fatalf("avertissement inattendu : %s", res.Warning)
	}
	a := e.accountByName("Alpha#EUW")
	if a.PUUID != "aaaa-1111-aaaa" || e.sw.CurrentID() != a.ID {
		t.Fatalf("compte A mal enregistré : %+v (ID disque %q)", a, e.sw.CurrentID())
	}
	if e.sys.quits != 1 || len(e.sys.launched) != 1 {
		t.Fatalf("le client aurait dû être fermé proprement puis relancé (quits=%d, lancements=%v)", e.sys.quits, e.sys.launched)
	}

	// 2. Add an account: the session is cleared and the client reopened.
	_, err = e.sw.AddNew(false)
	must(t, err)
	if e.diskYAML() != "" || e.sw.CurrentID() != "" {
		t.Fatal("la session aurait dû être vidée")
	}

	// 3. Account B, name chosen by hand.
	e.login("bbbb-2222-bbbb", "B1", "Bravo#EUW", true)
	_, err = e.sw.SaveCurrent("Smurf", false)
	must(t, err)
	b := e.accountByName("Smurf")
	if len(e.sw.Accounts()) != 2 {
		t.Fatalf("2 comptes attendus, %d trouvés", len(e.sw.Accounts()))
	}

	// 4. Riot refreshes B's token, then switch to A with VALORANT.
	e.login("bbbb-2222-bbbb", "B2", "Bravo#EUW", true)
	e.sys.launched = nil
	res, err = e.sw.SwitchTo(a.ID, launchValorant, false)
	must(t, err)
	if !strings.Contains(e.diskYAML(), "SSID-A1") || e.sw.CurrentID() != a.ID {
		t.Fatalf("la session de A n'a pas été restaurée : %q", e.diskYAML())
	}
	if !strings.Contains(e.storedYAML(b.ID), "SSID-B2") {
		t.Fatal("la session de B aurait dû être mise à jour avec le nouveau jeton")
	}
	if len(e.sys.launched) != 1 || strings.Join(e.sys.launched[0][1:], " ") != "--launch-product=valorant --launch-patchline=live" {
		t.Fatalf("mauvais lancement : %v", e.sys.launched)
	}
	if !strings.Contains(res.Message, "Alpha#EUW") {
		t.Fatalf("message inattendu : %q", res.Message)
	}

	// 5. Already on A (per the API): nothing is closed.
	e.sys.ident = riotIdentity{PUUID: a.PUUID}
	e.sys.hasIdent = true
	closed := e.sys.closed
	res, err = e.sw.SwitchTo(a.ID, launchClient, false)
	must(t, err)
	if e.sys.closed != closed || !strings.Contains(res.Message, "déjà") {
		t.Fatalf("aucune fermeture attendue : %q", res.Message)
	}
}

func TestNEcrasePasUnAutreCompte(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	_, err = e.sw.AddNew(false)
	must(t, err)
	e.login("bbbb-2222-bbbb", "B1", "Bravo#EUW", true)
	_, err = e.sw.SaveCurrent("", false)
	must(t, err)
	b := e.accountByName("Bravo#EUW")
	_, err = e.sw.SwitchTo(a.ID, launchNothing, false)
	must(t, err)

	// The user manually signs in to an account C (the ID file still
	// says A) then closes the client: no API available.
	e.login("cccc-3333-cccc", "C1", "", false)
	e.sys.procs = map[string]bool{}
	_, err = e.sw.SwitchTo(b.ID, launchNothing, false)
	must(t, err)

	if got := e.storedYAML(a.ID); !strings.Contains(got, "SSID-A1") {
		t.Fatalf("la session de A a été écrasée par un autre compte : %q", got)
	}
	if !strings.Contains(e.diskYAML(), "SSID-B1") {
		t.Fatal("B aurait dû être restauré")
	}
	// C's session is not lost: it is in the backups.
	found := false
	files, _ := os.ReadDir(e.sw.store.backupsDir())
	for _, f := range files {
		raw, _ := os.ReadFile(filepath.Join(e.sw.store.backupsDir(), f.Name()))
		if bytes.Contains(raw, []byte("SSID-C1")) {
			found = true
		}
	}
	if !found {
		t.Fatal("la session de C aurait dû être dans les copies de sécurité")
	}
}

func TestSessionAbimeeNeTouchePasAuDisque(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	p, _ := e.sw.store.sessionPath(a.ID)
	must(t, os.WriteFile(p, []byte("abîmé"), 0o600))

	e.login("bbbb-2222-bbbb", "B1", "", true)
	before := e.diskYAML()
	closed := e.sys.closed
	if _, err := e.sw.SwitchTo(a.ID, launchNothing, false); err == nil {
		t.Fatal("une erreur était attendue")
	}
	if e.diskYAML() != before || e.sys.closed != closed {
		t.Fatal("rien n'aurait dû être modifié ni fermé")
	}
}

func TestJeuOuvertSansConfirmation(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	e.login("bbbb-2222-bbbb", "B1", "", true)
	e.sys.procs["valorant-win64-shipping.exe"] = true
	if g := e.sw.RunningGames(); len(g) != 1 || g[0] != "VALORANT" {
		t.Fatalf("jeux détectés : %v", g)
	}
	before := e.diskYAML()
	_, err = e.sw.SwitchTo(a.ID, launchNothing, false)
	if err == nil || !strings.Contains(err.Error(), "VALORANT") {
		t.Fatalf("erreur attendue à propos de VALORANT, obtenu %v", err)
	}
	if e.diskYAML() != before {
		t.Fatal("la session n'aurait pas dû changer")
	}
	// With confirmation, the game is closed and the switch happens.
	_, err = e.sw.SwitchTo(a.ID, launchNothing, true)
	must(t, err)
	if e.sys.procs["valorant-win64-shipping.exe"] {
		t.Fatal("le jeu aurait dû être fermé")
	}
}

func TestSansNomNiRiotID(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "", false)
	if _, err := e.sw.SaveCurrent("", false); err == nil || !strings.Contains(err.Error(), "nom") {
		t.Fatalf("erreur attendue (nom manquant), obtenu %v", err)
	}
	if len(e.sw.Accounts()) != 0 {
		t.Fatal("aucun compte n'aurait dû être créé")
	}
}

func TestSansConnexionPersistante(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	must(t, os.WriteFile(filepath.Join(e.riotDir, "Data", "RiotGamesPrivateSettings.yaml"), []byte("riot-login:\n    persist: {}\n"), 0o644))
	res, err := e.sw.SaveCurrent("", false)
	must(t, err)
	if res.Warning == "" {
		t.Fatal("un avertissement « Rester connecté » était attendu")
	}
}

func TestArchiveRefuseLesCheminsDangereux(t *testing.T) {
	for _, p := range []string{"../evil.txt", "Data/Cookies/../../x", "/etc/passwd", `Data\Cookies\x`, "C:/Windows/x", "Other/file", "Data/Cookies/./x"} {
		raw := encodeEntries([]entry{{Path: p, Data: []byte("x")}})
		if _, err := decodeEntries(raw); err == nil {
			t.Errorf("path wrongly accepted: %q", p)
		}
	}
	ok := []entry{{Path: "Data/Cookies", Dir: true}, {Path: "Data/Cookies/Cookies", Data: []byte("c")}, {Path: idFileName, Data: []byte("0123456789abcdef")}}
	got, err := decodeEntries(encodeEntries(ok))
	must(t, err)
	if len(got) != 3 || string(got[1].Data) != "c" || !got[0].Dir {
		t.Fatalf("aller-retour incorrect : %+v", got)
	}
	if _, err := decodeEntries(append(encodeEntries(ok), 'x')); err == nil {
		t.Error("données en trop acceptées")
	}
	if _, err := decodeEntries(encodeEntries(ok)[:20]); err == nil {
		t.Error("archive tronquée acceptée")
	}
}

func TestPUUIDDepuisYAML(t *testing.T) {
	if got := puuidFromYAML(fmt.Sprintf(yamlTemplate, "X", "1234abcd-0000-1111-2222-333344445555")); got != "1234abcd-0000-1111-2222-333344445555" {
		t.Fatalf("PUUID lu : %q", got)
	}
	if got := puuidFromYAML("name: sub\nvalue: \"\"\n"); got != "" {
		t.Fatalf("aucun PUUID attendu : %q", got)
	}
}

func TestLockfileEtIdentite(t *testing.T) {
	li, err := parseLockfile("Riot Client:12345:54321:s3cr3tP4ss:https\n")
	must(t, err)
	if li.Port != "54321" || li.Password != "s3cr3tP4ss" || li.Protocol != "https" {
		t.Fatalf("lockfile mal lu : %+v", li)
	}
	for _, bad := range []string{"", "a:b:c", "Riot Client:1:port:pw:https", "Riot Client:1:443:pw:ftp"} {
		if _, err := parseLockfile(bad); err == nil {
			t.Errorf("invalid lockfile accepted: %q", bad)
		}
	}
	cases := map[string]riotIdentity{
		`{"game_name":"Alpha","game_tag":"EUW","puuid":"aaaa-1111","loaded":true}`:                 {PUUID: "aaaa-1111", RiotID: "Alpha#EUW"},
		`{"sub":"bbbb-2222","acct":{"game_name":"Bravo","tag_line":"1234"}}`:                       {PUUID: "bbbb-2222", RiotID: "Bravo#1234"},
		`{"userInfo":"{\"sub\":\"cccc-3333\",\"acct\":{\"game_name\":\"C\",\"tag_line\":\"9\"}}"}`: {PUUID: "cccc-3333", RiotID: "C#9"},
		`pas du json`: {},
	}
	for body, want := range cases {
		if got := identityFromJSON([]byte(body)); got != want {
			t.Errorf("%s → %+v, attendu %+v", body, got, want)
		}
	}
}

func TestRenommerEtSupprimer(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	must(t, e.sw.Rename(a.ID, "  Main  "))
	if e.accountByName("Main").ID != a.ID {
		t.Fatal("renommage raté")
	}
	if err := e.sw.Rename(a.ID, "   "); err == nil {
		t.Fatal("un nom vide aurait dû être refusé")
	}
	must(t, e.sw.Delete(a.ID))
	if len(e.sw.Accounts()) != 0 {
		t.Fatal("suppression ratée")
	}
	if p, _ := e.sw.store.sessionPath(a.ID); fileExists(p) {
		t.Fatal("la session aurait dû être effacée")
	}
	// Reload from disk: the list is properly persisted.
	st, err := openStore(e.sw.store.dir, fakeCipher{})
	must(t, err)
	if len(st.data.Accounts) != 0 {
		t.Fatal("comptes.json pas à jour")
	}
}

func TestCopiesDeSecuriteLimitees(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < maxBackups+5; i++ {
		must(t, e.sw.store.writeBackup([]byte(fmt.Sprintf("RSW1-%d", i))))
		time.Sleep(2 * time.Millisecond)
	}
	files, _ := os.ReadDir(e.sw.store.backupsDir())
	if len(files) != maxBackups {
		t.Fatalf("%d copies gardées, %d attendues", len(files), maxBackups)
	}
}

func TestAPILocaleDeBoutEnBout(t *testing.T) {
	var quitCalled bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "riot" || pass != "pw123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/chat/v1/session":
			w.Write([]byte(`{"game_name":"Alpha","game_tag":"EUW","puuid":"aaaa-1111","loaded":true}`))
		case r.Method == http.MethodPost && r.URL.Path == "/process-control/v1/process/quit":
			quitCalled = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "Config"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "Config", "lockfile"), []byte("Riot Client:4242:"+u.Port()+":pw123:https"), 0o644))

	id, err := queryIdentity(dir)
	must(t, err)
	if id.PUUID != "aaaa-1111" || id.RiotID != "Alpha#EUW" {
		t.Fatalf("identité : %+v", id)
	}
	if !quitClient(dir) || !quitCalled {
		t.Fatal("la demande de fermeture propre n'a pas abouti")
	}
	// Wrong password: no identity.
	must(t, os.WriteFile(filepath.Join(dir, "Config", "lockfile"), []byte("Riot Client:4242:"+u.Port()+":faux:https"), 0o644))
	if _, err := queryIdentity(dir); err == nil {
		t.Fatal("une erreur était attendue avec un mauvais mot de passe")
	}
}
